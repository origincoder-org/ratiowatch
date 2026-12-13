package ratios

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

type RatioHistoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 查询指定分组近 N 天（默认 30 天）倍率波动曲线
func NewRatioHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RatioHistoryLogic {
	return &RatioHistoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *RatioHistoryLogic) RatioHistory(req *types.RatioHistoryReq) (resp *types.RatioHistoryResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "ratio history: missing actor")
	}
	out, err := l.svcCtx.Monitor.GetRatioHistory(l.ctx, actor.UserID, req.SiteId, req.GroupKey, int(req.Days))
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "get ratio history site=%s group=%s days=%d user=%s", req.SiteId, req.GroupKey, req.Days, actor.UserID)
	}
	return dto.RatioHistory(*out), nil
}
