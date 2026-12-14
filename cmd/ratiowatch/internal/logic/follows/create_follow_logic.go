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

type CreateFollowLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 新建或复活关注站点并立即完成首次采集
func NewCreateFollowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateFollowLogic {
	return &CreateFollowLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateFollowLogic) CreateFollow(req *types.CreateFollowReq) (resp *types.FollowSiteResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "create follow: missing actor")
	}
	site, err := l.svcCtx.Monitor.CreateFollow(l.ctx, actor.UserID, monitor.CreateFollowInput{
		Host:               req.Host,
		Protocol:           req.Protocol,
		RatioPath:          req.RatioPath,
		ProxyMode:          req.ProxyMode,
		Groups:             dto.FollowGroupInputs(req.Groups),
		ChannelIDs:         req.ChannelIds,
		Remark:             req.Remark,
		Muted:              req.Muted,
		NotifyOnlyIncrease: req.NotifyOnlyIncrease,
		MinDeltaBps:        req.MinDeltaBps,
		AggregateAlerts:    req.AggregateAlerts,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "create follow site %s protocol=%s user=%s", req.Host, req.Protocol, actor.UserID)
	}
	return &types.FollowSiteResp{
		Site: dto.FollowedSite(*site),
	}, nil
}
