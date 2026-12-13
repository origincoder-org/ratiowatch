package middleware

import sharedmw "github.com/origincoder-org/ratiowatch/shared/middleware"

// GzipMiddleware is the goctl-named hook for the shared implementation (goctl 按名字引用的转接，实现在 shared/middleware)
type GzipMiddleware = sharedmw.GzipMiddleware

// NewGzipMiddleware builds the shared middleware (构造共享中间件)
func NewGzipMiddleware() *GzipMiddleware { return sharedmw.NewGzipMiddleware() }
