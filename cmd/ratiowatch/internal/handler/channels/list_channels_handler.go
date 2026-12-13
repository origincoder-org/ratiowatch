package channels

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/channels"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 查询全部未软删报警渠道（脱敏视图）
func ListChannelsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := channels.NewListChannelsLogic(ctx, svcCtx)
		resp, err := l.ListChannels()
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
