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

type AdminListPublicAppealsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员分页筛选站长异议与下架申诉队列
func NewAdminListPublicAppealsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminListPublicAppealsLogic {
	return &AdminListPublicAppealsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminListPublicAppealsLogic) AdminListPublicAppeals(req *types.AdminListPublicAppealsReq) (resp *types.AdminListPublicAppealsResp, err error) {
	var statusPtr *domain.PublicAppealStatus
	if req.Status != nil {
		st := domain.PublicAppealStatus(*req.Status)
		statusPtr = &st
	}
	out, err := l.svcCtx.PublicPool.AdminListAppeals(l.ctx, publicpool.AdminListAppealsInput{
		Status: statusPtr,
		Page:   req.Page,
		Size:   req.PageSize,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin list public appeals page=%d", req.Page)
	}
	items := make([]types.AdminPublicAppealItem, 0, len(out.Items))
	for _, it := range out.Items {
		items = append(items, dto.AdminPublicAppealItem(it))
	}
	return &types.AdminListPublicAppealsResp{
		Items:        items,
		Total:        out.Total,
		PendingCount: out.PendingCount,
	}, nil
}
