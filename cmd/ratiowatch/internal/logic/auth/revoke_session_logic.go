package auth

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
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
	return nil, bizerr.NotImplemented // Not implemented yet (尚未实现)
}
