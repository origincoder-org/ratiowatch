package identity_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/models/modelstest"
	"github.com/origincoder-org/ratiowatch/shared/service/identity"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	testDBURLEnv     = "RATIOWATCH_TEST_DB_URL"
	testRedisAddrEnv = "RATIOWATCH_TEST_REDIS_ADDR"
	testRedisDBEnv   = "RATIOWATCH_TEST_REDIS_DB"
)

type bootstrapPGHarness struct {
	db        *gorm.DB
	rdb       *redis.Client
	keyPrefix string
	store     *models.Store
	svc       *identity.Service
	pepper    string
}

func openBootstrapPGHarness(t *testing.T) *bootstrapPGHarness {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv(testDBURLEnv))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv(modelstest.DSNEnv))
	}
	if dsn == "" {
		t.Skipf("%s / %s not set", testDBURLEnv, modelstest.DSNEnv)
	}

	db := modelstest.Open(t, dsn, func(db *gorm.DB) []modelstest.Table {
		return []modelstest.Table{
			models.NewSettingsModel(db),
			models.NewSettingsLogsModel(db),
			models.NewAuthUsersModel(db),
			models.NewAuthSessionsModel(db),
			models.NewAuditLogsModel(db),
		}
	})

	rawKey := make([]byte, 32)
	if _, err := rand.Read(rawKey); err != nil {
		t.Fatalf("generate test keyring key: %v", err)
	}
	keys := map[string]string{
		"k1": base64.StdEncoding.EncodeToString(rawKey),
	}
	kr, err := cryptox.NewKeyring("k1", keys)
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}

	var (
		rdb       *redis.Client
		keyPrefix = "rwtest:" + strings.ReplaceAll(uuid.NewString()[:12], "-", "") + ":"
	)
	if redisAddr := strings.TrimSpace(os.Getenv(testRedisAddrEnv)); redisAddr != "" {
		redisDB := 0
		if rawDB := strings.TrimSpace(os.Getenv(testRedisDBEnv)); rawDB != "" {
			n, err := strconv.Atoi(rawDB)
			if err != nil {
				t.Fatalf("parse %s=%q: %v", testRedisDBEnv, rawDB, err)
			}
			redisDB = n
		}
		rdb = redis.NewClient(&redis.Options{
			Addr: redisAddr,
			DB:   redisDB,
		})
		if err := rdb.Ping(context.Background()).Err(); err != nil {
			_ = rdb.Close()
			t.Fatalf("ping test redis %s db=%d: %v", redisAddr, redisDB, err)
		}
		t.Cleanup(func() {
			// Delete only keys created by this test prefix; never FLUSHDB/FLUSHALL on shared Redis
			// (只删本次测试唯一前缀的键，严禁对共享 Redis 执行 FLUSHDB/FLUSHALL)
			ctx := context.Background()
			iter := rdb.Scan(ctx, 0, keyPrefix+"*", 200).Iterator()
			var toDel []string
			for iter.Next(ctx) {
				toDel = append(toDel, iter.Val())
			}
			if len(toDel) > 0 {
				_ = rdb.Del(ctx, toDel...).Err()
			}
			_ = rdb.Close()
		})
	}

	ctx := context.Background()
	store := models.New(models.Deps{
		DB:      db,
		Keyring: kr,
	})
	if err := store.Start(ctx); err != nil {
		t.Fatalf("store.Start: %v", err)
	}
	t.Cleanup(store.Close)

	if err := store.EnsureAuthPepper(ctx, keys); err != nil {
		t.Fatalf("store.EnsureAuthPepper: %v", err)
	}
	authCfg, _ := store.Now().Auth()
	if len(authCfg.Pepper) < 32 {
		t.Fatalf("auth.pepper was not initialized")
	}

	svc := identity.New(identity.Deps{
		DB:        db,
		Rdb:       rdb,
		Settings:  store,
		KeyPrefix: keyPrefix,
	})
	return &bootstrapPGHarness{
		db:        db,
		rdb:       rdb,
		keyPrefix: keyPrefix,
		store:     store,
		svc:       svc,
		pepper:    authCfg.Pepper,
	}
}

