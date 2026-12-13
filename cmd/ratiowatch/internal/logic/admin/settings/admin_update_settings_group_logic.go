package settings

import (
	"context"
	"errors"
	"strings"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminUpdateSettingsGroupLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员按分组校验、热保存系统设置并记录审计日志
func NewAdminUpdateSettingsGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminUpdateSettingsGroupLogic {
	return &AdminUpdateSettingsGroupLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminUpdateSettingsGroupLogic) AdminUpdateSettingsGroup(req *types.AdminUpdateSettingsGroupReq) (resp *types.AdminSettingsGroupResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "admin update settings group %s: missing actor", req.Group)
	}
	if l.svcCtx.Settings == nil {
		return nil, apperr.Client(l.Logger, errors.New("settings store is nil"), "admin update settings group=%s", req.Group)
	}
	group := strings.TrimSpace(req.Group)
	reqID := request.IDFrom(l.ctx)
	updated, err := l.svcCtx.Settings.SaveGroup(l.ctx, group, req.Values, actor.UserID, reqID)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin update settings group=%s operator=%s", group, actor.UserID)
	}
	return &types.AdminSettingsGroupResp{
		Group: dto.AdminSettingGroup(*updated),
	}, nil
}
