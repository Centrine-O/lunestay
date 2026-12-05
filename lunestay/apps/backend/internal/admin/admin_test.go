package admin_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

// userID reads an account's id straight from the database.
func userID(t *testing.T, api *apitest.API, email string) int64 {
	t.Helper()
	var id int64
	err := api.Pool.QueryRow(context.Background(),
		`SELECT id FROM users WHERE lower(email) = lower($1)`, email).Scan(&id)
	if err != nil {
		t.Fatalf("read id for %s: %v", email, err)
	}
	return id
}

// makeAdmin promotes an account, as the CLI does.
func makeAdmin(t *testing.T, api *apitest.API, email string) {
	t.Helper()
	api.Exec(`UPDATE users SET role = 'admin' WHERE lower(email) = lower($1)`, email)
}

func TestAdminSuspendRevokesSessions(t *testing.T) {
	api := apitest.New(t)

	admin := api.SignupAndVerify("admin@example.com")
	makeAdmin(t, api, "admin@example.com")

	victim := api.SignupAndVerify("ben@example.com")
	victimID := userID(t, api, "ben@example.com")

	if resp := victim.Get("/api/v1/me"); resp.Status != http.StatusOK {
		t.Fatalf("the victim should start logged in; got %d", resp.Status)
	}

	resp := admin.Post("/api/v1/admin/users/"+strconv.FormatInt(victimID, 10)+"/suspend", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("suspend: %d %s", resp.Status, resp.Raw)
	}

	if resp := victim.Get("/api/v1/me"); resp.Status != http.StatusUnauthorized {
		t.Errorf("a suspended user must be logged out everywhere; got %d", resp.Status)
	}
	if resp := api.NewClient().Get("/api/v1/users/" + strconv.FormatInt(victimID, 10)); resp.Status != http.StatusNotFound {
		t.Errorf("a suspended user's public profile must be hidden; got %d", resp.Status)
	}
	if resp := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ben@example.com", "password": apitest.Password,
	}); resp.Status != http.StatusForbidden {
		t.Errorf("a suspended user must not be able to log in; got %d %s", resp.Status, resp.Raw)
	}
}

func TestAdminUnsuspendRestoresAccess(t *testing.T) {
	api := apitest.New(t)

	admin := api.SignupAndVerify("admin@example.com")
	makeAdmin(t, api, "admin@example.com")
	api.SignupAndVerify("ben@example.com")
	benID := strconv.FormatInt(userID(t, api, "ben@example.com"), 10)

	admin.Post("/api/v1/admin/users/"+benID+"/suspend", nil)

	resp := admin.Post("/api/v1/admin/users/"+benID+"/unsuspend", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("unsuspend: %d %s", resp.Status, resp.Raw)
	}

	if login := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ben@example.com", "password": apitest.Password,
	}); login.Status != http.StatusOK {
		t.Errorf("an unsuspended user should be able to log in; got %d %s", login.Status, login.Raw)
	}
}

func TestNonAdminCannotSuspend(t *testing.T) {
	api := apitest.New(t)

	plain := api.SignupAndVerify("ann@example.com")
	api.SignupAndVerify("ben@example.com")
	benID := strconv.FormatInt(userID(t, api, "ben@example.com"), 10)

	resp := plain.Post("/api/v1/admin/users/"+benID+"/suspend", nil)
	if resp.Status != http.StatusForbidden || resp.ErrCode() != "forbidden" {
		t.Errorf("got %d %s, want 403 forbidden", resp.Status, resp.Raw)
	}

	if login := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ben@example.com", "password": apitest.Password,
	}); login.Status != http.StatusOK {
		t.Errorf("the target must be unaffected; got %d", login.Status)
	}
}

func TestAnonymousCannotSuspend(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ben@example.com")
	benID := strconv.FormatInt(userID(t, api, "ben@example.com"), 10)

	resp := api.NewClient().Post("/api/v1/admin/users/"+benID+"/suspend", nil)
	if resp.Status != http.StatusUnauthorized {
		t.Errorf("got %d, want 401", resp.Status)
	}
}

func TestAdminLookupByEmail(t *testing.T) {
	api := apitest.New(t)

	admin := api.SignupAndVerify("admin@example.com")
	makeAdmin(t, api, "admin@example.com")
	api.SignupAndVerify("ben@example.com")
	benID := userID(t, api, "ben@example.com")

	// Case and whitespace are normalised the same way everywhere else.
	resp := admin.Get("/api/v1/admin/users?email=%20BEN%40Example.COM%20")
	if resp.Status != http.StatusOK {
		t.Fatalf("lookup: %d %s", resp.Status, resp.Raw)
	}
	if got, want := resp.Body["id"], float64(benID); got != want {
		t.Errorf("id = %v, want %v", got, want)
	}
	if resp.Body["email"] != "ben@example.com" {
		t.Errorf("email = %v", resp.Body["email"])
	}
	if resp.Body["status"] != "active" {
		t.Errorf("status = %v, want active", resp.Body["status"])
	}

	if missing := admin.Get("/api/v1/admin/users?email=nobody@example.com"); missing.Status != http.StatusNotFound {
		t.Errorf("unknown email: %d, want 404", missing.Status)
	}
}

func TestAdminLookupRequiresAdmin(t *testing.T) {
	api := apitest.New(t)
	plain := api.SignupAndVerify("ann@example.com")

	resp := plain.Get("/api/v1/admin/users?email=ann@example.com")
	if resp.Status != http.StatusForbidden {
		t.Errorf("got %d, want 403", resp.Status)
	}
}
