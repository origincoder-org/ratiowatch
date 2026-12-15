package identity_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/identity"
)

func strPtrTest(s string) *string {
	return &s
}

func TestUpdateProfileAndNotifyLang_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	reg, err := h.svc.Register(ctx, identity.RegisterInput{
		Email:    "profile@example.com",
		Password: "InitPassword123!",
		Nickname: "OldName",
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if reg.User.NotifyLang != domain.ResponseChinese {
		t.Fatalf("initial NotifyLang = %q, want zh", reg.User.NotifyLang)
	}

	actor, err := h.svc.Authenticate(ctx, reg.Token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	// Update notify_lang only, preserving nickname (仅更新通知语言，不覆盖原昵称)
	me1, err := h.svc.UpdateProfile(ctx, actor, identity.UpdateProfileInput{
		NotifyLang: strPtrTest("en"),
	})
	if err != nil {
		t.Fatalf("UpdateProfile notify_lang: %v", err)
	}
	if me1.User.Nickname != "OldName" || me1.User.NotifyLang != domain.ResponseEnglish {
		t.Fatalf("after notify_lang update = %+v, want nickname=OldName notify_lang=en", me1.User)
	}

	// Update nickname only, preserving notify_lang (仅更新昵称，保留英文通知偏好)
	me2, err := h.svc.UpdateProfile(ctx, actor, identity.UpdateProfileInput{
		Nickname: strPtrTest("  New Nickname  "),
	})
	if err != nil {
		t.Fatalf("UpdateProfile nickname: %v", err)
	}
	if me2.User.Nickname != "New Nickname" || me2.User.NotifyLang != domain.ResponseEnglish {
		t.Fatalf("after nickname update = %+v, want nickname='New Nickname' notify_lang=en", me2.User)
	}

	// Fresh Login and GetMe must both return updated notify_lang (登录与 GetMe 同步返回最新通知语言)
	loginRes, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    "profile@example.com",
		Password: "InitPassword123!",
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login after profile update: %v", err)
	}
	if loginRes.User.NotifyLang != domain.ResponseEnglish || loginRes.User.Nickname != "New Nickname" {
		t.Fatalf("Login profile = %+v, want nickname='New Nickname' notify_lang=en", loginRes.User)
	}
}

func TestChangePasswordRevokesOtherSessionsAndInvalidatesCacheImmediately_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	oldPass := "OldStrongPass123!"
	newPass := "NewStrongPass456!"

	devA, err := h.svc.Register(ctx, identity.RegisterInput{
		Email:     "chpwd@example.com",
		Password:  oldPass,
		Nickname:  "UserA",
		ClientIP:  "10.0.0.1",
		UserAgent: "Device-A",
	})
	if err != nil {
		t.Fatalf("Register devA: %v", err)
	}
	devB, err := h.svc.Login(ctx, identity.LoginInput{
		Email:     "chpwd@example.com",
		Password:  oldPass,
		ClientIP:  "10.0.0.2",
		UserAgent: "Device-B",
	})
	if err != nil {
		t.Fatalf("Login devB: %v", err)
	}
	devC, err := h.svc.Login(ctx, identity.LoginInput{
		Email:     "chpwd@example.com",
		Password:  oldPass,
		ClientIP:  "10.0.0.3",
		UserAgent: "Device-C",
	})
	if err != nil {
		t.Fatalf("Login devC: %v", err)
	}

	// Insert one naturally expired, unrevoked historical session to verify ChangePassword does not revoke,
	// tombstone, or count already-expired sessions (构造 1 条已自然过期且未吊销的历史会话，验证改密不吊销、不写墓碑且不计入总数)
	expiredSess := &models.AuthSessions{
		UserId:    devA.User.ID,
		TokenHash: []byte("expired-historical-token-hash-01"),
		ExpiresAt: time.Now().Add(-time.Hour),
		Ip:        "10.0.0.99",
		UserAgent: "Expired-Device",
	}
	if err := models.NewAuthSessionsModel(h.db).InsertOne(ctx, expiredSess); err != nil {
		t.Fatalf("InsertOne expired historical session: %v", err)
	}

	// Warm Redis auth cache for ALL three devices before ChangePassword
	// (修改密码前先对三台设备执行 Authenticate，确保会话全部进入认证缓存)
	actorA, err := h.svc.Authenticate(ctx, devA.Token)
	if err != nil {
		t.Fatalf("Authenticate devA before change: %v", err)
	}
	if _, err := h.svc.Authenticate(ctx, devB.Token); err != nil {
		t.Fatalf("Authenticate devB before change: %v", err)
	}
	if _, err := h.svc.Authenticate(ctx, devC.Token); err != nil {
		t.Fatalf("Authenticate devC before change: %v", err)
	}

	if h.rdb != nil {
		cachedCount := 0
		iter := h.rdb.Scan(ctx, 0, h.keyPrefix+"auth:sess:*", 100).Iterator()
		for iter.Next(ctx) {
			cachedCount++
		}
		if err := iter.Err(); err != nil {
			t.Fatalf("scan session cache: %v", err)
		}
		if cachedCount < 3 {
			t.Fatalf("expected >= 3 cached sessions in Redis before password change, got %d", cachedCount)
		}
	}

	// Wrong current password must return 401 and leave other sessions untouched
	// (原密码错误返回 401，且不影响其他设备会话)
	if _, err := h.svc.ChangePassword(ctx, actorA, identity.ChangePasswordInput{
		CurrentPassword: "WrongPassword999!",
		NewPassword:     newPass,
	}); !errors.Is(err, bizerr.InvalidCredentials) {
		t.Fatalf("ChangePassword wrong current = %v, want InvalidCredentials", err)
	}
	if _, err := h.svc.Authenticate(ctx, devB.Token); err != nil {
		t.Fatalf("devB should stay valid after rejected password change: %v", err)
	}

	// Valid password change from Device A revokes B & C and immediately evicts their caches
	// (设备 A 改密成功：吊销 B、C 会话并立即失效其缓存，保留设备 A)
	out, err := h.svc.ChangePassword(ctx, actorA, identity.ChangePasswordInput{
		CurrentPassword: oldPass,
		NewPassword:     newPass,
	})
	if err != nil {
		t.Fatalf("ChangePassword valid: %v", err)
	}
	if out.RevokedSessionCount != 2 {
		t.Fatalf("RevokedSessionCount = %d, want 2 (must exclude expired historical session)", out.RevokedSessionCount)
	}
	expiredAfter, err := models.NewAuthSessionsModel(h.db).FindOne(ctx, expiredSess.Id)
	if err != nil || expiredAfter == nil {
		t.Fatalf("FindOne expired session after ChangePassword: (%+v, %v)", expiredAfter, err)
	}
	if expiredAfter.RevokedAt != nil {
		t.Fatalf("expired historical session must stay unrevoked, got revoked_at=%v", expiredAfter.RevokedAt)
	}
	if h.rdb != nil {
		tombstoneCount := 0
		iter := h.rdb.Scan(ctx, 0, h.keyPrefix+"auth:srev:*", 100).Iterator()
		for iter.Next(ctx) {
			tombstoneCount++
		}
		if err := iter.Err(); err != nil {
			t.Fatalf("scan session revocation tombstones: %v", err)
		}
		if tombstoneCount != 2 {
			t.Fatalf("expected exactly 2 Redis revocation tombstones (excluding expired session), got %d", tombstoneCount)
		}
	}

	// Redline assertion: immediate next Authenticate on devB & devC MUST fail with 401, while devA keeps working
	// (红线断言：被吊销的设备 B、C 下一次鉴权必须立刻返回 401，当前设备 A 继续通过)
	if _, err := h.svc.Authenticate(ctx, devB.Token); !errors.Is(err, bizerr.Unauthorized) {
		t.Fatalf("Authenticate(devB after ChangePassword) = %v, want bizerr.Unauthorized", err)
	}
	if _, err := h.svc.Authenticate(ctx, devC.Token); !errors.Is(err, bizerr.Unauthorized) {
		t.Fatalf("Authenticate(devC after ChangePassword) = %v, want bizerr.Unauthorized", err)
	}
	if actorAfter, err := h.svc.Authenticate(ctx, devA.Token); err != nil || actorAfter.SessionID != actorA.SessionID {
		t.Fatalf("Authenticate(devA after ChangePassword) = (%+v, %v), want active session %s", actorAfter, err, actorA.SessionID)
	}

	// Old password fails Login; new password succeeds Login (旧密码不可登录、新密码可登录)
	if _, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    "chpwd@example.com",
		Password: oldPass,
		ClientIP: "10.0.0.4",
	}); !errors.Is(err, bizerr.InvalidCredentials) {
		t.Fatalf("Login with old password = %v, want InvalidCredentials", err)
	}
	if _, err := h.svc.Login(ctx, identity.LoginInput{
		Email:    "chpwd@example.com",
		Password: newPass,
		ClientIP: "10.0.0.4",
	}); err != nil {
		t.Fatalf("Login with new password failed: %v", err)
	}

	// Verify audit_logs entry and ensure no plaintext password or token leaked (核验审计记录且无密码/令牌泄露)
	audits := listAuditLogs(t, h.db, "auth.password_changed")
	if len(audits) != 1 {
		t.Fatalf("password_changed audit count = %d, want 1", len(audits))
	}
	if audits[0].ActorId != actorA.UserID || audits[0].TargetId != actorA.UserID {
		t.Fatalf("unexpected password_changed audit: %+v", audits[0])
	}
	for _, secret := range []string{oldPass, newPass, devA.Token, devB.Token, devC.Token} {
		if strings.Contains(audits[0].DetailJson, secret) {
			t.Fatalf("audit detail leaked secret")
		}
	}

	// When Redis is attached, verify 5 attempts / 15m per-user sliding window triggers 429
	// (当 Redis 可用时，验证改密接口按 user_id 5次/15m 滑窗限频返回 429)
	if h.rdb != nil {
		// Already used 2 attempts above (1 wrong + 1 valid); 3 more wrong attempts fill the 5-attempt window
		for i := 0; i < 3; i++ {
			_, err := h.svc.ChangePassword(ctx, actorA, identity.ChangePasswordInput{
				CurrentPassword: "StillWrongPassword!",
				NewPassword:     "AnotherPassword789!",
			})
			if !errors.Is(err, bizerr.InvalidCredentials) {
				t.Fatalf("attempt %d before limit = %v, want InvalidCredentials", i+3, err)
			}
		}
		_, err := h.svc.ChangePassword(ctx, actorA, identity.ChangePasswordInput{
			CurrentPassword: newPass,
			NewPassword:     "SixthAttemptPass999!",
		})
		if !errors.Is(err, bizerr.TooManyRequests) {
			t.Fatalf("6th ChangePassword attempt = %v, want TooManyRequests", err)
		}
	}
}

