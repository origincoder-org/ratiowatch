package middleware

import sharedmw "github.com/origincoder-org/ratiowatch/shared/middleware"

// AuthMiddleware is the goctl-named hook for the shared implementation (goctl 按名字引用的转接，实现在 shared/middleware)
type AuthMiddleware = sharedmw.AuthMiddleware

// NewAuthMiddleware builds the shared middleware (构造共享中间件)
func NewAuthMiddleware(auth sharedmw.Authenticator) *AuthMiddleware {
	return sharedmw.NewAuthMiddleware(auth)
}
