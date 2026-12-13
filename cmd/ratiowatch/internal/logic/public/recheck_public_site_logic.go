package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

type RecheckPublicSiteLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 受冷却保护的单站实时公开复测
func NewRecheckPublicSiteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecheckPublicSiteLogic {
	return &RecheckPublicSiteLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *RecheckPublicSiteLogic) RecheckPublicSite(req *types.RecheckPublicSiteReq) (resp *types.RecheckPublicSiteResp, err error) {
	out, err := l.svcCtx.PublicPool.RecheckSite(l.ctx, req.Host)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "recheck public site host=%s", req.Host)
	}
	return &types.RecheckPublicSiteResp{
		Site:            dto.PublicSiteItem(out.Detail.Site),
		LatestGroups:    dto.PreviewGroups(out.Detail.LatestGroups),
		DailyPoints:     dto.PublicDailyPoints(out.Detail.DailyPoints),
		RecentEvents:    dto.PublicChangeEvents(out.Detail.RecentEvents),
		CooldownSeconds: out.CooldownSeconds,
		ProbedAt:        dto.UnixTime(out.ProbedAt),
	}, nil
}
