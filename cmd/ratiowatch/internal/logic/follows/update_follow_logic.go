package follows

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

type UpdateFollowLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 更新关注站点的协议、路径、代理模式或绑定报警渠道
func NewUpdateFollowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateFollowLogic {
	return &UpdateFollowLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateFollowLogic) UpdateFollow(req *types.UpdateFollowReq) (resp *types.FollowSiteResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "update follow: missing actor")
	}
	site, err := l.svcCtx.Monitor.UpdateFollow(l.ctx, actor.UserID, req.Id, monitor.UpdateFollowInput{
		Protocol:           req.Protocol,
		RatioPath:          req.RatioPath,
		ProxyMode:          req.ProxyMode,
		ChannelIDs:         req.ChannelIds,
		UpdateChannels:     req.UpdateChannels,
		Remark:             req.Remark,
		Muted:              req.Muted,
		NotifyOnlyIncrease: req.NotifyOnlyIncrease,
		MinDeltaBps:        req.MinDeltaBps,
		AggregateAlerts:    req.AggregateAlerts,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "update follow site %s user=%s", req.Id, actor.UserID)
	}
	return &types.FollowSiteResp{
		Site: dto.FollowedSite(*site),
	}, nil
}
