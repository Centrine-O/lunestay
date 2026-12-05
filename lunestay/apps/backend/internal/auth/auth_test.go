package auth_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSignupNewThenVerifyLogsIn(t *testing.T) {
	api := newAPI(t)
	c := api.newClient()

	resp := c.post("/api/v1/auth/signup", signupPayload("ann@example.com"))
	if resp.Status != http.StatusAccepted {
		t.Fatalf("signup status = %d, want 202; body %s", resp.Status, resp.Raw)
	}
	if got := resp.Body["status"]; got != "check_email" {
		t.Errorf("signup body status = %v, want check_email", got)
	}
	if resp.sessionCookie() != nil {
		t.Error("signup must not log the user in")
	}

	token := api.tokenFromMail("ann@example.com")
	resp = c.post("/api/v1/auth/verify-email", map[string]any{"token": token})
	if resp.Status != http.StatusOK {
		t.Fatalf("verify status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if resp.sessionCookie() == nil {
		t.Error("verifying the email should log the user in")
	}

	me := c.get("/api/v1/me")
	if me.Status != http.StatusOK {
		t.Fatalf("GET /me status = %d, want 200; body %s", me.Status, me.Raw)
	}
	if me.Body["email_verified"] != true {
		t.Errorf("email_verified = %v, want true", me.Body["email_verified"])
	}
	if me.Body["email"] != "ann@example.com" {
		t.Errorf("email = %v, want ann@example.com", me.Body["email"])
	}
	if _, leaked := me.Body["password_hash"]; leaked {
		t.Error("/me must never expose password_hash")
	}
}

// Review Focus 1: case and whitespace must not create a second account, and
// must not tell a stranger whether an address is already registered.
func TestSignupExistingEmailIsIndistinguishable(t *testing.T) {
	api := newAPI(t)

	first := api.newClient().post("/api/v1/auth/signup", signupPayload("  Ann@Example.COM "))
	if first.Status != http.StatusAccepted {
		t.Fatalf("first signup status = %d; body %s", first.Status, first.Raw)
	}
	if subject := api.lastSubject("ann@example.com"); !strings.Contains(subject, "Verify") {
		t.Errorf("first mail subject = %q, want the verification mail", subject)
	}

	second := api.newClient().post("/api/v1/auth/signup", signupPayload("ANN@example.com"))
	if second.Status != first.Status || second.Raw != first.Raw {
		t.Errorf("a repeat signup must look identical:\n first  %d %s\n second %d %s",
			first.Status, first.Raw, second.Status, second.Raw)
	}
	if n := api.countUsers(); n != 1 {
		t.Errorf("users table has %d rows, want 1", n)
	}
	if subject := api.lastSubject("ann@example.com"); !strings.Contains(subject, "tried to sign up") {
		t.Errorf("second mail subject = %q, want the signup-attempt mail", subject)
	}
}

func TestLoginNormalizesEmail(t *testing.T) {
	api := newAPI(t)
	api.signupAndVerify("  Ann@Example.COM ")

	c := api.newClient()
	resp := c.post("/api/v1/auth/login", map[string]any{
		"email":    "ann@example.com",
		"password": "correct horse battery",
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if resp.sessionCookie() == nil {
		t.Error("a successful login must set the session cookie")
	}
	if resp.Body["email"] != "ann@example.com" {
		t.Errorf("stored email = %v, want the trimmed, lowercased form", resp.Body["email"])
	}
}

func TestLoginWrongPasswordAndUnknownEmailAreIndistinguishable(t *testing.T) {
	api := newAPI(t)
	api.signupAndVerify("ann@example.com")

	wrong := api.newClient().post("/api/v1/auth/login", map[string]any{
		"email":    "ann@example.com",
		"password": "not the password",
	})
	unknown := api.newClient().post("/api/v1/auth/login", map[string]any{
		"email":    "nobody@example.com",
		"password": "not the password",
	})

	if wrong.Status != http.StatusUnauthorized || wrong.errCode() != "invalid_credentials" {
		t.Errorf("wrong password: %d %s", wrong.Status, wrong.Raw)
	}
	if unknown.Status != wrong.Status || unknown.Raw != wrong.Raw {
		t.Errorf("an unknown email must answer exactly like a wrong password:\n wrong   %d %s\n unknown %d %s",
			wrong.Status, wrong.Raw, unknown.Status, unknown.Raw)
	}
}

// Review Focus 2: a verification link is good once, and not after it expires.
func TestVerifyTokenReuseAndExpiry(t *testing.T) {
	t.Run("reuse", func(t *testing.T) {
		api := newAPI(t)
		c := api.newClient()
		c.post("/api/v1/auth/signup", signupPayload("reuse@example.com"))
		token := api.tokenFromMail("reuse@example.com")

		if resp := c.post("/api/v1/auth/verify-email", map[string]any{"token": token}); resp.Status != http.StatusOK {
			t.Fatalf("first use: %d %s", resp.Status, resp.Raw)
		}
		resp := api.newClient().post("/api/v1/auth/verify-email", map[string]any{"token": token})
		if resp.Status != http.StatusBadRequest || resp.errCode() != "invalid_token" {
			t.Errorf("second use: %d %s, want 400 invalid_token", resp.Status, resp.Raw)
		}
	})

	t.Run("expiry", func(t *testing.T) {
		api := newAPI(t)
		c := api.newClient()
		c.post("/api/v1/auth/signup", signupPayload("expired@example.com"))
		token := api.tokenFromMail("expired@example.com")

		api.clock.advance(25 * time.Hour)

		resp := c.post("/api/v1/auth/verify-email", map[string]any{"token": token})
		if resp.Status != http.StatusBadRequest || resp.errCode() != "invalid_token" {
			t.Errorf("expired token: %d %s, want 400 invalid_token", resp.Status, resp.Raw)
		}
	})
}

func TestResetFlowRevokesSessions(t *testing.T) {
	api := newAPI(t)
	clientA := api.signupAndVerify("ann@example.com")

	if resp := clientA.get("/api/v1/me"); resp.Status != http.StatusOK {
		t.Fatalf("client A should start logged in: %d", resp.Status)
	}

	if resp := api.newClient().post("/api/v1/auth/forgot-password",
		map[string]any{"email": "ann@example.com"}); resp.Status != http.StatusAccepted {
		t.Fatalf("forgot-password status = %d, want 202", resp.Status)
	}

	token := api.tokenFromMail("ann@example.com")
	clientB := api.newClient()
	resp := clientB.post("/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": "a brand new password",
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("reset status = %d, want 200; body %s", resp.Status, resp.Raw)
	}

	if resp := clientA.get("/api/v1/me"); resp.Status != http.StatusUnauthorized {
		t.Errorf("client A should be logged out after the reset; got %d", resp.Status)
	}

	old := api.newClient().post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "correct horse battery",
	})
	if old.Status != http.StatusUnauthorized {
		t.Errorf("the old password should no longer work; got %d", old.Status)
	}

	fresh := api.newClient().post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "a brand new password",
	})
	if fresh.Status != http.StatusOK {
		t.Errorf("the new password should work; got %d %s", fresh.Status, fresh.Raw)
	}

	again := api.newClient().post("/api/v1/auth/reset-password", map[string]any{
		"token": token, "password": "yet another password",
	})
	if again.Status != http.StatusBadRequest || again.errCode() != "invalid_token" {
		t.Errorf("reusing a reset token: %d %s, want 400 invalid_token", again.Status, again.Raw)
	}
}

