package users_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

func TestPatchMeUpdatesProfile(t *testing.T) {
	api := apitest.New(t)
	c := api.SignupAndVerify("ann@example.com")

	resp := c.Patch("/api/v1/me", map[string]any{
		"first_name": "Annette",
		"bio":        "Host in Nairobi.",
		"phone":      "+254 712 345678",
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if resp.Body["first_name"] != "Annette" {
		t.Errorf("first_name = %v, want Annette", resp.Body["first_name"])
	}
	if resp.Body["bio"] != "Host in Nairobi." {
		t.Errorf("bio = %v", resp.Body["bio"])
	}

	// A partial patch must leave untouched fields alone.
	resp = c.Patch("/api/v1/me", map[string]any{"bio": "Updated."})
	if resp.Body["first_name"] != "Annette" {
		t.Errorf("first_name = %v after a partial patch, want Annette", resp.Body["first_name"])
	}
	if resp.Body["last_name"] != "Mwangi" {
		t.Errorf("last_name = %v after a partial patch, want Mwangi", resp.Body["last_name"])
	}
}

func TestPatchMeValidation(t *testing.T) {
	api := apitest.New(t)
	c := api.SignupAndVerify("ann@example.com")

	tests := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"empty first name", map[string]any{"first_name": ""}, "first_name"},
		{"empty last name", map[string]any{"last_name": "   "}, "last_name"},
		{"overlong bio", map[string]any{"bio": strings.Repeat("a", 1001)}, "bio"},
		{"bad phone", map[string]any{"phone": "not a phone"}, "phone"},
		{"overlong name", map[string]any{"first_name": strings.Repeat("a", 101)}, "first_name"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := c.Patch("/api/v1/me", tc.body)
			if resp.Status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", resp.Status, resp.Raw)
			}
			if resp.ErrField(tc.field) == "" {
				t.Errorf("expected an error on %s; got %s", tc.field, resp.Raw)
			}
		})
	}
}

func TestPatchMePhoneResetsVerification(t *testing.T) {
	api := apitest.New(t)
	c := api.SignupAndVerify("ann@example.com")

	c.Patch("/api/v1/me", map[string]any{"phone": "+254712345678"})
	api.Exec(`UPDATE users SET phone_verified_at = NOW() WHERE lower(email) = 'ann@example.com'`)

	if resp := c.Get("/api/v1/me"); resp.Body["phone_verified"] != true {
		t.Fatalf("setup failed: phone_verified = %v", resp.Body["phone_verified"])
	}

	resp := c.Patch("/api/v1/me", map[string]any{"phone": "+254700000000"})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d; body %s", resp.Status, resp.Raw)
	}
	if resp.Body["phone_verified"] != false {
		t.Error("changing the phone number must clear its verification")
	}

	// Patching the same number back in should not clear anything.
	api.Exec(`UPDATE users SET phone_verified_at = NOW() WHERE lower(email) = 'ann@example.com'`)
	resp = c.Patch("/api/v1/me", map[string]any{"phone": "+254700000000"})
	if resp.Body["phone_verified"] != true {
		t.Error("re-sending the same phone number must not clear its verification")
	}
}

func TestPatchMeRequiresLogin(t *testing.T) {
	api := apitest.New(t)
	resp := api.NewClient().Patch("/api/v1/me", map[string]any{"first_name": "X"})
	if resp.Status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.Status)
	}
}

func TestBecomeHostRequiresVerifiedEmail(t *testing.T) {
	api := apitest.New(t)

	unverified := api.NewClient()
	unverified.Post("/api/v1/auth/signup", apitest.SignupPayload("new@example.com"))
	unverified.Post("/api/v1/auth/login", map[string]any{
		"email": "new@example.com", "password": apitest.Password,
	})

	resp := unverified.Post("/api/v1/me/become-host", nil)
	if resp.Status != http.StatusForbidden || resp.ErrCode() != "email_not_verified" {
		t.Fatalf("got %d %s, want 403 email_not_verified", resp.Status, resp.Raw)
	}

	verified := api.SignupAndVerify("ann@example.com")
	resp = verified.Post("/api/v1/me/become-host", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("got %d %s, want 200", resp.Status, resp.Raw)
	}
	if resp.Body["is_host"] != true {
		t.Errorf("is_host = %v, want true", resp.Body["is_host"])
	}

	// Idempotent: asking twice is not an error.
	resp = verified.Post("/api/v1/me/become-host", nil)
	if resp.Status != http.StatusOK || resp.Body["is_host"] != true {
		t.Errorf("a second call should be a no-op 200; got %d %s", resp.Status, resp.Raw)
	}
}

func TestPublicProfileHidesPrivateFields(t *testing.T) {
	api := apitest.New(t)
	c := api.SignupAndVerify("ann@example.com")
	c.Patch("/api/v1/me", map[string]any{"bio": "Host in Nairobi.", "phone": "+254712345678"})

	var id int64
	if err := api.Pool.QueryRow(context.Background(),
		`SELECT id FROM users WHERE lower(email) = 'ann@example.com'`).Scan(&id); err != nil {
		t.Fatalf("read id: %v", err)
	}

	resp := api.NewClient().Get("/api/v1/users/" + itoa(id))
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	for _, private := range []string{"email", "phone", "last_name", "role", "password_hash"} {
		if _, present := resp.Body[private]; present {
			t.Errorf("the public profile must not carry %q; body %s", private, resp.Raw)
		}
	}
	if resp.Body["first_name"] != "Ann" {
		t.Errorf("first_name = %v, want Ann", resp.Body["first_name"])
	}
	if resp.Body["bio"] != "Host in Nairobi." {
		t.Errorf("bio = %v", resp.Body["bio"])
	}
}

func TestPublicProfileNotFound(t *testing.T) {
	api := apitest.New(t)

	if resp := api.NewClient().Get("/api/v1/users/999999"); resp.Status != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", resp.Status)
	}
	if resp := api.NewClient().Get("/api/v1/users/not-a-number"); resp.Status != http.StatusNotFound {
		t.Errorf("non-numeric id: status = %d, want 404", resp.Status)
	}
}

func TestPublicProfileHiddenForSuspendedUser(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")

	var id int64
	if err := api.Pool.QueryRow(context.Background(),
		`SELECT id FROM users WHERE lower(email) = 'ann@example.com'`).Scan(&id); err != nil {
		t.Fatalf("read id: %v", err)
	}
	api.Exec(`UPDATE users SET status = 'suspended' WHERE id = $1`, id)

	if resp := api.NewClient().Get("/api/v1/users/" + itoa(id)); resp.Status != http.StatusNotFound {
		t.Errorf("a suspended user's profile must be hidden; got %d %s", resp.Status, resp.Raw)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
