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

// 向报警渠道实时发送一条测试告警消息
func TestChannelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		in := new(types.TestChannelReq)
		if err := httpx.Parse(r, in); err != nil {
			logx.WithContext(ctx).Infof("parse %s request: %v", "TestChannelHandler", err)
			httperr.Err(w, r, bizerr.ParseError(err))
			return
		}
		l := channels.NewTestChannelLogic(ctx, svcCtx)
		resp, err := l.TestChannel(in)
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