func listAuditLogs(t *testing.T, db *gorm.DB, action string) []models.AuditLogs {
	t.Helper()
	var rows []models.AuditLogs
	q := db.WithContext(context.Background()).Model(&models.AuditLogs{})
	if action != "" {
		q = q.Where("action = ?", action)
	}
	if err := q.Order("created_at ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query audit_logs: %v", err)
	}
	return rows
}

func TestEnsureBootstrapAdminCreateAndIdempotent_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()
	password := "  InitAdminPass123! "

	res1, err := h.svc.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
		Email:    "  RootAdmin@Example.COM ",
		Password: password,
		Name:     "   ",
	})
	if err != nil {
		t.Fatalf("EnsureBootstrapAdmin first call: %v", err)
	}
	if res1.Action != identity.BootstrapActionCreated || res1.UserID == "" {
		t.Fatalf("first call = %+v, want created with non-empty UserID", res1)
	}

	user, err := models.NewAuthUsersModel(h.db).FindByEmail(ctx, "rootadmin@example.com")
	if err != nil || user == nil {
		t.Fatalf("FindByEmail = (%+v, %v), want created user", user, err)
	}
	if user.Id != res1.UserID {
		t.Fatalf("user.Id = %q, want %q", user.Id, res1.UserID)
	}
	if user.Name != "Admin" {
		t.Fatalf("default Name = %q, want Admin", user.Name)
	}
	if user.Role != domain.UserRoleAdmin || user.Status != domain.UserActive {
		t.Fatalf("role/status = (%v, %v), want (admin, active)", user.Role, user.Status)
	}

	ok, err := identity.VerifyPassword(password, user.PasswordHash, h.pepper)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword(exact password with spaces) = (%v, %v), want (true, nil)", ok, err)
	}
	loginRes, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    "rootadmin@example.com",
		Password: password,
		ClientIP: "127.0.0.1",
	})
	if err != nil || loginRes.User.Role != domain.UserRoleAdmin {
		t.Fatalf("Login bootstrap admin = (%+v, %v), want admin", loginRes, err)
	}

	audits := listAuditLogs(t, h.db, "admin.bootstrap_created")
	if len(audits) != 1 {
		t.Fatalf("audit count = %d, want 1", len(audits))
	}
	if audits[0].ActorId != "system" || audits[0].TargetType != "auth_user" || audits[0].TargetId != user.Id {
		t.Fatalf("unexpected audit record: %+v", audits[0])
	}
	if strings.Contains(audits[0].DetailJson, password) || strings.Contains(audits[0].DetailJson, "rootadmin@example.com") {
		t.Fatalf("audit detail leaked raw email or password: %s", audits[0].DetailJson)
	}

	// Second call must be a zero-write idempotent no-op (第二次调用必须零写入且幂等)
	res2, err := h.svc.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
		Email:    "rootadmin@example.com",
		Password: "DifferentPassword999!",
		Name:     "Ignored Name",
	})
	if err != nil {
		t.Fatalf("EnsureBootstrapAdmin second call: %v", err)
	}
	if res2.Action != identity.BootstrapActionUnchanged || res2.UserID != res1.UserID {
		t.Fatalf("second call = %+v, want unchanged with UserID=%q", res2, res1.UserID)
	}
	if got := len(listAuditLogs(t, h.db, "")); got != 1 {
		t.Fatalf("total audits after unchanged restart = %d, want 1", got)
	}
	// Original password must still work (原密码必须继续有效)
	ok, err = identity.VerifyPassword(password, user.PasswordHash, h.pepper)
	if err != nil || !ok {
		t.Fatalf("original password broken after restart")
	}
}

