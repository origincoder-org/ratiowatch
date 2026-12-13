package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/request"
)

// versionedAuthenticator mirrors identity.Service's DB + per-user versioned session cache
// so tests prove that role demotion + cache invalidation rejects the very next /api/admin request.
// (复刻 identity.Service 的数据库与按用户版本号失效的缓存机制，验证管理员降权并清缓存后下一次请求立刻返回 403。)
type versionedAuthenticator struct {
	mu      sync.Mutex
	dbRoles map[string]domain.UserRole
	tokens  map[string]string
	userVer map[string]int64
	cache   map[string]struct {
		userID string
		role   domain.UserRole
		ver    int64
	}
}

func (a *versionedAuthenticator) Authenticate(_ context.Context, token string) (request.Actor, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if c, ok := a.cache[token]; ok && a.userVer[c.userID] == c.ver {
		return request.Actor{
			UserID:    c.userID,
			SessionID: "sess-" + c.userID,
			Role:      c.role,
		}, nil
	}

	userID, ok := a.tokens[token]
	if !ok {
		return request.Actor{}, bizerr.Unauthorized
	}
	role := a.dbRoles[userID]
	ver := a.userVer[userID]
	if role.Valid() {
		a.cache[token] = struct {
			userID string
			role   domain.UserRole
			ver    int64
		}{
			userID: userID,
			role:   role,
			ver:    ver,
		}
	}
	return request.Actor{
		UserID:    userID,
		SessionID: "sess-" + userID,
		Role:      role,
	}, nil
}

func (a *versionedAuthenticator) demoteAndInvalidate(userID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dbRoles[userID] = domain.UserRoleUser
	a.userVer[userID]++
}

func TestAdminMiddlewareAuthChainAndRoleRevocation(t *testing.T) {
	auth := &versionedAuthenticator{
		dbRoles: map[string]domain.UserRole{
			"u-admin": domain.UserRoleAdmin,
			"u-user":  domain.UserRoleUser,
			"u-dirty": domain.UserRole(99),
		},
		tokens: map[string]string{
			"tok-admin": "u-admin",
			"tok-user":  "u-user",
			"tok-dirty": "u-dirty",
		},
		userVer: map[string]int64{},
		cache: map[string]struct {
			userID string
			role   domain.UserRole
			ver    int64
		}{},
	}

	chain := NewAuthMiddleware(auth).Handle(
		NewAdminMiddleware().Handle(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	doReq := func(token string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/admin/public/sites", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		chain(rec, req)
		return rec.Code
	}

	// 1. Anonymous request -> 401 (匿名请求必须返回 401)
	if code := doReq(""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want 401", code)
	}
	// 2. Normal user -> 403 (普通用户必须返回 403)
	if code := doReq("tok-user"); code != http.StatusForbidden {
		t.Fatalf("normal user status = %d, want 403", code)
	}
	// 3. Unknown/dirty role value -> 403 fail closed (未知脏角色值一律走拒绝侧返回 403)
	if code := doReq("tok-dirty"); code != http.StatusForbidden {
		t.Fatalf("dirty role status = %d, want 403", code)
	}
	// 4. Admin user succeeds and populates session cache (管理员请求放行并写入缓存)
	if code := doReq("tok-admin"); code != http.StatusOK {
		t.Fatalf("admin initial status = %d, want 200", code)
	}
	if code := doReq("tok-admin"); code != http.StatusOK {
		t.Fatalf("admin cached status = %d, want 200", code)
	}
	// 5. After role demotion + immediate cache invalidation, the very next request is rejected with 403
	// (角色降权并立即失效缓存后，下一次请求必须立刻返回 403)
	auth.demoteAndInvalidate("u-admin")
	if code := doReq("tok-admin"); code != http.StatusForbidden {
		t.Fatalf("demoted admin next request status = %d, want 403", code)
	}
}
