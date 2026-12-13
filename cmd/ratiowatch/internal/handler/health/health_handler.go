package health

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/health"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 健康检查，不需要登录
func HealthHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := health.NewHealthLogic(ctx, svcCtx)
		err := l.Health()
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.Ok(w)
	}
}