func TestEnsureBootstrapAdminPromoteExistingUserPreservesPasswordAndInvalidatesCache_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	// Create a first account so the next registered account is a regular user (先注册首号使第二个账号为普通用户)
	if _, err := h.svc.Register(ctx, identity.RegisterInput{
		Email:    "first-owner@example.com",
		Password: "FirstOwnerPass123!",
		Nickname: "First Owner",
		ClientIP: "127.0.0.1",
	}); err != nil {
		t.Fatalf("register first user: %v", err)
	}

	oldPass := "OldUserPass123!"
	newPass := "NewConfigPass456!"
	regRes, err := h.svc.Register(ctx, identity.RegisterInput{
		Email:    "alice@example.com",
		Password: oldPass,
		Nickname: "Regular Alice",
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("register regular user: %v", err)
	}
	if regRes.User.Role != domain.UserRoleUser {
		t.Fatalf("expected regular user role, got %v", regRes.User.Role)
	}

	// Authenticate once BEFORE bootstrap to populate the Redis auth cache with UserRoleUser
	// (提权前先鉴权一次预热 Redis 会话缓存为普通用户角色)
	actorBefore, err := h.svc.Authenticate(ctx, regRes.Token)
	if err != nil {
		t.Fatalf("Authenticate before bootstrap: %v", err)
	}
	if actorBefore.Role != domain.UserRoleUser {
		t.Fatalf("actorBefore.Role = %v, want user", actorBefore.Role)
	}
	if h.rdb != nil {
		// Use SCAN instead of KEYS to avoid blocking a shared Redis instance (使用 SCAN 避免阻塞共享 Redis 实例)
		var found bool
		iter := h.rdb.Scan(ctx, 0, h.keyPrefix+"auth:sess:*", 100).Iterator()
		for iter.Next(ctx) {
			found = true
			break
		}
		if err := iter.Err(); err != nil {
			t.Fatalf("scan session cache keys: %v", err)
		}
		if !found {
			t.Fatalf("expected session cache key to be populated before bootstrap")
		}
	}

	// Bootstrap with same email + different password: Strategy A promotes only and preserves old password
	// (使用同邮箱与不同密码执行引导：方案 A 仅提权且保留原密码)
	res, err := h.svc.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
		Email:    "ALICE@example.com",
		Password: newPass,
		Name:     "Overridden Name",
	})
	if err != nil {
		t.Fatalf("EnsureBootstrapAdmin promote: %v", err)
	}
	if res.Action != identity.BootstrapActionPromoted || res.UserID != regRes.User.ID {
		t.Fatalf("promote result = %+v, want promoted user %q", res, regRes.User.ID)
	}

	// Next Authenticate with the OLD cached token must immediately observe UserRoleAdmin
	// (持提权前已缓存的旧令牌立即再次鉴权，必须立刻读到 UserRoleAdmin)
	actorAfter, err := h.svc.Authenticate(ctx, regRes.Token)
	if err != nil {
		t.Fatalf("Authenticate after bootstrap promote: %v", err)
	}
	if actorAfter.Role != domain.UserRoleAdmin {
		t.Fatalf("actorAfter.Role = %v, want admin immediately after InvalidateUser", actorAfter.Role)
	}

	// Verify Strategy A: new configured password fails, old password succeeds, nickname unchanged
	// (校验方案 A：新配置密码不可登录、原密码可登录且显示名保持不变)
	if _, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    "alice@example.com",
		Password: newPass,
		ClientIP: "127.0.0.1",
	}); !errors.Is(err, bizerr.InvalidCredentials) {
		t.Fatalf("Login with newPass = %v, want InvalidCredentials", err)
	}
	loginOld, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    "alice@example.com",
		Password: oldPass,
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login with oldPass failed: %v", err)
	}
	if loginOld.User.Role != domain.UserRoleAdmin || loginOld.User.Nickname != "Regular Alice" {
		t.Fatalf("promoted user profile = %+v, want admin with nickname Regular Alice", loginOld.User)
	}

	audits := listAuditLogs(t, h.db, "admin.bootstrap_promoted")
	if len(audits) != 1 {
		t.Fatalf("promote audit count = %d, want 1", len(audits))
	}
	var detail map[string]string
	if err := sonic.ConfigStd.UnmarshalFromString(audits[0].DetailJson, &detail); err != nil {
		t.Fatalf("unmarshal audit detail: %v", err)
	}
	if detail["from_role"] != "user" || detail["to_role"] != "admin" ||
		detail["from_status"] != "active" || detail["to_status"] != "active" {
		t.Fatalf("unexpected promote audit detail: %+v", detail)
	}
}

