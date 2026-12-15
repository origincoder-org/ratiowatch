package auth

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

type RevokeSessionLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 踢出当前账号指定的其他活跃登录会话
func NewRevokeSessionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RevokeSessionLogic {
	return &RevokeSessionLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *RevokeSessionLogic) RevokeSession(req *types.RevokeSessionReq) (resp *types.RevokeSessionResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" || actor.SessionID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "revoke session: missing authenticated actor")
	}
	if err := l.svcCtx.Identity.RevokeSession(l.ctx, actor, req.Id); err != nil {
		return nil, apperr.Client(l.Logger, err, "revoke session %s user %s", req.Id, actor.UserID)
	}
	return &types.RevokeSessionResp{
		Ok: true,
	}, nil
}
