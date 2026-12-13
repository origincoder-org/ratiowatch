package public

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/logic/public"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 按 8 位短码查询单次免 Key 查价永久快照
func GetPublicSnapshotHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		in := new(types.GetPublicSnapshotReq)
		if err := httpx.Parse(r, in); err != nil {
			logx.WithContext(ctx).Infof("parse %s request: %v", "GetPublicSnapshotHandler", err)
			httperr.Err(w, r, bizerr.ParseError(err))
			return
		}
		l := public.NewGetPublicSnapshotLogic(ctx, svcCtx)
		resp, err := l.GetPublicSnapshot(in)
		if err != nil {
			httperr.Err(w, r, err)
			return
		}
		httpx.OkJson(w, resp)
	}
}
