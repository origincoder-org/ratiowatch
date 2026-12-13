package middleware

import sharedmw "github.com/origincoder-org/ratiowatch/shared/middleware"

// AdminMiddleware is the goctl-named hook for the shared implementation (goctl 按名字引用的转接，实现在 shared/middleware)
type AdminMiddleware = sharedmw.AdminMiddleware

// NewAdminMiddleware builds the shared admin authorization middleware (构造共享管理员鉴权中间件)
func NewAdminMiddleware() *AdminMiddleware {
	return sharedmw.NewAdminMiddleware()
}
