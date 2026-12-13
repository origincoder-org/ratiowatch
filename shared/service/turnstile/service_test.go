package turnstile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/models"
)

func TestServiceHotSwitchAndTestingKeyCompatibility(t *testing.T) {
	var currentResp atomic.Value
	currentResp.Store(siteverifyResponse{
		Success:  true,
		Hostname: "ratiowatch.example.com",
		Action:   "login",
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := currentResp.Load().(siteverifyResponse)
		raw, _ := sonic.ConfigStd.Marshal(resp)
		_, _ = w.Write(raw)
	}))
	defer srv.Close()

	var snap atomic.Pointer[models.Snapshot]
	snap.Store(models.NewSnapshot(nil))

	svc := New(Deps{
		Snapshot:   snap.Load,
		Endpoint:   srv.URL,
		HTTPClient: srv.Client(),
	})
	defer svc.Close()

	// 1. Disabled by default -> PublicStatus=(false, "") and Verify passes without token (默认关闭直接放行)
	if enabled, key := svc.PublicStatus(); enabled || key != "" {
		t.Fatalf("disabled PublicStatus() = (%v, %q), want (false, \"\")", enabled, key)
	}
	if err := svc.Verify(context.Background(), "", "203.0.113.1", "login"); err != nil {
		t.Fatalf("Verify when disabled = %v, want nil", err)
	}

	// 2. Hot-enable with site_key + secret_key + site.public_url -> takes effect immediately (热开启立即生效)
	snap.Store(models.NewSnapshot(map[string]string{
		"site.public_url":      "https://ratiowatch.example.com",
		"turnstile.enabled":    "true",
		"turnstile.site_key":   "1x00000000000000000000AA",
		"turnstile.secret_key": "1x0000000000000000000000000000000AA",
	}))
	if enabled, key := svc.PublicStatus(); !enabled || key != "1x00000000000000000000AA" {
		t.Fatalf("enabled PublicStatus() = (%v, %q), want (true, site_key)", enabled, key)
	}
	if err := svc.Verify(context.Background(), "", "203.0.113.1", "login"); !errors.Is(err, bizerr.CaptchaRequired) {
		t.Fatalf("missing token err = %v, want CaptchaRequired", err)
	}
	if err := svc.Verify(context.Background(), "valid-token", "203.0.113.1", "login"); err != nil {
		t.Fatalf("valid token err = %v, want nil", err)
	}
	// Action mismatch fails closed (action 不匹配拒绝)
	if err := svc.Verify(context.Background(), "valid-token", "203.0.113.1", "register"); !errors.Is(err, bizerr.CaptchaFailed) {
		t.Fatalf("action mismatch err = %v, want CaptchaFailed", err)
	}

	// 3. Official Cloudflare testing key with empty action and result_with_testing_key=true passes (官方测试密钥空 action 兼容放行)
	currentResp.Store(siteverifyResponse{
		Success:  true,
		Hostname: "ratiowatch.example.com",
		Action:   "",
		Metadata: siteverifyMetadata{ResultWithTestingKey: true},
	})
	if err := svc.Verify(context.Background(), "dummy-token", "203.0.113.1", "register"); err != nil {
		t.Fatalf("testing key empty action err = %v, want nil", err)
	}

	// 4. Non-testing empty action fails closed (非测试密钥空 action 拒绝)
	currentResp.Store(siteverifyResponse{
		Success:  true,
		Hostname: "ratiowatch.example.com",
		Action:   "",
	})
	if err := svc.Verify(context.Background(), "dummy-token", "203.0.113.1", "register"); !errors.Is(err, bizerr.CaptchaFailed) {
		t.Fatalf("non-testing empty action err = %v, want CaptchaFailed", err)
	}

	// 5. Hot-updating site.public_url immediately updates hostname check (热改 site.public_url 立即同步域名校验)
	currentResp.Store(siteverifyResponse{
		Success:  true,
		Hostname: "ratiowatch.example.com",
		Action:   "login",
	})
	snap.Store(models.NewSnapshot(map[string]string{
		"site.public_url":      "https://new-domain.example.com",
		"turnstile.enabled":    "true",
		"turnstile.site_key":   "1x00000000000000000000AA",
		"turnstile.secret_key": "1x0000000000000000000000000000000AA",
	}))
	if err := svc.Verify(context.Background(), "valid-token", "203.0.113.1", "login"); !errors.Is(err, bizerr.CaptchaFailed) {
		t.Fatalf("hostname mismatch after hot site.public_url update: err = %v, want CaptchaFailed", err)
	}

	// 6. Half-configured snapshot fails closed and hides site_key (半配置走拒绝侧且不返 site_key)
	snap.Store(models.NewSnapshot(map[string]string{
		"turnstile.enabled":  "true",
		"turnstile.site_key": "1x00000000000000000000AA",
	}))
	if enabled, key := svc.PublicStatus(); !enabled || key != "" {
		t.Fatalf("misconfigured PublicStatus() = (%v, %q), want (true, \"\")", enabled, key)
	}
	if err := svc.Verify(context.Background(), "valid-token", "203.0.113.1", "login"); !errors.Is(err, bizerr.CaptchaFailed) {
		t.Fatalf("misconfigured Verify err = %v, want CaptchaFailed", err)
	}
}
