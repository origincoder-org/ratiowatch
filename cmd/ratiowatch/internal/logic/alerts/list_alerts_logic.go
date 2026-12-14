package alerts

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListAlertsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 分页查询当前用户的告警历史与关联投递明细
func NewListAlertsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAlertsLogic {
	return &ListAlertsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListAlertsLogic) ListAlerts(req *types.ListAlertsReq) (resp *types.ListAlertsResp, err error) {
	return nil, bizerr.NotImplemented // Not implemented yet (尚未实现)
}
