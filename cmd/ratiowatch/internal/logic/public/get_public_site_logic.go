package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetPublicSiteLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 查询单站倍率透明度档案与近 30 天客观变化
func NewGetPublicSiteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPublicSiteLogic {
	return &GetPublicSiteLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetPublicSiteLogic) GetPublicSite(req *types.GetPublicSiteReq) (resp *types.PublicSiteDetailResp, err error) {
	out, err := l.svcCtx.PublicPool.GetPublicSite(l.ctx, req.Host)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "get public site host=%s", req.Host)
	}
	return &types.PublicSiteDetailResp{
		Site:         dto.PublicSiteItem(out.Site),
		LatestGroups: dto.PreviewGroups(out.LatestGroups),
		DailyPoints:  dto.PublicDailyPoints(out.DailyPoints),
		RecentEvents: dto.PublicChangeEvents(out.RecentEvents),
	}, nil
}
