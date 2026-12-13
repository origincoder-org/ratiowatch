package identity

import (
	"context"
	"strings"
	"testing"
)

func TestEnsureBootstrapAdminInputValidation(t *testing.T) {
	svc := New(Deps{})
	ctx := context.Background()

	shortSecret := "Abc123!"
	longSecret := strings.Repeat("Z", 73)
	badUTF8Secret := "BadUtf8\xffSecret"

	cases := []struct {
		name        string
		in          BootstrapAdminInput
		wantAction  string
		wantErr     string
		forbidInErr string
	}{
		{
			name:       "both empty skipped",
			in:         BootstrapAdminInput{},
			wantAction: BootstrapActionSkipped,
		},
		{
			name: "whitespace email with empty password skipped",
			in: BootstrapAdminInput{
				Email: "   ",
				Name:  "Admin",
			},
			wantAction: BootstrapActionSkipped,
		},
		{
			name: "only email rejected",
			in: BootstrapAdminInput{
				Email: "admin@example.com",
			},
			wantErr: "password is required",
		},
		{
			name: "only password rejected without echoing password",
			in: BootstrapAdminInput{
				Password: "ValidPassword123!",
			},
			wantErr:     "email is required",
			forbidInErr: "ValidPassword123!",
		},
		{
			name: "invalid email rejected",
			in: BootstrapAdminInput{
				Email:    "not-an-email",
				Password: "ValidPassword123!",
			},
			wantErr:     "email is invalid",
			forbidInErr: "ValidPassword123!",
		},
		{
			name: "short password rejected without echoing password",
			in: BootstrapAdminInput{
				Email:    "admin@example.com",
				Password: shortSecret,
			},
			wantErr:     "8..72",
			forbidInErr: shortSecret,
		},
		{
			name: "long password rejected without echoing password",
			in: BootstrapAdminInput{
				Email:    "admin@example.com",
				Password: longSecret,
			},
			wantErr:     "8..72",
			forbidInErr: longSecret,
		},
		{
			name: "invalid utf8 password rejected without echoing password",
			in: BootstrapAdminInput{
				Email:    "admin@example.com",
				Password: badUTF8Secret,
			},
			wantErr:     "8..72",
			forbidInErr: badUTF8Secret,
		},
		{
			name: "name exceeding 64 runes rejected",
			in: BootstrapAdminInput{
				Email:    "admin@example.com",
				Password: "ValidPassword123!",
				Name:     strings.Repeat("超", 65),
			},
			wantErr:     "name exceeds 64",
			forbidInErr: "ValidPassword123!",
		},
		{
			name: "valid input with nil db fails cleanly without echoing password",
			in: BootstrapAdminInput{
				Email:    "admin@example.com",
				Password: "ValidPassword123!",
				Name:     "Admin",
			},
			wantErr:     "db dependency is nil",
			forbidInErr: "ValidPassword123!",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := svc.EnsureBootstrapAdmin(ctx, tc.in)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("EnsureBootstrapAdmin() unexpected error: %v", err)
				}
				if res.Action != tc.wantAction || res.UserID != "" {
					t.Fatalf("EnsureBootstrapAdmin() = %+v, want Action=%q UserID=\"\"", res, tc.wantAction)
				}
				return
			}
			if err == nil {
				t.Fatalf("EnsureBootstrapAdmin() = nil, want error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("EnsureBootstrapAdmin() error = %q, want containing %q", err.Error(), tc.wantErr)
			}
			if tc.forbidInErr != "" && strings.Contains(err.Error(), tc.forbidInErr) {
				t.Fatalf("EnsureBootstrapAdmin() error leaked secret: %q", err.Error())
			}
		})
	}
}
