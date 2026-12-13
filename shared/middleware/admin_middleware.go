package middleware

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/origincoder-org/ratiowatch/shared/request"
)

// AdminMiddleware enforces administrator privileges on /api/admin/* routes.
// It expects AuthMiddleware to run beforehand and populate request.Actor from DB/cache;
// missing actors are rejected with 401 and non-admin or unknown/dirty roles are rejected with 403.
// (强制要求 /api/admin/* 路由具备管理员权限：缺身份返回 401，非管理员或脏角色值一律返回 403。)
type AdminMiddleware struct{}

// NewAdminMiddleware builds the admin authorization middleware (构造管理员鉴权中间件)
func NewAdminMiddleware() *AdminMiddleware {
	return &AdminMiddleware{}
}

// Handle checks that the authenticated actor holds UserRoleAdmin before forwarding to next
// (校验已登录发起人具备管理员角色，否则拒绝)
func (m *AdminMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := request.ActorFrom(r.Context())
		if !ok || actor.UserID == "" {
			logMwReject(r, "admin", reasonActorMissing, "")
			httperr.Err(w, r, bizerr.Unauthorized)
			return
		}
		if !actor.Role.IsAdmin() {
			logMwReject(r, "admin", reasonAdminRequired, "user_id=%s role=%d", actor.UserID, actor.Role)
			httperr.Err(w, r, bizerr.Forbidden)
			return
		}
		next(w, r)
	}
}
