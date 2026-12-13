package channels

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

type TestChannelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 向报警渠道实时发送一条测试告警消息
func NewTestChannelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TestChannelLogic {
	return &TestChannelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *TestChannelLogic) TestChannel(req *types.TestChannelReq) (resp *types.TestChannelResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "test channel: missing actor")
	}
	out, err := l.svcCtx.Monitor.TestChannel(l.ctx, actor.UserID, req.Id)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "test alert channel %s user=%s", req.Id, actor.UserID)
	}
	return &types.TestChannelResp{
		Ok:     out.OK,
		SentAt: dto.UnixTime(out.SentAt),
	}, nil
}