func TestEnsureBootstrapAdminReactivateDisabledUser_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	oldPass := "DisabledOldPass1!"
	hash, err := identity.HashPassword(oldPass, h.pepper)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	email := "disabled-ops@example.com"
	user := &models.AuthUsers{
		Email:        &email,
		PasswordHash: hash,
		Name:         "Ops Disabled",
		Role:         domain.UserRoleUser,
		Status:       domain.UserDisabled,
	}
	if err := models.NewAuthUsersModel(h.db).InsertOne(ctx, user); err != nil {
		t.Fatalf("InsertOne disabled user: %v", err)
	}

	res, err := h.svc.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
		Email:    email,
		Password: "IgnoredBootstrapPass2!",
		Name:     "Ignored",
	})
	if err != nil {
		t.Fatalf("EnsureBootstrapAdmin disabled user: %v", err)
	}
	if res.Action != identity.BootstrapActionPromoted || res.UserID != user.Id {
		t.Fatalf("result = %+v, want promoted %q", res, user.Id)
	}

	loginRes, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    email,
		Password: oldPass,
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login reactivated user with old password failed: %v", err)
	}
	if loginRes.User.Role != domain.UserRoleAdmin || loginRes.User.Status != domain.UserActive {
		t.Fatalf("reactivated user = %+v, want active admin", loginRes.User)
	}

	audits := listAuditLogs(t, h.db, "admin.bootstrap_promoted")
	if len(audits) != 1 {
		t.Fatalf("audit count = %d, want 1", len(audits))
	}
	var detail map[string]string
	if err := sonic.ConfigStd.UnmarshalFromString(audits[0].DetailJson, &detail); err != nil {
		t.Fatalf("unmarshal audit detail: %v", err)
	}
	if detail["from_status"] != "disabled" || detail["to_status"] != "active" {
		t.Fatalf("unexpected reactivate audit detail: %+v", detail)
	}
}

