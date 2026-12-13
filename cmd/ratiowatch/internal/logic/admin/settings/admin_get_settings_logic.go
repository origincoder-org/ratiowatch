package settings

import (
	"context"
	"errors"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminGetSettingsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员按分组读取脱敏系统设置清单
func NewAdminGetSettingsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminGetSettingsLogic {
	return &AdminGetSettingsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminGetSettingsLogic) AdminGetSettings() (resp *types.AdminGetSettingsResp, err error) {
	if l.svcCtx.Settings == nil {
		return nil, apperr.Client(l.Logger, errors.New("settings store is nil"), "admin get settings")
	}
	groups, err := l.svcCtx.Settings.AdminGroups(l.ctx, models.AdminEditableGroups)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin get settings")
	}
	out := make([]types.AdminSettingGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, dto.AdminSettingGroup(g))
	}
	return &types.AdminGetSettingsResp{
		Groups: out,
	}, nil
}
