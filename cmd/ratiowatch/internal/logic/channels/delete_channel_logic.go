package channels

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

type DeleteChannelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 软删报警渠道并清理当前用户活跃站点引用
func NewDeleteChannelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChannelLogic {
	return &DeleteChannelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DeleteChannelLogic) DeleteChannel(req *types.DeleteChannelReq) (resp *types.DeleteChannelResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "delete channel: missing actor")
	}
	if err := l.svcCtx.Monitor.DeleteChannel(l.ctx, actor.UserID, req.Id); err != nil {
		return nil, apperr.Client(l.Logger, err, "delete alert channel %s user=%s", req.Id, actor.UserID)
	}
	return &types.DeleteChannelResp{
		Ok: true,
	}, nil
}
