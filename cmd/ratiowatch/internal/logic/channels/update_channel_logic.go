package channels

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

type UpdateChannelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 更新报警渠道名称、启停状态或凭据
func NewUpdateChannelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateChannelLogic {
	return &UpdateChannelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateChannelLogic) UpdateChannel(req *types.UpdateChannelReq) (resp *types.ChannelResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "update channel: missing actor")
	}
	ch, err := l.svcCtx.Monitor.UpdateChannel(l.ctx, actor.UserID, req.Id, monitor.UpdateChannelInput{
		Name:        req.Name,
		WebhookURL:  req.WebhookUrl,
		Secret:      req.Secret,
		ClearSecret: req.ClearSecret,
		BotToken:    req.BotToken,
		ChatID:      req.ChatId,
		Enabled:     req.Enabled,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "update alert channel %s user=%s", req.Id, actor.UserID)
	}
	return &types.ChannelResp{
		Channel: dto.Channel(*ch),
	}, nil
}
