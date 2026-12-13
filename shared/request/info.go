package request

import (
	"context"
	"errors"
	"net/netip"
)

// Info describes the request itself (请求本身的信息)
type Info struct {
	ID     string     // Server-generated request id, echoed as X-Request-Id (服务端生成的请求 ID，回写到 X-Request-Id)
	IP     netip.Addr // Client address; invalid means unknown (客户端地址；无效值表示未知)
	Agent  string     // User-Agent（客户端标识）
	Method string     // HTTP method (请求方法)
	Path   string     // URL path without query (不含查询串的路径)
}

type infoKey struct{}

// WithInfo stores the request info once per request (每个请求写入一次请求信息)
func WithInfo(ctx context.Context, in Info) context.Context {
	return context.WithValue(ctx, infoKey{}, in)
}

// ErrNoInfo means ctx never passed RequestLogMiddleware: a job, or a route missing it
// from its chain (ctx 没经过 RequestLogMiddleware：任务里调用，或者路由链漏挂了它)
var ErrNoInfo = errors.New("request: no request info in context")

// InfoFrom returns the request info, or ErrNoInfo outside a request
// (取请求信息；请求之外返回 ErrNoInfo)
func InfoFrom(ctx context.Context) (Info, error) {
	in, ok := ctx.Value(infoKey{}).(Info)
	if !ok {
		return Info{}, ErrNoInfo
	}
	return in, nil
}
