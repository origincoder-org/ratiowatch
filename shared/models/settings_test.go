package models

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
)

func testKeyring(t *testing.T) (*cryptox.Keyring, map[string]string) {
	t.Helper()
	k1Raw := make([]byte, 32)
	k2Raw := make([]byte, 32)
	for i := range k1Raw {
		k1Raw[i] = byte(i + 1)
		k2Raw[i] = byte(100 + i)
	}
	keys := map[string]string{
		"k1": base64.StdEncoding.EncodeToString(k1Raw),
		"k2": base64.StdEncoding.EncodeToString(k2Raw),
	}
	kr, err := cryptox.NewKeyring("k1", keys)
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}
	return kr, keys
}

func TestCatalogSevenGroupsAndSeedBindings(t *testing.T) {
	wantOrder := []string{
		GroupSite,
		GroupAuth,
		GroupTurnstile,
		GroupProbe,
		GroupNotify,
		GroupProxy,
		GroupPublic,
	}
	if !slices.Equal(AdminEditableGroups, wantOrder) {
		t.Fatalf("AdminEditableGroups = %v, want %v", AdminEditableGroups, wantOrder)
	}
	if VersionKey != "rw:settings:version" {
		t.Fatalf("VersionKey = %q, want rw:settings:version", VersionKey)
	}

	bound := make(map[string]bool, len(envSeedBindings))
	for _, b := range envSeedBindings {
		if _, _, ok := fieldByID(b.settingID); !ok {
			t.Fatalf("envSeedBinding %s references unknown setting %s", b.envKey, b.settingID)
		}
		bound[b.settingID] = true
	}
	for _, g := range catalog {
		for _, f := range g.Fields {
			id := g.ID(f)
			if f.Immutable {
				continue
			}
			if !bound[id] {
				t.Fatalf("editable setting %s is missing from envSeedBindings", id)
			}
		}
	}
}

func TestSnapshotDefaultsAndLegacySessionTTL(t *testing.T) {
	def := NewSnapshot(nil)
	if def.PublicURL() != "" || def.MirrorURL() != "" {
		t.Fatalf("expected empty site URLs")
	}
	authCfg, _ := def.Auth()
	if !authCfg.RegisterEnabled || authCfg.SessionTTL != 2592000*time.Second {
		t.Fatalf("unexpected default Auth: %+v", authCfg)
	}
	tsCfg := def.Turnstile()
	if tsCfg.Enabled || tsCfg.Misconfigured || tsCfg.UseProxy {
		t.Fatalf("unexpected default Turnstile: %+v", tsCfg)
	}
	probeCfg := def.Probe()
	if !probeCfg.Enabled || probeCfg.Interval != 300*time.Second || probeCfg.Timeout != 15*time.Second ||
		probeCfg.MaxFailStreak != 3 || probeCfg.MaxSitesPerUser != 50 {
		t.Fatalf("unexpected default Probe: %+v", probeCfg)
	}
	notifyCfg := def.Notify()
	if !notifyCfg.Enabled || notifyCfg.MaxChannelsPerUser != 20 {
		t.Fatalf("unexpected default Notify: %+v", notifyCfg)
	}
	proxyCfg := def.Proxy()
	if proxyCfg.Enabled || proxyCfg.Configured() || !proxyCfg.ForProbe || !proxyCfg.ForTelegram || proxyCfg.ForAllNotify {
		t.Fatalf("unexpected default Proxy: %+v", proxyCfg)
	}
	pubCfg := def.Public()
	if !pubCfg.Enabled || !pubCfg.DefaultPublishSnapshot || pubCfg.ProbeInterval != 21600*time.Second ||
		pubCfg.RecheckCooldown != 600*time.Second || pubCfg.SnapshotRateLimit != 10 || pubCfg.IndexMinDays != 3 ||
		pubCfg.FeaturedSiteURL != defaultPublicFeaturedSiteURL || pubCfg.FeaturedSiteHost() != "origincoder.com" {
		t.Fatalf("unexpected default Public: %+v", pubCfg)
	}

	// Legacy auth.sessionTTL fallback when auth.session_ttl_seconds is absent (新键缺失时兼容旧键 auth.sessionTTL)
	legacySnap := NewSnapshot(map[string]string{
		"auth.sessionTTL": "86400",
	})
	aLegacy, ok := legacySnap.Auth()
	if !ok || aLegacy.SessionTTL != 86400*time.Second {
		t.Fatalf("legacy Auth() = (%+v, %v), want 86400s and true", aLegacy, ok)
	}
	// New key takes precedence over legacy key (新键优先于旧键)
	bothSnap := NewSnapshot(map[string]string{
		"auth.sessionTTL":          "86400",
		"auth.session_ttl_seconds": "7200",
	})
	aBoth, _ := bothSnap.Auth()
	if aBoth.SessionTTL != 7200*time.Second {
		t.Fatalf("new key SessionTTL = %v, want 7200s", aBoth.SessionTTL)
	}
}

