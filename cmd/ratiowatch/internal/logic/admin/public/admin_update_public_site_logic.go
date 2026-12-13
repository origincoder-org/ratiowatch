package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminUpdatePublicSiteLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员编辑公开站徽章/官方链接或执行软屏蔽与恢复
func NewAdminUpdatePublicSiteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminUpdatePublicSiteLogic {
	return &AdminUpdatePublicSiteLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminUpdatePublicSiteLogic) AdminUpdatePublicSite(req *types.AdminUpdatePublicSiteReq) (resp *types.AdminPublicSiteResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "admin update public site %s: missing actor", req.Id)
	}
	var badgePtr *domain.PublicBadgeKind
	if req.VerifiedBadge != nil {
		bg := domain.PublicBadgeKind(*req.VerifiedBadge)
		badgePtr = &bg
	}
	var statusPtr *domain.PublicSiteStatus
	if req.Status != nil {
		st := domain.PublicSiteStatus(*req.Status)
		statusPtr = &st
	}

	out, err := l.svcCtx.PublicPool.AdminUpdateSite(l.ctx, actor.UserID, req.Id, publicpool.AdminUpdateSiteInput{
		VerifiedBadge: badgePtr,
		OfficialURL:   req.OfficialUrl,
		Status:        statusPtr,
		BlockedReason: req.BlockedReason,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin update public site id=%s operator=%s", req.Id, actor.UserID)
	}
	return &types.AdminPublicSiteResp{
		Site: dto.AdminPublicSiteItem(*out),
	}, nil
}