func TestResetTokenExpiresInAnHour(t *testing.T) {
	api := newAPI(t)
	api.signupAndVerify("ann@example.com")
	api.newClient().post("/api/v1/auth/forgot-password", map[string]any{"email": "ann@example.com"})
	token := api.tokenFromMail("ann@example.com")

	api.clock.advance(61 * time.Minute)

	resp := api.newClient().post("/api/v1/auth/reset-password", map[string]any{
		"token": token, "password": "a brand new password",
	})
	if resp.Status != http.StatusBadRequest || resp.errCode() != "invalid_token" {
		t.Errorf("expired reset token: %d %s, want 400 invalid_token", resp.Status, resp.Raw)
	}
}

func TestForgotPasswordDoesNotRevealAccounts(t *testing.T) {
	api := newAPI(t)
	api.signupAndVerify("ann@example.com")

	known := api.newClient().post("/api/v1/auth/forgot-password", map[string]any{"email": "ann@example.com"})
	unknown := api.newClient().post("/api/v1/auth/forgot-password", map[string]any{"email": "nobody@example.com"})

	if known.Status != http.StatusAccepted {
		t.Fatalf("known email: %d %s", known.Status, known.Raw)
	}
	if unknown.Status != known.Status || unknown.Raw != known.Raw {
		t.Errorf("an unknown email must answer identically:\n known   %d %s\n unknown %d %s",
			known.Status, known.Raw, unknown.Status, unknown.Raw)
	}
	if _, sent := api.mailer.Last("nobody@example.com"); sent {
		t.Error("no mail should go to an address with no account")
	}
}