func TestDeriveAuthPepperCompatibilityAndRotation(t *testing.T) {
	_, keys := testKeyring(t)

	// Explicit env wins when >= 32 chars (显式环境变量优先)
	explicit := strings.Repeat("a", 32)
	gotExplicit, err := DeriveAuthPepper(keys, "  "+explicit+"  ")
	if err != nil || gotExplicit != explicit {
		t.Fatalf("DeriveAuthPepper(explicit) = (%q, %v), want %q", gotExplicit, err, explicit)
	}

	// Too short explicit env fails without echoing value (过短显式值拒绝且不回显原文)
	shortSecret := "too-short-secret-value"
	if _, err := DeriveAuthPepper(keys, shortSecret); err == nil || strings.Contains(err.Error(), shortSecret) {
		t.Fatalf("expected safe error for short explicit pepper, got %v", err)
	}

	// Matches legacy HMAC-SHA256(k1, "ratiowatch:auth:pepper:v1") byte-for-byte (与现行派生公式字节级一致)
	k1Raw, _ := base64.StdEncoding.DecodeString(keys["k1"])
	mac := hmac.New(sha256.New, k1Raw)
	_, _ = mac.Write([]byte("ratiowatch:auth:pepper:v1"))
	wantHex := hex.EncodeToString(mac.Sum(nil))

	derived, err := DeriveAuthPepper(keys, "")
	if err != nil || derived != wantHex {
		t.Fatalf("DeriveAuthPepper(k1) = (%q, %v), want %q", derived, err, wantHex)
	}

	// Rotating Secrets.Current to k2 (keeping k1 in Keys) yields identical pepper (轮换主密钥后派生结果不变)
	keysWithK3 := map[string]string{
		"k1": keys["k1"],
		"k2": keys["k2"],
		"k3": keys["k2"],
	}
	derivedRotated, err := DeriveAuthPepper(keysWithK3, "")
	if err != nil || derivedRotated != wantHex {
		t.Fatalf("DeriveAuthPepper after rotation = (%q, %v), want %q", derivedRotated, err, wantHex)
	}

	// Without k1, falls back to lexicographically smallest key ID (无 k1 时取字典序最小键)
	noK1 := map[string]string{
		"z9": keys["k2"],
		"a0": keys["k1"],
	}
	derivedFallback, err := DeriveAuthPepper(noK1, "")
	if err != nil || derivedFallback != wantHex {
		t.Fatalf("DeriveAuthPepper(lex smallest) = (%q, %v), want %q", derivedFallback, err, wantHex)
	}
}

