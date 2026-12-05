package httpx

import (
	"errors"
	"log/slog"
	"net/http"
)

// Error is an API failure the client is allowed to see. Anything else that
// reaches WriteError becomes a bare 500, so internal detail cannot leak.
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf builds an *Error.
func Errorf(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// ValidationError builds the 400 used for per-field form problems.
func ValidationError(fields map[string]string) *Error {
	return &Error{
		Status:  http.StatusBadRequest,
		Code:    "validation_failed",
		Message: "Some fields need attention.",
		Fields:  fields,
	}
}

// envelope is the wire shape of every error response.
type envelope struct {
	Error envelopeBody `json:"error"`
}

type envelopeBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// WriteError writes err as the standard envelope. Unknown errors are logged
// with the request's ID and reported as a generic internal error.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		LoggerFrom(r.Context()).Error("unhandled error",
			slog.String("error", err.Error()),
			slog.String("path", r.URL.Path),
			slog.String("request_id", RequestIDFrom(r.Context())),
		)
		apiErr = &Error{
			Status:  http.StatusInternalServerError,
			Code:    "internal_error",
			Message: "Something went wrong on our side.",
		}
	}

	status := apiErr.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}

	WriteJSON(w, status, envelope{Error: envelopeBody{
		Code:    apiErr.Code,
		Message: apiErr.Message,
		Fields:  apiErr.Fields,
	}})
}