func TestRateLimitLogin(t *testing.T) {
	api := newAPI(t)
	api.signupAndVerify("ann@example.com")

	var last response
	for i := 0; i < 11; i++ {
		last = api.newClient().post("/api/v1/auth/login", map[string]any{
			"email": "ann@example.com", "password": "wrong password",
		})
	}

	if last.Status != http.StatusTooManyRequests {
		t.Fatalf("the 11th attempt should be rate limited; got %d %s", last.Status, last.Raw)
	}
	if last.errCode() != "rate_limited" {
		t.Errorf("code = %q, want rate_limited", last.errCode())
	}
	if last.Headers.Get("Retry-After") == "" {
		t.Error("a 429 must carry Retry-After")
	}
}

func TestPasswordRules(t *testing.T) {
	api := newAPI(t)

	short := api.newClient().post("/api/v1/auth/signup", map[string]any{
		"email": "short@example.com", "password": "123456789",
		"first_name": "Ann", "last_name": "Mwangi",
	})
	if short.Status != http.StatusBadRequest {
		t.Fatalf("a 9-character password should be rejected; got %d %s", short.Status, short.Raw)
	}
	if short.errField("password") == "" {
		t.Errorf("the error should point at the password field; got %s", short.Raw)
	}

	long := api.newClient().post("/api/v1/auth/signup", map[string]any{
		"email": "long@example.com", "password": strings.Repeat("a", 73),
		"first_name": "Ann", "last_name": "Mwangi",
	})
	if long.Status != http.StatusBadRequest || long.errCode() != "password_too_long" {
		t.Errorf("a 73-byte password: %d %s, want 400 password_too_long", long.Status, long.Raw)
	}

	if n := api.countUsers(); n != 0 {
		t.Errorf("no user should have been created; got %d", n)
	}
}

func TestSignupValidatesNamesAndEmail(t *testing.T) {
	api := newAPI(t)

	resp := api.newClient().post("/api/v1/auth/signup", map[string]any{
		"email": "not-an-email", "password": "correct horse battery",
		"first_name": "", "last_name": "Mwangi",
	})
	if resp.Status != http.StatusBadRequest || resp.errCode() != "validation_failed" {
		t.Fatalf("got %d %s, want 400 validation_failed", resp.Status, resp.Raw)
	}
	if resp.errField("email") == "" {
		t.Errorf("expected an email field error; got %s", resp.Raw)
	}
	if resp.errField("first_name") == "" {
		t.Errorf("expected a first_name field error; got %s", resp.Raw)
	}
}

func TestSuspendedCannotLogIn(t *testing.T) {
	api := newAPI(t)
	api.signupAndVerify("ann@example.com")
	api.exec(`UPDATE users SET status = 'suspended' WHERE lower(email) = 'ann@example.com'`)

	resp := api.newClient().post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "correct horse battery",
	})
	if resp.Status != http.StatusForbidden || resp.errCode() != "account_suspended" {
		t.Errorf("got %d %s, want 403 account_suspended", resp.Status, resp.Raw)
	}
}

