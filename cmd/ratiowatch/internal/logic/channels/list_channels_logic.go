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

type ListChannelsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 查询当前用户的未软删报警渠道（脱敏视图）
func NewListChannelsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelsLogic {
	return &ListChannelsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListChannelsLogic) ListChannels() (resp *types.ListChannelsResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "list channels: missing actor")
	}
	items, err := l.svcCtx.Monitor.ListChannels(l.ctx, actor.UserID)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "list alert channels user=%s", actor.UserID)
	}
	return &types.ListChannelsResp{
		Items: dto.Channels(items),
	}, nil
}
