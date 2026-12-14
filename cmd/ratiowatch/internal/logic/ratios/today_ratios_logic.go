package ratios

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

type TodayRatiosLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 查询今日最新与昨日基线的分组倍率涨跌对比
func NewTodayRatiosLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TodayRatiosLogic {
	return &TodayRatiosLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *TodayRatiosLogic) TodayRatios(req *types.TodayRatiosReq) (resp *types.TodayRatiosResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "today ratios: missing actor")
	}
	out, err := l.svcCtx.Monitor.ListTodayRatios(l.ctx, actor.UserID, monitor.TodayRatiosQuery{
		SiteID:   req.SiteId,
		Filter:   req.Filter,
		Query:    req.Q,
		SortBy:   req.SortBy,
		SortDir:  req.SortDir,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "list today ratios site=%s filter=%s sort=%s:%s page=%d size=%d user=%s", req.SiteId, req.Filter, req.SortBy, req.SortDir, req.Page, req.PageSize, actor.UserID)
	}
	return &types.TodayRatiosResp{
		BizDate:       out.BizDate,
		YesterdayDate: out.YesterdayDate,
		LastProbeAt:   dto.UnixPtr(out.LastProbeAt),
		Counts: types.TodayRatioCounts{
			Changed:  out.Counts.Changed,
			Up:       out.Counts.Up,
			Down:     out.Counts.Down,
			All:      out.Counts.All,
			Exceeded: out.Counts.Exceeded,
			Missing:  out.Counts.Missing,
		},
		Items:    dto.TodayRatioItems(out.Items),
		Total:    out.Total,
		Page:     out.Page,
		PageSize: out.PageSize,
	}, nil
}
