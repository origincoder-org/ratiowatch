package middleware

import (
	"context"
	stderrors "errors"
	"net/http"
	"strings"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

// Authenticator resolves a session token to the actor. The implementation must read the
// user status from the database on every call (it may cache, but must invalidate on
// change), never trust claims inside the token. A disabled user (!CanSignIn()) or an unknown
// status must return bizerr.Unauthorized, never an Actor
// (把会话令牌解析成发起人。实现必须每次从数据库取用户状态（可缓存，但改动处必须立即失效），不信令牌里的声明。
// 用户停用（!CanSignIn()）或状态未知都必须返回 bizerr.Unauthorized，不能返回 Actor)
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (request.Actor, error)
}

// AuthMiddleware authenticates the session token from Authorization: Bearer and puts the
// actor into ctx. Any failure is 401, the only status that logs the client out
// (用 Authorization: Bearer 里的会话令牌鉴权，把发起人写进 ctx。任何失败都是 401，
// 这是唯一让客户端登出的状态码)
type AuthMiddleware struct {
	auth Authenticator
}

// NewAuthMiddleware builds the middleware (构造中间件)
func NewAuthMiddleware(auth Authenticator) *AuthMiddleware { return &AuthMiddleware{auth: auth} }

// Handle authenticates or rejects (鉴权或拒绝)
func (m *AuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			logMwReject(r, "auth", reasonTokenMissing, "")
			httperr.Err(w, r, bizerr.Unauthorized)
			return
		}
		a, err := m.auth.Authenticate(ctx, strings.TrimSpace(token))
		if err != nil {
			var be *bizerr.BizError
			if !stderrors.As(err, &be) {
				logx.WithContext(ctx).Errorf("authenticate %s %s: %v", r.Method, r.URL.Path, err)
				err = bizerr.Internal
			} else {
				// The identity service logs the DB state (revoked, evicted, user disabled); this line names the middleware
				// (identity service 记库里的状态（撤销、挤下线、用户停用），这一行标明是哪个中间件)
				logMwReject(r, "auth", reasonSessionDenied, "%s", bizRef(err))
			}
			httperr.Err(w, r, err)
			return
		}
		// Gate on dirty data: an implementation that returns an empty id must not let the request through
		// (闸门：实现若返回空 ID，不能放行)
		if a.UserID == "" {
			logx.WithContext(ctx).Errorf("authenticate %s %s: invalid actor user_id %q", r.Method, r.URL.Path, a.UserID)
			httperr.Err(w, r, bizerr.Unauthorized)
			return
		}
		next(w, r.WithContext(request.WithActor(ctx, a)))
	}
}
