package settings

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/admin/settings"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 管理员按分组读取脱敏系统设置清单
func AdminGetSettingsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := settings.NewAdminGetSettingsLogic(ctx, svcCtx)
		resp, err := l.AdminGetSettings()
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