func TestEnsureBootstrapAdminRestoreSoftDeleted_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	oldPass := "SoftDeletedOld1!"
	newPass := "RestoredNewPass9!"
	oldHash, err := identity.HashPassword(oldPass, h.pepper)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	email := "deleted-admin@example.com"
	user := &models.AuthUsers{
		Email:        &email,
		PasswordHash: oldHash,
		Name:         "Old Deleted",
		Role:         domain.UserRoleUser,
		Status:       domain.UserActive,
	}
	if err := models.NewAuthUsersModel(h.db).InsertOne(ctx, user); err != nil {
		t.Fatalf("InsertOne user: %v", err)
	}
	// Issue and cache a live session BEFORE soft-deletion to prove restore revokes all legacy tokens
	// (软删前先登录并预热会话缓存，验证复活后同事务吊销旧会话且立即拒绝鉴权)
	oldLogin, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    email,
		Password: oldPass,
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login before soft-delete: %v", err)
	}
	if actor, err := h.svc.Authenticate(ctx, oldLogin.Token); err != nil || actor.UserID != user.Id {
		t.Fatalf("Authenticate before soft-delete = (%+v, %v), want user %q", actor, err, user.Id)
	}
	if err := h.db.WithContext(ctx).Delete(&models.AuthUsers{}, "id = ?", user.Id).Error; err != nil {
		t.Fatalf("soft-delete user: %v", err)
	}

	res, err := h.svc.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
		Email:    email,
		Password: newPass,
		Name:     "Restored Boss",
	})
	if err != nil {
		t.Fatalf("EnsureBootstrapAdmin restore: %v", err)
	}
	if res.Action != identity.BootstrapActionRestored || res.UserID != user.Id {
		t.Fatalf("result = %+v, want restored %q", res, user.Id)
	}

	// Pre-deletion session token MUST be rejected immediately after restore (软删前旧会话令牌复活后必须立刻被拒)
	if _, err := h.svc.Authenticate(ctx, oldLogin.Token); !errors.Is(err, bizerr.Unauthorized) {
		t.Fatalf("Authenticate(oldToken after restore) = %v, want bizerr.Unauthorized", err)
	}

	live, err := models.NewAuthUsersModel(h.db).FindByEmail(ctx, email)
	if err != nil || live == nil {
		t.Fatalf("FindByEmail after restore = (%+v, %v), want live row", live, err)
	}
	if live.Role != domain.UserRoleAdmin || live.Status != domain.UserActive || live.Name != "Restored Boss" {
		t.Fatalf("restored user = %+v, want active admin named Restored Boss", live)
	}

	if _, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    email,
		Password: oldPass,
		ClientIP: "127.0.0.1",
	}); !errors.Is(err, bizerr.InvalidCredentials) {
		t.Fatalf("Login with old deleted password = %v, want InvalidCredentials", err)
	}
	if _, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    email,
		Password: newPass,
		ClientIP: "127.0.0.1",
	}); err != nil {
		t.Fatalf("Login with restored password failed: %v", err)
	}

	audits := listAuditLogs(t, h.db, "admin.bootstrap_restored")
	if len(audits) != 1 || audits[0].TargetId != user.Id {
		t.Fatalf("unexpected restore audits: %+v", audits)
	}
}

func TestEnsureBootstrapAdminConcurrent_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	const workers = 8
	var (
		wg      sync.WaitGroup
		startCh = make(chan struct{})
		results = make([]identity.BootstrapAdminResult, workers)
		errs    = make([]error, workers)
	)
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startCh
			results[idx], errs[idx] = h.svc.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
				Email:    "concurrent-admin@example.com",
				Password: "ConcurrentPass123!",
				Name:     "Concurrent Admin",
			})
		}(i)
	}
	close(startCh)
	wg.Wait()

	var (
		createdCount   int
		unchangedCount int
		seenUserID     string
	)
	for i := range workers {
		if errs[i] != nil {
			t.Fatalf("worker %d failed: %v", i, errs[i])
		}
		if results[i].UserID == "" {
			t.Fatalf("worker %d returned empty UserID: %+v", i, results[i])
		}
		if seenUserID == "" {
			seenUserID = results[i].UserID
		} else if results[i].UserID != seenUserID {
			t.Fatalf("worker %d returned mismatched UserID %q vs %q", i, results[i].UserID, seenUserID)
		}
		switch results[i].Action {
		case identity.BootstrapActionCreated:
			createdCount++
		case identity.BootstrapActionUnchanged:
			unchangedCount++
		default:
			t.Fatalf("worker %d unexpected action %q", i, results[i].Action)
		}
	}
	if createdCount != 1 || unchangedCount != workers-1 {
		t.Fatalf("actions = (created=%d, unchanged=%d), want (1, %d)", createdCount, unchangedCount, workers-1)
	}
	totalUsers, err := models.NewAuthUsersModel(h.db).CountAll(ctx)
	if err != nil || totalUsers != 1 {
		t.Fatalf("CountAll = (%d, %v), want (1, nil)", totalUsers, err)
	}
	if audits := listAuditLogs(t, h.db, "admin.bootstrap_created"); len(audits) != 1 {
		t.Fatalf("created audit count = %d, want 1", len(audits))
	}
}
