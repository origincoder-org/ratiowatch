package follows

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

type DeleteFollowLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 取消关注站点并软删旗下关注分组
func NewDeleteFollowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteFollowLogic {
	return &DeleteFollowLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DeleteFollowLogic) DeleteFollow(req *types.DeleteFollowReq) (resp *types.DeleteFollowResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "delete follow: missing actor")
	}
	if err := l.svcCtx.Monitor.DeleteFollow(l.ctx, actor.UserID, req.Id); err != nil {
		return nil, apperr.Client(l.Logger, err, "delete follow site %s user=%s", req.Id, actor.UserID)
	}
	return &types.DeleteFollowResp{
		Ok: true,
	}, nil
}
