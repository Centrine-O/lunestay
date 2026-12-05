package auth_test

import (
	"context"
	"fmt"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSignupNewThenVerifyLogsIn(t *testing.T) {
	api := apitest.New(t)
	c := api.NewClient()

	resp := c.Post("/api/v1/auth/signup", apitest.SignupPayload("ann@example.com"))
	if resp.Status != http.StatusAccepted {
		t.Fatalf("signup status = %d, want 202; body %s", resp.Status, resp.Raw)
	}
	if got := resp.Body["status"]; got != "check_email" {
		t.Errorf("signup body status = %v, want check_email", got)
	}
	if resp.SessionCookie() != nil {
		t.Error("signup must not log the user in")
	}

	token := api.TokenFromMail("ann@example.com")
	resp = c.Post("/api/v1/auth/verify-email", map[string]any{"token": token})
	if resp.Status != http.StatusOK {
		t.Fatalf("verify status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if resp.SessionCookie() == nil {
		t.Error("verifying the email should log the user in")
	}

	me := c.Get("/api/v1/me")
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
	api := apitest.New(t)

	first := api.NewClient().Post("/api/v1/auth/signup", apitest.SignupPayload("  Ann@Example.COM "))
	if first.Status != http.StatusAccepted {
		t.Fatalf("first signup status = %d; body %s", first.Status, first.Raw)
	}
	if subject := api.LastSubject("ann@example.com"); !strings.Contains(subject, "Verify") {
		t.Errorf("first mail subject = %q, want the verification mail", subject)
	}

	second := api.NewClient().Post("/api/v1/auth/signup", apitest.SignupPayload("ANN@example.com"))
	if second.Status != first.Status || second.Raw != first.Raw {
		t.Errorf("a repeat signup must look identical:\n first  %d %s\n second %d %s",
			first.Status, first.Raw, second.Status, second.Raw)
	}
	if n := api.CountUsers(); n != 1 {
		t.Errorf("users table has %d rows, want 1", n)
	}
	if subject := api.LastSubject("ann@example.com"); !strings.Contains(subject, "tried to sign up") {
		t.Errorf("second mail subject = %q, want the signup-attempt mail", subject)
	}
}

func TestLoginNormalizesEmail(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("  Ann@Example.COM ")

	c := api.NewClient()
	resp := c.Post("/api/v1/auth/login", map[string]any{
		"email":    "ann@example.com",
		"password": "correct horse battery",
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if resp.SessionCookie() == nil {
		t.Error("a successful login must set the session cookie")
	}
	if resp.Body["email"] != "ann@example.com" {
		t.Errorf("stored email = %v, want the trimmed, lowercased form", resp.Body["email"])
	}
}

func TestLoginWrongPasswordAndUnknownEmailAreIndistinguishable(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")

	wrong := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email":    "ann@example.com",
		"password": "not the password",
	})
	unknown := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email":    "nobody@example.com",
		"password": "not the password",
	})

	if wrong.Status != http.StatusUnauthorized || wrong.ErrCode() != "invalid_credentials" {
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
		api := apitest.New(t)
		c := api.NewClient()
		c.Post("/api/v1/auth/signup", apitest.SignupPayload("reuse@example.com"))
		token := api.TokenFromMail("reuse@example.com")

		if resp := c.Post("/api/v1/auth/verify-email", map[string]any{"token": token}); resp.Status != http.StatusOK {
			t.Fatalf("first use: %d %s", resp.Status, resp.Raw)
		}
		resp := api.NewClient().Post("/api/v1/auth/verify-email", map[string]any{"token": token})
		if resp.Status != http.StatusBadRequest || resp.ErrCode() != "invalid_token" {
			t.Errorf("second use: %d %s, want 400 invalid_token", resp.Status, resp.Raw)
		}
	})

	t.Run("expiry", func(t *testing.T) {
		api := apitest.New(t)
		c := api.NewClient()
		c.Post("/api/v1/auth/signup", apitest.SignupPayload("expired@example.com"))
		token := api.TokenFromMail("expired@example.com")

		api.Advance(25 * time.Hour)

		resp := c.Post("/api/v1/auth/verify-email", map[string]any{"token": token})
		if resp.Status != http.StatusBadRequest || resp.ErrCode() != "invalid_token" {
			t.Errorf("expired token: %d %s, want 400 invalid_token", resp.Status, resp.Raw)
		}
	})
}

