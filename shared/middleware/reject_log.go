package middleware

import (
	stderrors "errors"
	"fmt"
	"net/http"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/zeromicro/go-zero/core/logx"
)

// Reject reason codes shared by several middlewares
// (多个中间件共用的拒绝原因码)
const (
	reasonTokenMissing  = "token_missing"    // No Bearer token on the request (请求没带 Bearer 令牌)
	reasonSessionDenied = "session_rejected" // Token did not resolve to a live session, see the identity log for the DB state (令牌没解析出有效会话，库里状态见 identity 日志)
	reasonActorMissing  = "actor_missing"    // Admin gate reached without an authenticated actor (进入管理员闸门时缺少登录身份)
	reasonAdminRequired = "admin_required"   // Authenticated actor does not hold admin role (登录身份不具备管理员角色)
)

// logMwReject records which middleware refused a request and why, so a bare 401/403 can be
// traced to a cause. detail may carry stable ids only, never tokens, keys, signatures,
// captcha values or request bodies; the path excludes the query
// (记录是哪个中间件、因为什么拒绝请求，让光秃秃的 401 / 403 能查到原因。detail 只放稳定 id，
// 绝不放令牌、Key、签名、验证码和请求体；路径不含 query)
func logMwReject(r *http.Request, mw, reason, detail string, args ...any) {
	line := fmt.Sprintf("%s reject %s %s: %s", mw, r.Method, r.URL.Path, reason)
	if detail != "" {
		line += " " + fmt.Sprintf(detail, args...)
	}
	logx.WithContext(r.Context()).Info(line)
}

// bizRef renders the business error code of a refusal for the log, which is the
// only trace of why the service said no (把业务拒绝的错误码写进日志，这是 service 拒绝原因在中间件层唯一的线索)
func bizRef(err error) string {
	var be *bizerr.BizError
	if stderrors.As(err, &be) {
		return fmt.Sprintf("ref_code %d msg_id %s", be.RefCode, be.RefMsgId)
	}
	return ""
}
