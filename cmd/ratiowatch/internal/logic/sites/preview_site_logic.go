package sites

import (
	"context"
	"strings"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type PreviewSiteLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 实时预览中转站公开倍率接口分组列表
func NewPreviewSiteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PreviewSiteLogic {
	return &PreviewSiteLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *PreviewSiteLogic) PreviewSite(req *types.PreviewSiteReq) (resp *types.PreviewSiteResp, err error) {
	// Best-effort bearer auth so authenticated users may select proxy_mode while anonymous callers remain allowed on auto
	// (尝试解析可选 Bearer 令牌：已登录用户可覆盖 proxy_mode；未携带或失效令牌按匿名处理，匿名传非 auto 将由 service 拒返 401)
	userID := ""
	if actor, ok := request.ActorFrom(l.ctx); ok && actor.UserID != "" {
		userID = actor.UserID
	} else if token, ok := strings.CutPrefix(strings.TrimSpace(req.Authorization), "Bearer "); ok {
		token = strings.TrimSpace(token)
		if token != "" && l.svcCtx.Identity != nil {
			if actor, authErr := l.svcCtx.Identity.Authenticate(l.ctx, token); authErr == nil && actor.UserID != "" {
				userID = actor.UserID
			}
		}
	}

	clientIP := ""
	if info, infoErr := request.InfoFrom(l.ctx); infoErr == nil && info.IP.IsValid() {
		clientIP = info.IP.String()
	}

	if req.PublishSnapshot && l.svcCtx.PublicPool != nil {
		if !l.svcCtx.PublicPool.PublicConfig().Enabled {
			return nil, apperr.Client(l.Logger, bizerr.PublicFeatureDisabled, "publish snapshot feature disabled host=%s", req.Host)
		}
		// Reject soft-blocked hosts before consuming IP rate-limit quota or hitting upstream
		// (目标域名已软屏蔽时先拦截返回 410，避免消耗单 IP 限频配额与无效穿透上游)
		blocked, blkErr := l.svcCtx.PublicPool.HasBlockedHost(l.ctx, req.Host)
		if blkErr != nil {
			return nil, apperr.Client(l.Logger, blkErr, "check blocked host=%s", req.Host)
		}
		if blocked {
			return nil, apperr.Client(l.Logger, bizerr.PublicSiteBlocked, "publish snapshot blocked host=%s", req.Host)
		}
		if err := l.svcCtx.PublicPool.CheckPublishAllowed(l.ctx, clientIP); err != nil {
			return nil, apperr.Client(l.Logger, err, "publish snapshot guard host=%s", req.Host)
		}
	}

	out, err := l.svcCtx.Monitor.PreviewSite(l.ctx, monitor.PreviewSiteInput{
		UserID:    userID,
		ClientIP:  clientIP,
		Host:      req.Host,
		Protocol:  req.Protocol,
		RatioPath: req.RatioPath,
		ProxyMode: req.ProxyMode,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "preview site %s protocol=%s", req.Host, req.Protocol)
	}

	resp = &types.PreviewSiteResp{
		Host:         out.Host,
		Protocol:     out.Protocol.String(),
		RatioPath:    out.RatioPath,
		IsCustomPath: out.IsCustomPath,
		Groups:       dto.PreviewGroups(out.Groups),
	}

	if req.PublishSnapshot && len(out.Groups) >= 1 && l.svcCtx.PublicPool != nil {
		pubRes, pubErr := l.svcCtx.PublicPool.PublishFromProbe(l.ctx, publicpool.PublishFromProbeInput{
			ProbeResult: &probe.Result{
				Host:         out.Host,
				Protocol:     out.Protocol,
				RatioPath:    out.RatioPath,
				IsCustomPath: out.IsCustomPath,
				Groups:       out.Groups,
			},
			ClientIP:   clientIP,
			SourceKind: domain.PublicSourceQuickCheck,
		})
		if pubErr != nil {
			return nil, apperr.Client(l.Logger, pubErr, "publish public snapshot host=%s", out.Host)
		}
		resp.SnapshotId = pubRes.ShortID
		resp.SnapshotUrl = pubRes.SnapshotURL
		resp.SiteProfileUrl = pubRes.SiteProfileURL
		resp.Reused = pubRes.Reused
	}
	return resp, nil
}
