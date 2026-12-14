package identity

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
)

func strPtr(s string) *string {
	return &s
}

func TestUpdateProfileInputValidation(t *testing.T) {
	svc := New(Deps{})
	ctx := context.Background()
	actor := request.Actor{
		UserID:    "user-1",
		SessionID: "sess-1",
		Role:      domain.UserRoleUser,
	}

	cases := []struct {
		name      string
		actor     request.Actor
		in        UpdateProfileInput
		wantBiz   error
		wantInErr string
	}{
		{
			name:    "missing actor rejected",
			actor:   request.Actor{},
			in:      UpdateProfileInput{Nickname: strPtr("Alice")},
			wantBiz: bizerr.Unauthorized,
		},
		{
			name:    "nickname over 64 runes rejected",
			actor:   actor,
			in:      UpdateProfileInput{Nickname: strPtr(strings.Repeat("昵", 65))},
			wantBiz: bizerr.FieldTooLong,
		},
		{
			name:    "unsupported notify_lang rejected",
			actor:   actor,
			in:      UpdateProfileInput{NotifyLang: strPtr("fr")},
			wantBiz: bizerr.FieldInvalid,
		},
		{
			name:      "valid zh update proceeds to db check",
			actor:     actor,
			in:        UpdateProfileInput{Nickname: strPtr("  Alice  "), NotifyLang: strPtr("zh")},
			wantInErr: "db dependency is nil",
		},
		{
			name:      "valid en update proceeds to db check",
			actor:     actor,
			in:        UpdateProfileInput{NotifyLang: strPtr("en")},
			wantInErr: "db dependency is nil",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdateProfile(ctx, tc.actor, tc.in)
			if err == nil {
				t.Fatalf("UpdateProfile() = nil, want error")
			}
			if tc.wantBiz != nil && !errors.Is(err, tc.wantBiz) {
				t.Fatalf("UpdateProfile() err = %v, want %v", err, tc.wantBiz)
			}
			if tc.wantInErr != "" && !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("UpdateProfile() err = %q, want containing %q", err.Error(), tc.wantInErr)
			}
		})
	}
}

func TestChangePasswordInputValidation(t *testing.T) {
	svc := New(Deps{})
	ctx := context.Background()
	actor := request.Actor{
		UserID:    "user-1",
		SessionID: "sess-1",
		Role:      domain.UserRoleUser,
	}

	cases := []struct {
		name      string
		actor     request.Actor
		in        ChangePasswordInput
		wantBiz   error
		wantInErr string
	}{
		{
			name:  "missing actor rejected",
			actor: request.Actor{},
			in: ChangePasswordInput{
				CurrentPassword: "OldPassword123!",
				NewPassword:     "NewPassword456!",
			},
			wantBiz: bizerr.Unauthorized,
		},
		{
			name:  "empty current password rejected",
			actor: actor,
			in: ChangePasswordInput{
				CurrentPassword: "",
				NewPassword:     "NewPassword456!",
			},
			wantBiz: bizerr.FieldInvalid,
		},
		{
			name:  "short new password rejected",
			actor: actor,
			in: ChangePasswordInput{
				CurrentPassword: "OldPassword123!",
				NewPassword:     "short7!",
			},
			wantBiz: bizerr.FieldInvalid,
		},
		{
			name:  "overlong new password rejected",
			actor: actor,
			in: ChangePasswordInput{
				CurrentPassword: "OldPassword123!",
				NewPassword:     strings.Repeat("x", 73),
			},
			wantBiz: bizerr.FieldInvalid,
		},
		{
			name:  "identical new and current password rejected",
			actor: actor,
			in: ChangePasswordInput{
				CurrentPassword: "SamePassword123!",
				NewPassword:     "SamePassword123!",
			},
			wantBiz: bizerr.FieldInvalid,
		},
		{
			name:  "valid input proceeds to db check",
			actor: actor,
			in: ChangePasswordInput{
				CurrentPassword: "OldPassword123!",
				NewPassword:     "NewPassword456!",
			},
			wantInErr: "db dependency is nil",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ChangePassword(ctx, tc.actor, tc.in)
			if err == nil {
				t.Fatalf("ChangePassword() = nil, want error")
			}
			if tc.wantBiz != nil && !errors.Is(err, tc.wantBiz) {
				t.Fatalf("ChangePassword() err = %v, want %v", err, tc.wantBiz)
			}
			if tc.wantInErr != "" && !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("ChangePassword() err = %q, want containing %q", err.Error(), tc.wantInErr)
			}
		})
	}
}

func TestRevokeSessionInputValidation(t *testing.T) {
	svc := New(Deps{})
	ctx := context.Background()
	actor := request.Actor{
		UserID:    "user-1",
		SessionID: "sess-current",
		Role:      domain.UserRoleUser,
	}

	cases := []struct {
		name      string
		actor     request.Actor
		targetID  string
		wantBiz   error
		wantInErr string
	}{
		{
			name:     "missing actor rejected",
			actor:    request.Actor{},
			targetID: "sess-other",
			wantBiz:  bizerr.Unauthorized,
		},
		{
			name:     "empty session id rejected",
			actor:    actor,
			targetID: "   ",
			wantBiz:  bizerr.FieldInvalid,
		},
		{
			name:     "revoking current session returns 400 Invalid",
			actor:    actor,
			targetID: "sess-current",
			wantBiz:  bizerr.Invalid,
		},
		{
			name:      "revoking other session proceeds to db check",
			actor:     actor,
			targetID:  "sess-other",
			wantInErr: "db dependency is nil",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.RevokeSession(ctx, tc.actor, tc.targetID)
			if err == nil {
				t.Fatalf("RevokeSession() = nil, want error")
			}
			if tc.wantBiz != nil && !errors.Is(err, tc.wantBiz) {
				t.Fatalf("RevokeSession() err = %v, want %v", err, tc.wantBiz)
			}
			if tc.wantInErr != "" && !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("RevokeSession() err = %q, want containing %q", err.Error(), tc.wantInErr)
			}
		})
	}
}

func TestToUserProfileNormalizesNotifyLang(t *testing.T) {
	email := "demo@example.com"
	u := &models.AuthUsers{
		Id:         "u-1",
		Email:      &email,
		Name:       "Demo",
		NotifyLang: "unknown",
		Role:       domain.UserRoleUser,
		Status:     domain.UserActive,
	}
	got := toUserProfile(u)
	if got.NotifyLang != domain.ResponseChinese {
		t.Fatalf("toUserProfile NotifyLang = %q, want %q", got.NotifyLang, domain.ResponseChinese)
	}
	u.NotifyLang = "en"
	if gotEn := toUserProfile(u); gotEn.NotifyLang != domain.ResponseEnglish {
		t.Fatalf("toUserProfile NotifyLang = %q, want %q", gotEn.NotifyLang, domain.ResponseEnglish)
	}
}
