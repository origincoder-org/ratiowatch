package alerts

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/alerts"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 分页查询当前用户的告警历史与关联投递明细
func ListAlertsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		in := new(types.ListAlertsReq)
		if err := httpx.Parse(r, in); err != nil {
			logx.WithContext(ctx).Infof("parse %s request: %v", "ListAlertsHandler", err)
			httperr.Err(w, r, bizerr.ParseError(err))
			return
		}
		l := alerts.NewListAlertsLogic(ctx, svcCtx)
		resp, err := l.ListAlerts(in)
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