func TestUnverifiedUserCanStillLogIn(t *testing.T) {
	api := newAPI(t)
	api.newClient().post("/api/v1/auth/signup", signupPayload("unverified@example.com"))

	c := api.newClient()
	resp := c.post("/api/v1/auth/login", map[string]any{
		"email": "unverified@example.com", "password": "correct horse battery",
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("an unverified user should still be able to log in; got %d %s", resp.Status, resp.Raw)
	}
	if resp.Body["email_verified"] != false {
		t.Errorf("email_verified = %v, want false", resp.Body["email_verified"])
	}
}

func TestLogoutEndsTheSession(t *testing.T) {
	api := newAPI(t)
	c := api.signupAndVerify("ann@example.com")

	resp := c.post("/api/v1/auth/logout", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("logout status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if me := c.get("/api/v1/me"); me.Status != http.StatusUnauthorized {
		t.Errorf("GET /me after logout = %d, want 401", me.Status)
	}
}

func TestResendVerification(t *testing.T) {
	api := newAPI(t)
	c := api.newClient()
	c.post("/api/v1/auth/signup", signupPayload("resend@example.com"))
	c.post("/api/v1/auth/login", map[string]any{
		"email": "resend@example.com", "password": "correct horse battery",
	})

	firstToken := api.tokenFromMail("resend@example.com")

	resp := c.post("/api/v1/auth/resend-verification", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("resend status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	secondToken := api.tokenFromMail("resend@example.com")
	if secondToken == firstToken {
		t.Error("resending should issue a fresh token")
	}

	// Issuing a new token invalidates the old one, so an old link in an
	// inbox cannot be used later.
	if old := c.post("/api/v1/auth/verify-email", map[string]any{"token": firstToken}); old.Status != http.StatusBadRequest {
		t.Errorf("the superseded token should be rejected; got %d %s", old.Status, old.Raw)
	}
	if fresh := c.post("/api/v1/auth/verify-email", map[string]any{"token": secondToken}); fresh.Status != http.StatusOK {
		t.Errorf("the fresh token should work; got %d %s", fresh.Status, fresh.Raw)
	}
}

func TestResendVerificationOnVerifiedAccountIsANoOp(t *testing.T) {
	api := newAPI(t)
	c := api.signupAndVerify("ann@example.com")

	before := len(api.mailer.Sent())
	resp := c.post("/api/v1/auth/resend-verification", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	if after := len(api.mailer.Sent()); after != before {
		t.Errorf("no mail should be sent to an already-verified user; sent %d more", after-before)
	}
}

func TestResendVerificationRequiresLogin(t *testing.T) {
	api := newAPI(t)
	resp := api.newClient().post("/api/v1/auth/resend-verification", nil)
	if resp.Status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.Status)
	}
}

// Review Focus 5: a cross-site POST is refused before it reaches a handler.
func TestCrossSitePostIsRejected(t *testing.T) {
	api := newAPI(t)
	c := api.newClient()

	req := c.api.server.URL + "/api/v1/auth/signup"
	for _, origin := range []string{"https://evil.example", ""} {
		resp := c.postWithOrigin(req, signupPayload("evil@example.com"), origin)
		if resp.Status != http.StatusForbidden || resp.errCode() != "bad_origin" {
			t.Errorf("origin %q: got %d %s, want 403 bad_origin", origin, resp.Status, resp.Raw)
		}
	}
	if n := api.countUsers(); n != 0 {
		t.Errorf("a cross-site signup must not create a user; got %d", n)
	}
}

func TestProvidersReportsGoogleOff(t *testing.T) {
	api := newAPI(t)
	resp := api.newClient().get("/api/v1/auth/providers")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	if resp.Body["google"] != false {
		t.Errorf("google = %v, want false when no client id is configured", resp.Body["google"])
	}
}
