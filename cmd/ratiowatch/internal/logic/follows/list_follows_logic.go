package follows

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

type ListFollowsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 查询已关注站点清单、分组摘要与启用渠道概况
func NewListFollowsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListFollowsLogic {
	return &ListFollowsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListFollowsLogic) ListFollows() (resp *types.ListFollowsResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "list follows: missing actor")
	}
	out, err := l.svcCtx.Monitor.ListFollows(l.ctx, actor.UserID)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "list followed sites user=%s", actor.UserID)
	}
	return &types.ListFollowsResp{
		EnabledChannelCount: out.EnabledChannelCount,
		LastProbeAt:         dto.UnixPtr(out.LastProbeAt),
		ProxyConfigured:     out.ProxyConfigured,
		Sites:               dto.FollowedSites(out.Sites),
	}, nil
}
