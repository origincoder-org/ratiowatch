package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListPublicSitesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 分页筛选公开观察榜站点清单
func NewListPublicSitesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPublicSitesLogic {
	return &ListPublicSitesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListPublicSitesLogic) ListPublicSites(req *types.ListPublicSitesReq) (resp *types.ListPublicSitesResp, err error) {
	out, err := l.svcCtx.PublicPool.ListPublicSites(l.ctx, publicpool.ListPublicSitesInput{
		Protocol: req.Protocol,
		Tag:      req.Tag,
		Sort:     req.Sort,
		Query:    req.Q,
		Page:     req.Page,
		Size:     req.Size,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "list public sites page=%d", req.Page)
	}
	items := make([]types.PublicSiteItem, 0, len(out.Items))
	for _, it := range out.Items {
		items = append(items, dto.PublicSiteItem(it))
	}
	return &types.ListPublicSitesResp{
		Total: out.Total,
		Page:  out.Page,
		Size:  out.Size,
		Items: items,
	}, nil
}
