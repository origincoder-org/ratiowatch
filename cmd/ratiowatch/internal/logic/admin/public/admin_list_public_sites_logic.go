package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminListPublicSitesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员分页筛选公开观察站
func NewAdminListPublicSitesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminListPublicSitesLogic {
	return &AdminListPublicSitesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminListPublicSitesLogic) AdminListPublicSites(req *types.AdminListPublicSitesReq) (resp *types.AdminListPublicSitesResp, err error) {
	var statusPtr *domain.PublicSiteStatus
	if req.Status != nil {
		st := domain.PublicSiteStatus(*req.Status)
		statusPtr = &st
	}
	var badgePtr *domain.PublicBadgeKind
	if req.Badge != nil {
		bg := domain.PublicBadgeKind(*req.Badge)
		badgePtr = &bg
	}

	out, err := l.svcCtx.PublicPool.AdminListSites(l.ctx, publicpool.AdminListSitesInput{
		Status:   statusPtr,
		Badge:    badgePtr,
		Protocol: req.Protocol,
		Query:    req.Q,
		Page:     req.Page,
		Size:     req.PageSize,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin list public sites page=%d", req.Page)
	}
	items := make([]types.AdminPublicSiteItem, 0, len(out.Items))
	for _, it := range out.Items {
		items = append(items, dto.AdminPublicSiteItem(it))
	}
	return &types.AdminListPublicSitesResp{
		Items:    items,
		Total:    out.Total,
		Page:     out.Page,
		PageSize: out.PageSize,
		Stats: types.AdminPublicSiteStats{
			Total:       out.Stats.Total,
			Active:      out.Stats.Active,
			Unreachable: out.Stats.Unreachable,
			Blocked:     out.Stats.Blocked,
			Verified:    out.Stats.Verified,
			Indexed:     out.Stats.Indexed,
		},
		IndexMinDays: out.IndexMinDays,
	}, nil
}