func TestTurnstileFailClosedStateMachine(t *testing.T) {
	cases := []struct {
		name              string
		values            map[string]string
		corrupt           map[string]bool
		wantEnabled       bool
		wantMisconfigured bool
		wantSiteKey       string
		wantSecretKey     string
		wantUseProxy      bool
	}{
		{
			name:              "all empty -> disabled",
			values:            map[string]string{},
			wantEnabled:       false,
			wantMisconfigured: false,
		},
		{
			name: "explicit false with keys -> disabled",
			values: map[string]string{
				"turnstile.enabled":    "false",
				"turnstile.site_key":   "site-1",
				"turnstile.secret_key": "secret-1",
			},
			wantEnabled:       false,
			wantMisconfigured: false,
		},
		{
			name: "explicit false even with corrupt secret -> disabled",
			values: map[string]string{
				"turnstile.enabled": "false",
			},
			corrupt: map[string]bool{
				"turnstile.secret_key": true,
			},
			wantEnabled:       false,
			wantMisconfigured: false,
		},
		{
			name: "unset enabled with both valid keys -> enabled",
			values: map[string]string{
				"turnstile.site_key":   "1x00000000000000000000AA",
				"turnstile.secret_key": "1x0000000000000000000000000000000AA",
				"turnstile.use_proxy":  "true",
			},
			wantEnabled:       true,
			wantMisconfigured: false,
			wantSiteKey:       "1x00000000000000000000AA",
			wantSecretKey:     "1x0000000000000000000000000000000AA",
			wantUseProxy:      true,
		},
		{
			name: "explicit true with both valid keys -> enabled",
			values: map[string]string{
				"turnstile.enabled":    "true",
				"turnstile.site_key":   "site-ok",
				"turnstile.secret_key": "secret-ok",
			},
			wantEnabled:       true,
			wantMisconfigured: false,
			wantSiteKey:       "site-ok",
			wantSecretKey:     "secret-ok",
		},
		{
			name: "explicit true missing secret -> fail-closed misconfigured",
			values: map[string]string{
				"turnstile.enabled":  "true",
				"turnstile.site_key": "site-only",
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name: "unset enabled with half-configured site_key -> fail-closed misconfigured",
			values: map[string]string{
				"turnstile.site_key": "site-only",
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name:   "corrupt undecryptable secret with unset enabled -> fail-closed misconfigured",
			values: map[string]string{},
			corrupt: map[string]bool{
				"turnstile.secret_key": true,
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name: "dirty enabled value -> fail-closed misconfigured",
			values: map[string]string{
				"turnstile.enabled": "yes",
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name:   "corrupt enabled row -> fail-closed misconfigured",
			values: map[string]string{},
			corrupt: map[string]bool{
				"turnstile.enabled": true,
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name: "key containing whitespace -> fail-closed misconfigured",
			values: map[string]string{
				"turnstile.enabled":    "true",
				"turnstile.site_key":   "bad key",
				"turnstile.secret_key": "secret-ok",
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name: "dirty use_proxy with unset enabled -> fail-closed misconfigured",
			values: map[string]string{
				"turnstile.site_key":   "site-ok",
				"turnstile.secret_key": "secret-ok",
				"turnstile.use_proxy":  "yes",
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name: "corrupt use_proxy row with enabled=true -> fail-closed misconfigured",
			values: map[string]string{
				"turnstile.enabled":    "true",
				"turnstile.site_key":   "site-ok",
				"turnstile.secret_key": "secret-ok",
			},
			corrupt: map[string]bool{
				"turnstile.use_proxy": true,
			},
			wantEnabled:       true,
			wantMisconfigured: true,
		},
		{
			name: "dirty use_proxy with explicit enabled=false -> stays disabled",
			values: map[string]string{
				"turnstile.enabled":   "false",
				"turnstile.use_proxy": "yes",
			},
			wantEnabled:       false,
			wantMisconfigured: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := &Snapshot{
				values:  tc.values,
				corrupt: tc.corrupt,
			}
			got := snap.Turnstile()
			if got.Enabled != tc.wantEnabled || got.Misconfigured != tc.wantMisconfigured ||
				got.SiteKey != tc.wantSiteKey || got.SecretKey != tc.wantSecretKey || got.UseProxy != tc.wantUseProxy {
				t.Fatalf("Turnstile() = %+v, want enabled=%v misconfigured=%v site=%q secret=%q useProxy=%v",
					got, tc.wantEnabled, tc.wantMisconfigured, tc.wantSiteKey, tc.wantSecretKey, tc.wantUseProxy)
			}
		})
	}

	// Verify Store.build marks undecryptable secret_key and dirty use_proxy as corrupt -> fail-closed
	// (验证数据库密文解密失败与 use_proxy 脏值均触发走拒绝侧)
	kr, _ := testKeyring(t)
	store := New(Deps{Keyring: kr})
	snap := store.build(context.Background(), []Settings{
		{Id: "turnstile.secret_key", Value: "v1.k1.corrupt-ciphertext", Secret: true},
	})
	ts := snap.Turnstile()
	if !ts.Enabled || !ts.Misconfigured {
		t.Fatalf("undecryptable turnstile.secret_key must fail closed, got %+v", ts)
	}
	sealedSecret, err := kr.Seal([]byte("1x0000000000000000000000000000000AA"), aad("turnstile.secret_key"))
	if err != nil {
		t.Fatalf("seal secret: %v", err)
	}
	snapDirtyProxy := store.build(context.Background(), []Settings{
		{Id: "turnstile.site_key", Value: "1x00000000000000000000AA", Secret: false},
		{Id: "turnstile.secret_key", Value: sealedSecret, Secret: true},
		{Id: "turnstile.use_proxy", Value: "invalid_bool", Secret: false},
	})
	tsDirtyProxy := snapDirtyProxy.Turnstile()
	if !tsDirtyProxy.Enabled || !tsDirtyProxy.Misconfigured {
		t.Fatalf("dirty turnstile.use_proxy row must fail closed, got %+v", tsDirtyProxy)
	}
}

func TestBuildAdminGroupsTurnstileImplicitEnabledEcho(t *testing.T) {
	kr, _ := testKeyring(t)
	store := New(Deps{Keyring: kr})
	sealedSecret, err := kr.Seal([]byte("1x0000000000000000000000000000000AA"), aad("turnstile.secret_key"))
	if err != nil {
		t.Fatalf("seal secret: %v", err)
	}

	cases := []struct {
		name           string
		rows           []Settings
		wantEnabledVal string
		wantIsSet      bool
		wantConfigured bool
	}{
		{
			name:           "all empty -> enabled stays empty (default false)",
			rows:           nil,
			wantEnabledVal: "",
			wantIsSet:      false,
			wantConfigured: false,
		},
		{
			name: "both keys set without enabled row -> implicitly active, echo value=true",
			rows: []Settings{
				{Id: "turnstile.site_key", Value: "1x00000000000000000000AA", Secret: false},
				{Id: "turnstile.secret_key", Value: sealedSecret, Secret: true},
			},
			wantEnabledVal: "true",
			wantIsSet:      false,
			wantConfigured: true,
		},
		{
			name: "half-configured fail-closed without enabled row -> echo value=true, configured=false",
			rows: []Settings{
				{Id: "turnstile.site_key", Value: "1x00000000000000000000AA", Secret: false},
			},
			wantEnabledVal: "true",
			wantIsSet:      false,
			wantConfigured: false,
		},
		{
			name: "explicit enabled=false with keys -> echo value=false, isSet=true",
			rows: []Settings{
				{Id: "turnstile.enabled", Value: "false", Secret: false},
				{Id: "turnstile.site_key", Value: "1x00000000000000000000AA", Secret: false},
				{Id: "turnstile.secret_key", Value: sealedSecret, Secret: true},
			},
			wantEnabledVal: "false",
			wantIsSet:      true,
			wantConfigured: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := store.build(context.Background(), tc.rows)
			groups := buildAdminGroups([]string{GroupTurnstile}, tc.rows, snap, kr)
			if len(groups) != 1 {
				t.Fatalf("got %d groups, want 1", len(groups))
			}
			if groups[0].Configured != tc.wantConfigured {
				t.Fatalf("Configured = %v, want %v", groups[0].Configured, tc.wantConfigured)
			}
			var enabledField *AdminSettingFieldView
			for i := range groups[0].Fields {
				if groups[0].Fields[i].Key == enabledKey {
					enabledField = &groups[0].Fields[i]
					break
				}
			}
			if enabledField == nil {
				t.Fatalf("turnstile.enabled field missing")
			}
			if enabledField.Value != tc.wantEnabledVal || enabledField.IsSet != tc.wantIsSet {
				t.Fatalf("turnstile.enabled = (value=%q, isSet=%v), want (value=%q, isSet=%v)",
					enabledField.Value, enabledField.IsSet, tc.wantEnabledVal, tc.wantIsSet)
			}
		})
	}
}

func TestPrepareGroupSaveRulesAndSecretPreservation(t *testing.T) {
	kr, _ := testKeyring(t)

	// 1. Immutable auth.pepper must be rejected (不可变字段拒绝修改)
	authGroup, _ := lookup(GroupAuth)
	if _, _, err := prepareGroupSave(authGroup, nil, map[string]string{
		"pepper": strings.Repeat("x", 64),
	}, kr); !errors.Is(err, bizerr.InvalidField("pepper")) {
		t.Fatalf("editing immutable auth.pepper: err = %v, want InvalidField", err)
	}

	// 2. Unknown key must be rejected (未知键拒绝)
	if _, _, err := prepareGroupSave(authGroup, nil, map[string]string{
		"unknown_key": "123",
	}, kr); !errors.Is(err, bizerr.InvalidField("unknown_key")) {
		t.Fatalf("unknown key: err = %v, want InvalidField", err)
	}

	// 3. Turnstile blank secret preserves existing ciphertext while toggling use_proxy (留空密钥保留旧密文)
	tsGroup, _ := lookup(GroupTurnstile)
	oldSecret := "1x0000000000000000000000000000000AA"
	sealedOld, err := kr.Seal([]byte(oldSecret), aad("turnstile.secret_key"))
	if err != nil {
		t.Fatalf("seal old secret: %v", err)
	}
	existing := map[string]Settings{
		"turnstile.enabled":    {Id: "turnstile.enabled", Value: "true", Secret: false},
		"turnstile.site_key":   {Id: "turnstile.site_key", Value: "1x00000000000000000000AA", Secret: false},
		"turnstile.secret_key": {Id: "turnstile.secret_key", Value: sealedOld, Secret: true},
	}
	toUpsert, changedKeys, err := prepareGroupSave(tsGroup, existing, map[string]string{
		"enabled":    "true",
		"site_key":   "1x00000000000000000000AA",
		"secret_key": "",
		"use_proxy":  "true",
	}, kr)
	if err != nil {
		t.Fatalf("prepareGroupSave blank secret: %v", err)
	}
	if !slices.Equal(changedKeys, []string{"turnstile.use_proxy"}) {
		t.Fatalf("changedKeys = %v, want [turnstile.use_proxy]", changedKeys)
	}
	if len(toUpsert) != 1 || toUpsert[0].Id != "turnstile.use_proxy" || toUpsert[0].Value != "true" {
		t.Fatalf("unexpected toUpsert: %+v", toUpsert)
	}

	// 4. Enabling Turnstile without keys fails required check (开启 Turnstile 缺少必填键拒绝)
	if _, _, err := prepareGroupSave(tsGroup, nil, map[string]string{
		"enabled":  "true",
		"site_key": "1x00000000000000000000AA",
	}, kr); !errors.Is(err, bizerr.InvalidField("secret_key")) {
		t.Fatalf("missing required secret_key: err = %v, want InvalidField", err)
	}

	// 5. Site URL trailing slash trimmed on save (站点地址保存时去末尾斜杠)
	siteGroup, _ := lookup(GroupSite)
	siteUpsert, siteChanged, err := prepareGroupSave(siteGroup, nil, map[string]string{
		"public_url": "https://ratiowatch.example.com/",
	}, kr)
	if err != nil {
		t.Fatalf("prepareGroupSave site: %v", err)
	}
	if !slices.Equal(siteChanged, []string{"site.public_url"}) || len(siteUpsert) != 1 || siteUpsert[0].Value != "https://ratiowatch.example.com" {
		t.Fatalf("unexpected site upsert: %+v changed=%v", siteUpsert, siteChanged)
	}
}

func TestBuildSecretHintAndOnChange(t *testing.T) {
	if got := BuildSecretHint("proxy.url", "socks5h://secretuser:superpass@10.0.0.5:1080"); got != "socks5h://***:1080" {
		t.Fatalf("proxy.url hint = %q, want socks5h://***:1080", got)
	}
	if got := BuildSecretHint("turnstile.secret_key", "1x0000000000000000000000000000000AA"); got != "***00AA" {
		t.Fatalf("turnstile.secret_key hint = %q, want ***00AA", got)
	}
	if got := BuildSecretHint("turnstile.secret_key", "short"); got != "***" {
		t.Fatalf("short secret hint = %q, want ***", got)
	}

	store := New(Deps{})
	var notified []string
	store.OnChange(func(_ []string) {
		panic("listener panic must be recovered")
	})
	store.OnChange(func(groups []string) {
		notified = append(notified, groups...)
	})
	store.notifyOnChange([]string{GroupSite, GroupPublic})
	if !slices.Equal(notified, []string{GroupSite, GroupPublic}) {
		t.Fatalf("notified = %v, want [site public]", notified)
	}
}

func TestPublicFeaturedSiteURLSettings(t *testing.T) {
	t.Run("snapshot_resolution_and_host_extraction", func(t *testing.T) {
		cases := []struct {
			name     string
			snap     *Snapshot
			wantURL  string
			wantHost string
		}{
			{
				name:     "nil_snapshot_uses_default",
				snap:     nil,
				wantURL:  "https://origincoder.com",
				wantHost: "origincoder.com",
			},
			{
				name:     "unset_snapshot_uses_default",
				snap:     NewSnapshot(map[string]string{}),
				wantURL:  "https://origincoder.com",
				wantHost: "origincoder.com",
			},
			{
				name:     "explicit_empty_disables_default_pinning",
				snap:     NewSnapshot(map[string]string{"public.featured_site_url": ""}),
				wantURL:  "",
				wantHost: "",
			},
			{
				name:     "custom_https_trims_slash_and_normalizes_host",
				snap:     NewSnapshot(map[string]string{"public.featured_site_url": "HTTPS://Partner.Example.COM/pricing/"}),
				wantURL:  "HTTPS://Partner.Example.COM/pricing",
				wantHost: "partner.example.com",
			},
			{
				name:     "custom_http_with_port_extracts_hostname",
				snap:     NewSnapshot(map[string]string{"public.featured_site_url": "http://relay.example.org:8080/"}),
				wantURL:  "http://relay.example.org:8080",
				wantHost: "relay.example.org",
			},
			{
				name:     "invalid_scheme_fails_closed_to_empty",
				snap:     NewSnapshot(map[string]string{"public.featured_site_url": "javascript:alert(1)"}),
				wantURL:  "",
				wantHost: "",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				pub := tc.snap.Public()
				if pub.FeaturedSiteURL != tc.wantURL || pub.FeaturedSiteHost() != tc.wantHost {
					t.Fatalf("Public() = {URL:%q Host:%q}, want {URL:%q Host:%q}", pub.FeaturedSiteURL, pub.FeaturedSiteHost(), tc.wantURL, tc.wantHost)
				}
			})
		}
	})

	t.Run("admin_validation_save_and_explicit_clear", func(t *testing.T) {
		g, ok := lookup(GroupPublic)
		if !ok {
			t.Fatal("public group not found")
		}

		// Clearing unset built-in default must produce an explicit empty row (清空未写库的默认值必须落盘空串行)
		rows, changed, err := prepareGroupSave(g, map[string]Settings{}, map[string]string{
			"featured_site_url": "",
		}, nil)
		if err != nil {
			t.Fatalf("clear featured_site_url failed: %v", err)
		}
		if len(rows) != 1 || rows[0].Id != "public.featured_site_url" || rows[0].Value != "" {
			t.Fatalf("unexpected upsert rows on clear: %+v", rows)
		}
		if !slices.Equal(changed, []string{"public.featured_site_url"}) {
			t.Fatalf("changed = %v, want [public.featured_site_url]", changed)
		}

		// Reject non-http/https schemes and embedded credentials (拒绝非法协议与嵌密 URL)
		for _, bad := range []string{"javascript:alert(1)", "ftp://example.com", "https://user:pass@example.com", "origincoder.com"} {
			if _, _, err := prepareGroupSave(g, map[string]Settings{}, map[string]string{
				"featured_site_url": bad,
			}, nil); err == nil {
				t.Errorf("prepareGroupSave accepted invalid featured_site_url %q", bad)
			}
		}

		// Valid URL strips trailing slash (合法 URL 去除尾部斜杠)
		rows, _, err = prepareGroupSave(g, map[string]Settings{}, map[string]string{
			"featured_site_url": "https://partner.example.com/",
		}, nil)
		if err != nil {
			t.Fatalf("valid featured_site_url failed: %v", err)
		}
		if len(rows) != 1 || rows[0].Value != "https://partner.example.com" {
			t.Fatalf("unexpected normalized value: %+v", rows)
		}

		// Store.build records explicit empty rows and ChangedGroups detects transition (构建快照识别显式空值并触发变更检测)
		s := New(Deps{})
		before := s.build(t.Context(), nil)
		after := s.build(t.Context(), []Settings{{Id: "public.featured_site_url", Value: ""}})
		if before.Public().FeaturedSiteURL != defaultPublicFeaturedSiteURL {
			t.Fatalf("before URL = %q, want default", before.Public().FeaturedSiteURL)
		}
		if after.Public().FeaturedSiteURL != "" {
			t.Fatalf("after URL = %q, want empty", after.Public().FeaturedSiteURL)
		}
		if diff := after.ChangedGroups(before); !slices.Equal(diff, []string{GroupPublic}) {
			t.Fatalf("ChangedGroups = %v, want [public]", diff)
		}

		// Admin view reflects default when unset and empty when explicitly cleared (后台视图在未写库时回显默认、显式清空后回显空串)
		unsetViews := buildAdminGroups([]string{GroupPublic}, nil, before, nil)
		clearedViews := buildAdminGroups([]string{GroupPublic}, []Settings{{Id: "public.featured_site_url", Value: ""}}, after, nil)
		findFeatured := func(groups []AdminSettingGroupView) AdminSettingFieldView {
			for _, grp := range groups {
				for _, f := range grp.Fields {
					if f.Key == "featured_site_url" {
						return f
					}
				}
			}
			t.Fatal("featured_site_url field missing from admin view")
			return AdminSettingFieldView{}
		}
		if v := findFeatured(unsetViews); v.Value != defaultPublicFeaturedSiteURL || v.DefaultValue != defaultPublicFeaturedSiteURL {
			t.Fatalf("unset admin view = %+v, want Value & DefaultValue = %q", v, defaultPublicFeaturedSiteURL)
		}
		if v := findFeatured(clearedViews); v.Value != "" {
			t.Fatalf("cleared admin view Value = %q, want empty", v.Value)
		}
	})
}

func TestPerUserQuotaSettings(t *testing.T) {
	cases := []struct {
		name         string
		values       map[string]string
		corrupt      map[string]bool
		wantSites    int
		wantChannels int
	}{
		{
			name:         "unset falls back to defaults",
			values:       map[string]string{},
			wantSites:    50,
			wantChannels: 20,
		},
		{
			name: "explicit zero means unlimited",
			values: map[string]string{
				"probe.max_sites_per_user":     "0",
				"notify.max_channels_per_user": "0",
			},
			wantSites:    0,
			wantChannels: 0,
		},
		{
			name: "custom values within range",
			values: map[string]string{
				"probe.max_sites_per_user":     "120",
				"notify.max_channels_per_user": "35",
			},
			wantSites:    120,
			wantChannels: 35,
		},
		{
			name: "negative or above max fails closed to defaults",
			values: map[string]string{
				"probe.max_sites_per_user":     "-1",
				"notify.max_channels_per_user": "999",
			},
			wantSites:    50,
			wantChannels: 20,
		},
		{
			name: "corrupt row fails closed to defaults",
			values: map[string]string{
				"probe.max_sites_per_user":     "0",
				"notify.max_channels_per_user": "0",
			},
			corrupt: map[string]bool{
				"probe.max_sites_per_user":     true,
				"notify.max_channels_per_user": true,
			},
			wantSites:    50,
			wantChannels: 20,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := &Snapshot{
				values:  tc.values,
				corrupt: tc.corrupt,
			}
			if got := snap.Probe().MaxSitesPerUser; got != tc.wantSites {
				t.Fatalf("MaxSitesPerUser = %d, want %d", got, tc.wantSites)
			}
			if got := snap.Notify().MaxChannelsPerUser; got != tc.wantChannels {
				t.Fatalf("MaxChannelsPerUser = %d, want %d", got, tc.wantChannels)
			}
		})
	}
}
