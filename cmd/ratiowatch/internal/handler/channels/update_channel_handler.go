package channels

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/channels"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 更新报警渠道名称、启停状态或凭据
func UpdateChannelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		in := new(types.UpdateChannelReq)
		if err := httpx.Parse(r, in); err != nil {
			logx.WithContext(ctx).Infof("parse %s request: %v", "UpdateChannelHandler", err)
			httperr.Err(w, r, bizerr.ParseError(err))
			return
		}
		l := channels.NewUpdateChannelLogic(ctx, svcCtx)
		resp, err := l.UpdateChannel(in)
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
