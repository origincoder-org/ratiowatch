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

type CreateChannelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 新建或复活报警渠道并加密落库凭据
func NewCreateChannelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateChannelLogic {
	return &CreateChannelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateChannelLogic) CreateChannel(req *types.CreateChannelReq) (resp *types.ChannelResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "create channel: missing actor")
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	ch, err := l.svcCtx.Monitor.CreateChannel(l.ctx, actor.UserID, monitor.CreateChannelInput{
		Kind:       req.Kind,
		Name:       req.Name,
		WebhookURL: req.WebhookUrl,
		Secret:     req.Secret,
		BotToken:   req.BotToken,
		ChatID:     req.ChatId,
		Enabled:    enabled,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "create alert channel kind=%s name=%s user=%s", req.Kind, req.Name, actor.UserID)
	}
	return &types.ChannelResp{
		Channel: dto.Channel(*ch),
	}, nil
}