func TestListAndRevokeSessionInvalidatesCacheImmediately_PG(t *testing.T) {
	h := openBootstrapPGHarness(t)
	ctx := context.Background()

	u1DevA, err := h.svc.Register(ctx, identity.RegisterInput{
		Email:     "sess-u1@example.com",
		Password:  "UserOnePass123!",
		Nickname:  "UserOne",
		ClientIP:  "198.51.100.1",
		UserAgent: "Browser-A",
	})
	if err != nil {
		t.Fatalf("Register u1DevA: %v", err)
	}
	u1DevB, err := h.svc.Login(ctx, identity.LoginInput{
		Email:     "sess-u1@example.com",
		Password:  "UserOnePass123!",
		ClientIP:  "198.51.100.2",
		UserAgent: "Browser-B",
	})
	if err != nil {
		t.Fatalf("Login u1DevB: %v", err)
	}
	u2Dev, err := h.svc.Register(ctx, identity.RegisterInput{
		Email:     "sess-u2@example.com",
		Password:  "UserTwoPass123!",
		Nickname:  "UserTwo",
		ClientIP:  "198.51.100.3",
		UserAgent: "Browser-Other",
	})
	if err != nil {
		t.Fatalf("Register u2Dev: %v", err)
	}

	// Warm auth cache for all 3 sessions (踢出前先预热全部会话的认证缓存)
	actor1A, err := h.svc.Authenticate(ctx, u1DevA.Token)
	if err != nil {
		t.Fatalf("Authenticate u1DevA: %v", err)
	}
	actor1B, err := h.svc.Authenticate(ctx, u1DevB.Token)
	if err != nil {
		t.Fatalf("Authenticate u1DevB: %v", err)
	}
	actor2, err := h.svc.Authenticate(ctx, u2Dev.Token)
	if err != nil {
		t.Fatalf("Authenticate u2Dev: %v", err)
	}
	if h.rdb != nil {
		cachedCount := 0
		iter := h.rdb.Scan(ctx, 0, h.keyPrefix+"auth:sess:*", 100).Iterator()
		for iter.Next(ctx) {
			cachedCount++
		}
		if err := iter.Err(); err != nil {
			t.Fatalf("scan session cache before revoke: %v", err)
		}
		if cachedCount < 3 {
			t.Fatalf("expected >= 3 warmed session cache keys in Redis before RevokeSession, got %d", cachedCount)
		}
	}

	sessions, err := h.svc.ListSessions(ctx, actor1A)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("ListSessions len = %d, want 2", len(sessions))
	}
	seenCurrent, seenOther := false, false
	for _, s := range sessions {
		if s.ID == actor1A.SessionID {
			if !s.IsCurrent {
				t.Fatalf("expected session %s to have IsCurrent=true", s.ID)
			}
			seenCurrent = true
		} else if s.ID == actor1B.SessionID {
			if s.IsCurrent {
				t.Fatalf("expected session %s to have IsCurrent=false", s.ID)
			}
			seenOther = true
		} else {
			t.Fatalf("unexpected foreign session %s in ListSessions", s.ID)
		}
	}
	if !seenCurrent || !seenOther {
		t.Fatalf("missing expected sessions: current=%v other=%v", seenCurrent, seenOther)
	}

	// Self-revoke -> 400 Invalid; cross-user revoke -> 404 SessionNotFound (踢自己返 400，跨用户返 404)
	if err := h.svc.RevokeSession(ctx, actor1A, actor1A.SessionID); !errors.Is(err, bizerr.Invalid) {
		t.Fatalf("RevokeSession(self) = %v, want bizerr.Invalid", err)
	}
	if err := h.svc.RevokeSession(ctx, actor1A, actor2.SessionID); !errors.Is(err, bizerr.SessionNotFound) {
		t.Fatalf("RevokeSession(foreign) = %v, want bizerr.SessionNotFound", err)
	}
	// User 2 session must remain completely unaffected (他人会话不受跨租户踢出尝试影响)
	if _, err := h.svc.Authenticate(ctx, u2Dev.Token); err != nil {
		t.Fatalf("u2Dev should stay valid after cross-user revoke attempt: %v", err)
	}

	// Revoke Device B from Device A (设备 A 踢出设备 B)
	if err := h.svc.RevokeSession(ctx, actor1A, actor1B.SessionID); err != nil {
		t.Fatalf("RevokeSession(u1DevB): %v", err)
	}

	// Redline assertion: Device B MUST be rejected with 401 on the very next Authenticate, while Device A still passes
	// (红线断言：被踢会话 B 下一次鉴权必须立刻返回 401，当前会话 A 保持有效)
	if _, err := h.svc.Authenticate(ctx, u1DevB.Token); !errors.Is(err, bizerr.Unauthorized) {
		t.Fatalf("Authenticate(u1DevB after RevokeSession) = %v, want bizerr.Unauthorized", err)
	}
	if actorAfter, err := h.svc.Authenticate(ctx, u1DevA.Token); err != nil || actorAfter.SessionID != actor1A.SessionID {
		t.Fatalf("Authenticate(u1DevA after RevokeSession) = (%+v, %v), want active session", actorAfter, err)
	}

	// Re-revoking an already revoked session returns 404 (重复踢出已吊销会话返回 404)
	if err := h.svc.RevokeSession(ctx, actor1A, actor1B.SessionID); !errors.Is(err, bizerr.SessionNotFound) {
		t.Fatalf("second RevokeSession(u1DevB) = %v, want bizerr.SessionNotFound", err)
	}

	// ListSessions now returns only the current session (活跃列表仅剩当前会话)
	afterList, err := h.svc.ListSessions(ctx, actor1A)
	if err != nil {
		t.Fatalf("ListSessions after revoke: %v", err)
	}
	if len(afterList) != 1 || afterList[0].ID != actor1A.SessionID || !afterList[0].IsCurrent {
		t.Fatalf("ListSessions after revoke = %+v, want only current session %s", afterList, actor1A.SessionID)
	}

	// Audit log recorded (核验审计日志)
	audits := listAuditLogs(t, h.db, "auth.session_revoked")
	if len(audits) != 1 || audits[0].ActorId != actor1A.UserID || audits[0].TargetId != actor1B.SessionID {
		t.Fatalf("unexpected session_revoked audits: %+v", audits)
	}
}
