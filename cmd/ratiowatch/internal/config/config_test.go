package config

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestStartupConfigMinimalYAMLAndValidation(t *testing.T) {
	keyB64 := base64.StdEncoding.EncodeToString(make([]byte, 32))
	minimalYAML := `
Name: ratiowatch
Host: 127.0.0.1
Port: 18805
Database:
  Driver: postgres
  DSN: "host=127.0.0.1 port=5432 user=test password=test dbname=test sslmode=disable"
Redis:
  Addrs:
    - 127.0.0.1:6379
Secrets:
  Current: k1
  Keys:
    k1: "` + keyB64 + `"
`

	var c Config
	if err := conf.LoadFromYamlBytes([]byte(minimalYAML), &c); err != nil {
		t.Fatalf("LoadFromYamlBytes minimal yaml: %v", err)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("minimal yaml Validate() failed: %v", err)
	}

	cases := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{
			name: "missing current key",
			mutate: func(cfg *Config) {
				cfg.Secrets.Current = "k9"
			},
			wantErr: "secrets",
		},
		{
			name: "invalid base64 key length",
			mutate: func(cfg *Config) {
				cfg.Secrets.Keys = map[string]string{
					"k1": base64.StdEncoding.EncodeToString([]byte("short")),
				}
			},
			wantErr: "secrets",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgCopy := c
			tc.mutate(&cfgCopy)
			err := cfgCopy.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestStartupConfigAdminYAMLAndEnvOverride(t *testing.T) {
	keyB64 := base64.StdEncoding.EncodeToString(make([]byte, 32))
	baseYAML := `
Name: ratiowatch
Host: 127.0.0.1
Port: 18805
Database:
  Driver: postgres
  DSN: "host=127.0.0.1 port=5432 user=test password=test dbname=test sslmode=disable"
Redis:
  Addrs:
    - 127.0.0.1:6379
Secrets:
  Current: k1
  Keys:
    k1: "` + keyB64 + `"
`

	t.Run("omit admin block and env unset", func(t *testing.T) {
		var c Config
		if err := conf.LoadFromYamlBytes([]byte(baseYAML), &c); err != nil {
			t.Fatalf("LoadFromYamlBytes: %v", err)
		}
		if err := c.Validate(); err != nil {
			t.Fatalf("Validate(): %v", err)
		}
		if c.Admin.Email != "" || c.Admin.Password != "" || c.Admin.Name != "" {
			t.Fatalf("unexpected admin config: %+v", c.Admin)
		}
	})

	t.Run("yaml admin block valid", func(t *testing.T) {
		yamlWithAdmin := baseYAML + `
Admin:
  Email: "  Admin@Example.COM "
  Password: "  Secret12  "
  Name: "Site Owner"
`
		var c Config
		if err := conf.LoadFromYamlBytes([]byte(yamlWithAdmin), &c); err != nil {
			t.Fatalf("LoadFromYamlBytes: %v", err)
		}
		if err := c.Validate(); err != nil {
			t.Fatalf("Validate(): %v", err)
		}
		if c.Admin.Password != "  Secret12  " {
			t.Fatalf("password whitespace must not be trimmed, got %q", c.Admin.Password)
		}
	})

	t.Run("env populates omitted admin block", func(t *testing.T) {
		t.Setenv("RATIOWATCH_ADMIN_EMAIL", "env-admin@example.com")
		t.Setenv("RATIOWATCH_ADMIN_PASSWORD", "  EnvPass123! ")
		t.Setenv("RATIOWATCH_ADMIN_NAME", "Env Admin")

		var c Config
		if err := conf.LoadFromYamlBytes([]byte(baseYAML), &c); err != nil {
			t.Fatalf("LoadFromYamlBytes: %v", err)
		}
		if err := c.Validate(); err != nil {
			t.Fatalf("Validate(): %v", err)
		}
		eff := c.EffectiveAdmin()
		if eff.Email != "env-admin@example.com" || eff.Password != "  EnvPass123! " || eff.Name != "Env Admin" {
			t.Fatalf("env did not populate omitted Admin block: %+v", eff)
		}
	})

	t.Run("env overrides yaml admin values", func(t *testing.T) {
		t.Setenv("RATIOWATCH_ADMIN_EMAIL", "override@example.com")
		t.Setenv("RATIOWATCH_ADMIN_PASSWORD", "OverridePass99!")
		t.Setenv("RATIOWATCH_ADMIN_NAME", "Override Name")

		yamlWithAdmin := baseYAML + `
Admin:
  Email: "yaml@example.com"
  Password: "YamlPassword123!"
  Name: "YAML Admin"
`
		var c Config
		if err := conf.LoadFromYamlBytes([]byte(yamlWithAdmin), &c); err != nil {
			t.Fatalf("LoadFromYamlBytes: %v", err)
		}
		if err := c.Validate(); err != nil {
			t.Fatalf("Validate(): %v", err)
		}
		eff := c.EffectiveAdmin()
		if eff.Email != "override@example.com" || eff.Password != "OverridePass99!" || eff.Name != "Override Name" {
			t.Fatalf("env did not override yaml Admin block: %+v", eff)
		}
	})

	t.Run("empty env vars do not clobber yaml admin values", func(t *testing.T) {
		t.Setenv("RATIOWATCH_ADMIN_EMAIL", "")
		t.Setenv("RATIOWATCH_ADMIN_PASSWORD", "")
		t.Setenv("RATIOWATCH_ADMIN_NAME", "")

		yamlWithAdmin := baseYAML + `
Admin:
  Email: "yaml@example.com"
  Password: "YamlPassword123!"
  Name: "YAML Admin"
`
		var c Config
		if err := conf.LoadFromYamlBytes([]byte(yamlWithAdmin), &c); err != nil {
			t.Fatalf("LoadFromYamlBytes: %v", err)
		}
		if err := c.Validate(); err != nil {
			t.Fatalf("Validate(): %v", err)
		}
		eff := c.EffectiveAdmin()
		if eff.Email != "yaml@example.com" || eff.Password != "YamlPassword123!" || eff.Name != "YAML Admin" {
			t.Fatalf("empty env vars clobbered yaml Admin block: %+v", eff)
		}
	})

	t.Run("invalid env admin fails fast during LoadFromYamlBytes without echoing password", func(t *testing.T) {
		badSecret := "Short!"
		t.Setenv("RATIOWATCH_ADMIN_EMAIL", "env-admin@example.com")
		t.Setenv("RATIOWATCH_ADMIN_PASSWORD", badSecret)

		var c Config
		err := conf.LoadFromYamlBytes([]byte(baseYAML), &c)
		if err == nil || !strings.Contains(err.Error(), "admin.password") {
			t.Fatalf("LoadFromYamlBytes() = %v, want admin.password error", err)
		}
		if strings.Contains(err.Error(), badSecret) {
			t.Fatalf("LoadFromYamlBytes() leaked password: %v", err)
		}
	})
}

func TestStartupConfigAdminValidationCases(t *testing.T) {
	keyB64 := base64.StdEncoding.EncodeToString(make([]byte, 32))
	baseCfg := Config{
		Secrets: Secrets{
			Current: "k1",
			Keys: map[string]string{
				"k1": keyB64,
			},
		},
	}

	secretTooShort := "S3cr3t!"
	secretTooLong := strings.Repeat("P", 73)
	secretBadUTF8 := "Secret\xff\xfePassword"

	cases := []struct {
		name        string
		admin       AdminConfig
		wantErr     string
		forbidInErr string
	}{
		{
			name: "both empty with default name is skipped",
			admin: AdminConfig{
				Email:    "   ",
				Password: "",
				Name:     "Admin",
			},
		},
		{
			name: "valid 8-byte password with leading spaces preserved",
			admin: AdminConfig{
				Email:    "admin@example.com",
				Password: "  123456",
				Name:     strings.Repeat("管", 64),
			},
		},
		{
			name: "valid 72-byte password boundary",
			admin: AdminConfig{
				Email:    "admin@example.com",
				Password: strings.Repeat("a", 72),
				Name:     "",
			},
		},
		{
			name: "only email set fails",
			admin: AdminConfig{
				Email: "admin@example.com",
			},
			wantErr: "admin: password is required",
		},
		{
			name: "only password set fails without echoing password",
			admin: AdminConfig{
				Password: "OnlyPassword123!",
			},
			wantErr:     "admin: email is required",
			forbidInErr: "OnlyPassword123!",
		},
		{
			name: "whitespace password alone counts as set and fails missing email",
			admin: AdminConfig{
				Password: "        ",
			},
			wantErr: "admin: email is required",
		},
		{
			name: "invalid email rejected",
			admin: AdminConfig{
				Email:    "Not An Email <a@b.com>",
				Password: "ValidPassword123!",
			},
			wantErr:     "admin.email",
			forbidInErr: "ValidPassword123!",
		},
		{
			name: "password shorter than 8 bytes rejected without echoing secret",
			admin: AdminConfig{
				Email:    "admin@example.com",
				Password: secretTooShort,
			},
			wantErr:     "admin.password",
			forbidInErr: secretTooShort,
		},
		{
			name: "password longer than 72 bytes rejected without echoing secret",
			admin: AdminConfig{
				Email:    "admin@example.com",
				Password: secretTooLong,
			},
			wantErr:     "admin.password",
			forbidInErr: secretTooLong,
		},
		{
			name: "password with invalid utf8 rejected without echoing secret",
			admin: AdminConfig{
				Email:    "admin@example.com",
				Password: secretBadUTF8,
			},
			wantErr:     "admin.password",
			forbidInErr: secretBadUTF8,
		},
		{
			name: "name longer than 64 runes rejected",
			admin: AdminConfig{
				Email:    "admin@example.com",
				Password: "ValidPassword123!",
				Name:     strings.Repeat("管", 65),
			},
			wantErr:     "admin.name",
			forbidInErr: "ValidPassword123!",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := baseCfg
			cfg.Admin = tc.admin
			err := cfg.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() = nil, want error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() = %q, want containing %q", err.Error(), tc.wantErr)
			}
			if tc.forbidInErr != "" && strings.Contains(err.Error(), tc.forbidInErr) {
				t.Fatalf("Validate() error leaked secret: %q", err.Error())
			}
		})
	}
}
