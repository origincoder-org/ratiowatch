package request

import (
	"context"

	"github.com/origincoder-org/ratiowatch/shared/domain"
)

// Actor is who is making the request. The auth middleware fills it from the database, and
// logic reads identity only from here (请求的发起人。鉴权中间件从数据库取值填入；logic 只从这里取身份)
type Actor struct {
	UserID    string          // Authenticated user (已登录用户)
	SessionID string          // Session of the token (令牌所属会话)
	Role      domain.UserRole // Authenticated user role from DB/cache (数据库中的用户角色)
}

type actorKey struct{}

// WithActor stores the actor (写入发起人)
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the actor and whether one was set; callers must treat false as
// unauthenticated, never as an empty but valid identity
// (取发起人及是否已设置；false 必须当作未登录，不能当成一个空的合法身份)
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}
