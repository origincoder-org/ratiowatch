package auth

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetAuthConfigLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 查询公开认证配置（注册开关与人机验证公开参数）
func NewGetAuthConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAuthConfigLogic {
	return &GetAuthConfigLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetAuthConfigLogic) GetAuthConfig() (resp *types.AuthConfigResp, err error) {
	cfg := l.svcCtx.Identity.AuthConfig()
	return &types.AuthConfigResp{
		RegisterEnabled:  cfg.RegisterEnabled,
		TurnstileEnabled: cfg.TurnstileEnabled,
		TurnstileSiteKey: cfg.TurnstileSiteKey,
	}, nil
}
