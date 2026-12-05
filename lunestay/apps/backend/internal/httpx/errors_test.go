package httpx_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

func TestWriteErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", nil)

	err := &httpx.Error{
		Status:  http.StatusBadRequest,
		Code:    "validation_failed",
		Message: "x",
		Fields:  map[string]string{"email": "required"},
	}
	httpx.WriteError(rec, req, err)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	want := `{"error":{"code":"validation_failed","message":"x","fields":{"email":"required"}}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("body =\n  %s\nwant\n  %s", got, want)
	}
}

func TestWriteErrorOmitsEmptyFields(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)

	httpx.WriteError(rec, req, &httpx.Error{
		Status:  http.StatusUnauthorized,
		Code:    "invalid_credentials",
		Message: "Email or password is incorrect.",
	})

	body := strings.TrimSpace(rec.Body.String())
	if strings.Contains(body, "fields") {
		t.Errorf("body should omit an empty fields object; got %s", body)
	}
}

func TestWriteErrorUnknown(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)

	httpx.WriteError(rec, req, errors.New("pq: password authentication failed for user lunestay"))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "internal_error") {
		t.Errorf("body should carry code internal_error; got %s", body)
	}
	if strings.Contains(body, "password authentication failed") {
		t.Errorf("body must not leak the underlying error; got %s", body)
	}
}

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me",
		strings.NewReader(`{"first_name":"Ann","is_admin":true}`))

	var dst struct {
		FirstName string `json:"first_name"`
	}
	err := httpx.DecodeJSON(req, &dst)
	if err == nil {
		t.Fatal("expected an error for an unknown field")
	}
	var apiErr *httpx.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *httpx.Error, got %T: %v", err, err)
	}
	if apiErr.Code != "invalid_json" || apiErr.Status != http.StatusBadRequest {
		t.Errorf("got %d/%s, want 400/invalid_json", apiErr.Status, apiErr.Code)
	}
}

func TestDecodeJSONRejectsHugeBody(t *testing.T) {
	huge := `{"first_name":"` + strings.Repeat("a", 2<<20) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me", strings.NewReader(huge))

	var dst struct {
		FirstName string `json:"first_name"`
	}
	if err := httpx.DecodeJSON(req, &dst); err == nil {
		t.Fatal("expected an error for a body over the 1 MiB limit")
	}
}
