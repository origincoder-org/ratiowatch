package alerts

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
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
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "list alerts: missing actor")
	}
	out, err := l.svcCtx.Monitor.ListAlerts(l.ctx, actor.UserID, monitor.ListAlertsQuery{
		SiteID:         req.SiteId,
		Kind:           req.Kind,
		DeliveryStatus: req.DeliveryStatus,
		Page:           req.Page,
		PageSize:       req.PageSize,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "list alerts site=%s kind=%s status=%s user=%s", req.SiteId, req.Kind, req.DeliveryStatus, actor.UserID)
	}
	return &types.ListAlertsResp{
		Items:    dto.AlertEvents(out.Items),
		Total:    out.Total,
		Page:     out.Page,
		PageSize: out.PageSize,
	}, nil
}