func TestResetFlowRevokesSessions(t *testing.T) {
	api := apitest.New(t)
	clientA := api.SignupAndVerify("ann@example.com")

	if resp := clientA.Get("/api/v1/me"); resp.Status != http.StatusOK {
		t.Fatalf("client A should start logged in: %d", resp.Status)
	}

	if resp := api.NewClient().Post("/api/v1/auth/forgot-password",
		map[string]any{"email": "ann@example.com"}); resp.Status != http.StatusAccepted {
		t.Fatalf("forgot-password status = %d, want 202", resp.Status)
	}

	token := api.TokenFromMail("ann@example.com")
	clientB := api.NewClient()
	resp := clientB.Post("/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": "a brand new password",
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("reset status = %d, want 200; body %s", resp.Status, resp.Raw)
	}

	if resp := clientA.Get("/api/v1/me"); resp.Status != http.StatusUnauthorized {
		t.Errorf("client A should be logged out after the reset; got %d", resp.Status)
	}

	old := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "correct horse battery",
	})
	if old.Status != http.StatusUnauthorized {
		t.Errorf("the old password should no longer work; got %d", old.Status)
	}

	fresh := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "a brand new password",
	})
	if fresh.Status != http.StatusOK {
		t.Errorf("the new password should work; got %d %s", fresh.Status, fresh.Raw)
	}

	again := api.NewClient().Post("/api/v1/auth/reset-password", map[string]any{
		"token": token, "password": "yet another password",
	})
	if again.Status != http.StatusBadRequest || again.ErrCode() != "invalid_token" {
		t.Errorf("reusing a reset token: %d %s, want 400 invalid_token", again.Status, again.Raw)
	}
}

func TestResetTokenExpiresInAnHour(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")
	api.NewClient().Post("/api/v1/auth/forgot-password", map[string]any{"email": "ann@example.com"})
	token := api.TokenFromMail("ann@example.com")

	api.Advance(61 * time.Minute)

	resp := api.NewClient().Post("/api/v1/auth/reset-password", map[string]any{
		"token": token, "password": "a brand new password",
	})
	if resp.Status != http.StatusBadRequest || resp.ErrCode() != "invalid_token" {
		t.Errorf("expired reset token: %d %s, want 400 invalid_token", resp.Status, resp.Raw)
	}
}

func TestForgotPasswordDoesNotRevealAccounts(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")

	known := api.NewClient().Post("/api/v1/auth/forgot-password", map[string]any{"email": "ann@example.com"})
	unknown := api.NewClient().Post("/api/v1/auth/forgot-password", map[string]any{"email": "nobody@example.com"})

	if known.Status != http.StatusAccepted {
		t.Fatalf("known email: %d %s", known.Status, known.Raw)
	}
	if unknown.Status != known.Status || unknown.Raw != known.Raw {
		t.Errorf("an unknown email must answer identically:\n known   %d %s\n unknown %d %s",
			known.Status, known.Raw, unknown.Status, unknown.Raw)
	}
	if _, sent := api.Mailer.Last("nobody@example.com"); sent {
		t.Error("no mail should go to an address with no account")
	}
}

func TestRateLimitLogin(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")

	var last apitest.Response
	for i := 0; i < 11; i++ {
		last = api.NewClient().Post("/api/v1/auth/login", map[string]any{
			"email": "ann@example.com", "password": "wrong password",
		})
	}

	if last.Status != http.StatusTooManyRequests {
		t.Fatalf("the 11th attempt should be rate limited; got %d %s", last.Status, last.Raw)
	}
	if last.ErrCode() != "rate_limited" {
		t.Errorf("code = %q, want rate_limited", last.ErrCode())
	}
	if last.Headers.Get("Retry-After") == "" {
		t.Error("a 429 must carry Retry-After")
	}
}

func TestPasswordRules(t *testing.T) {
	api := apitest.New(t)

	short := api.NewClient().Post("/api/v1/auth/signup", map[string]any{
		"email": "short@example.com", "password": "123456789",
		"first_name": "Ann", "last_name": "Mwangi",
	})
	if short.Status != http.StatusBadRequest {
		t.Fatalf("a 9-character password should be rejected; got %d %s", short.Status, short.Raw)
	}
	if short.ErrField("password") == "" {
		t.Errorf("the error should point at the password field; got %s", short.Raw)
	}

	long := api.NewClient().Post("/api/v1/auth/signup", map[string]any{
		"email": "long@example.com", "password": strings.Repeat("a", 73),
		"first_name": "Ann", "last_name": "Mwangi",
	})
	if long.Status != http.StatusBadRequest || long.ErrCode() != "password_too_long" {
		t.Errorf("a 73-byte password: %d %s, want 400 password_too_long", long.Status, long.Raw)
	}

	if n := api.CountUsers(); n != 0 {
		t.Errorf("no user should have been created; got %d", n)
	}
}

