package auth

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/auth"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 踢出当前账号指定的其他活跃登录会话
func RevokeSessionHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		in := new(types.RevokeSessionReq)
		if err := httpx.Parse(r, in); err != nil {
			logx.WithContext(ctx).Infof("parse %s request: %v", "RevokeSessionHandler", err)
			httperr.Err(w, r, bizerr.ParseError(err))
			return
		}
		l := auth.NewRevokeSessionLogic(ctx, svcCtx)
		resp, err := l.RevokeSession(in)
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