func TestSignupValidatesNamesAndEmail(t *testing.T) {
	api := apitest.New(t)

	resp := api.NewClient().Post("/api/v1/auth/signup", map[string]any{
		"email": "not-an-email", "password": "correct horse battery",
		"first_name": "", "last_name": "Mwangi",
	})
	if resp.Status != http.StatusBadRequest || resp.ErrCode() != "validation_failed" {
		t.Fatalf("got %d %s, want 400 validation_failed", resp.Status, resp.Raw)
	}
	if resp.ErrField("email") == "" {
		t.Errorf("expected an email field error; got %s", resp.Raw)
	}
	if resp.ErrField("first_name") == "" {
		t.Errorf("expected a first_name field error; got %s", resp.Raw)
	}
}

func TestSuspendedCannotLogIn(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")
	api.Exec(`UPDATE users SET status = 'suspended' WHERE lower(email) = 'ann@example.com'`)

	resp := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "correct horse battery",
	})
	if resp.Status != http.StatusForbidden || resp.ErrCode() != "account_suspended" {
		t.Errorf("got %d %s, want 403 account_suspended", resp.Status, resp.Raw)
	}
}

func TestUnverifiedUserCanStillLogIn(t *testing.T) {
	api := apitest.New(t)
	api.NewClient().Post("/api/v1/auth/signup", apitest.SignupPayload("unverified@example.com"))

	c := api.NewClient()
	resp := c.Post("/api/v1/auth/login", map[string]any{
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
	api := apitest.New(t)
	c := api.SignupAndVerify("ann@example.com")

	resp := c.Post("/api/v1/auth/logout", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("logout status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if me := c.Get("/api/v1/me"); me.Status != http.StatusUnauthorized {
		t.Errorf("GET /me after logout = %d, want 401", me.Status)
	}
}

func TestResendVerification(t *testing.T) {
	api := apitest.New(t)
	c := api.NewClient()
	c.Post("/api/v1/auth/signup", apitest.SignupPayload("resend@example.com"))
	c.Post("/api/v1/auth/login", map[string]any{
		"email": "resend@example.com", "password": "correct horse battery",
	})

	firstToken := api.TokenFromMail("resend@example.com")

	resp := c.Post("/api/v1/auth/resend-verification", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("resend status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	secondToken := api.TokenFromMail("resend@example.com")
	if secondToken == firstToken {
		t.Error("resending should issue a fresh token")
	}

	// Issuing a new token invalidates the old one, so an old link in an
	// inbox cannot be used later.
	if old := c.Post("/api/v1/auth/verify-email", map[string]any{"token": firstToken}); old.Status != http.StatusBadRequest {
		t.Errorf("the superseded token should be rejected; got %d %s", old.Status, old.Raw)
	}
	if fresh := c.Post("/api/v1/auth/verify-email", map[string]any{"token": secondToken}); fresh.Status != http.StatusOK {
		t.Errorf("the fresh token should work; got %d %s", fresh.Status, fresh.Raw)
	}
}

func TestResendVerificationOnVerifiedAccountIsANoOp(t *testing.T) {
	api := apitest.New(t)
	c := api.SignupAndVerify("ann@example.com")

	before := len(api.Mailer.Sent())
	resp := c.Post("/api/v1/auth/resend-verification", nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	if after := len(api.Mailer.Sent()); after != before {
		t.Errorf("no mail should be sent to an already-verified user; sent %d more", after-before)
	}
}

func TestResendVerificationRequiresLogin(t *testing.T) {
	api := apitest.New(t)
	resp := api.NewClient().Post("/api/v1/auth/resend-verification", nil)
	if resp.Status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.Status)
	}
}

// Review Focus 5: a cross-site POST is refused before it reaches a handler.
func TestCrossSitePostIsRejected(t *testing.T) {
	api := apitest.New(t)
	c := api.NewClient()

	req := api.URL() + "/api/v1/auth/signup"
	for _, origin := range []string{"https://evil.example", ""} {
		resp := c.PostWithOrigin(req, apitest.SignupPayload("evil@example.com"), origin)
		if resp.Status != http.StatusForbidden || resp.ErrCode() != "bad_origin" {
			t.Errorf("origin %q: got %d %s, want 403 bad_origin", origin, resp.Status, resp.Raw)
		}
	}
	if n := api.CountUsers(); n != 0 {
		t.Errorf("a cross-site signup must not create a user; got %d", n)
	}
}

func TestProvidersReportsGoogleOff(t *testing.T) {
	api := apitest.New(t)
	resp := api.NewClient().Get("/api/v1/auth/providers")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	if resp.Body["google"] != false {
		t.Errorf("google = %v, want false when no client id is configured", resp.Body["google"])
	}
}

// Each address gets three reset mails an hour, but nothing stopped one
// machine from walking a list of addresses and sending three to every one of
// them. That is a mail bomb aimed at real users and at our sending
// reputation, so the sender is limited too.
func TestForgotPasswordIsLimitedPerSender(t *testing.T) {
	api := apitest.New(t)

	var last apitest.Response
	for i := 0; i < 11; i++ {
		last = api.NewClient().Post("/api/v1/auth/forgot-password",
			map[string]any{"email": fmt.Sprintf("victim%d@example.com", i)})
	}

	if last.Status != http.StatusTooManyRequests {
		t.Errorf("the 11th address from one sender: status = %d, want 429; body %s",
			last.Status, last.Raw)
	}
	if code := last.ErrCode(); last.Status == http.StatusTooManyRequests && code != "rate_limited" {
		t.Errorf("error code = %q, want rate_limited", code)
	}
}

// Login and signup equalise their timing by hashing a dummy password when
// the address is unknown. Signup had the same leak in reverse: it only ran
// bcrypt when it was about to create a row, so a registered address answered
// a quarter of a second sooner than a fresh one and the identical 202 gave
// the game away.
func TestSignupDoesNotLeakRegistrationByTiming(t *testing.T) {
	api := apitest.New(t)
	api.NewClient().Post("/api/v1/auth/signup", apitest.SignupPayload("ann@example.com"))

	start := time.Now()
	api.NewClient().Post("/api/v1/auth/signup", apitest.SignupPayload("ann@example.com"))
	existing := time.Since(start)

	start = time.Now()
	api.NewClient().Post("/api/v1/auth/signup", apitest.SignupPayload("ben@example.com"))
	fresh := time.Since(start)

	// bcrypt at cost 12 is a few hundred milliseconds, so a path that skips
	// it is unmistakable. Only the lower bound is asserted; wall-clock upper
	// bounds would be flaky under load.
	if existing < fresh/2 {
		t.Errorf("a registered address answered in %v against %v for a fresh one: "+
			"the difference is a bcrypt, and it says the address is taken", existing, fresh)
	}
}

// A reset must not half-happen. The password was written first and the
// sessions revoked after, so a session store that was briefly unreachable
// left the user with a changed password, a 500 telling them it had failed,
// and the attacker's sessions still live - the one outcome a reset exists to
// prevent. Whatever fails, the stored password must be the old one or the
// new one, never the new one with the revocation skipped.
func TestResetPasswordDoesNotChangeThePasswordWhenRevocationFails(t *testing.T) {
	api := apitest.New(t)
	api.SignupAndVerify("ann@example.com")

	api.NewClient().Post("/api/v1/auth/forgot-password", map[string]any{"email": "ann@example.com"})
	token := api.TokenFromMail("ann@example.com")

	before, err := api.Queries().GetUserByEmail(context.Background(), "ann@example.com")
	if err != nil {
		t.Fatalf("read user: %v", err)
	}

	// Take the session store away: every revocation will now fail.
	if err := api.Redis.Close(); err != nil {
		t.Fatalf("close redis: %v", err)
	}

	res := api.NewClient().Post("/api/v1/auth/reset-password",
		map[string]any{"token": token, "password": "an entirely new password"})
	if res.Status < 500 {
		t.Fatalf("status = %d, want a server error when sessions cannot be revoked; body %s",
			res.Status, res.Raw)
	}

	after, err := api.Queries().GetUserByEmail(context.Background(), "ann@example.com")
	if err != nil {
		t.Fatalf("re-read user: %v", err)
	}
	if before.PasswordHash == nil || after.PasswordHash == nil {
		t.Fatal("the account should still have a password")
	}
	if *after.PasswordHash != *before.PasswordHash {
		t.Error("the password changed even though the reset reported failure, " +
			"so the old sessions survived a reset the user believes did not happen")
	}
}
