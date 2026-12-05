package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// maxBodyBytes caps request bodies at 1 MiB. Phase 1 takes nothing larger.
const maxBodyBytes = 1 << 20

// WriteJSON serialises v and writes it with the given status. The body is
// built before the header is written, so an encoding failure still produces
// a valid response.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"internal_error","message":"Something went wrong on our side."}}` + "\n"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// DecodeJSON reads a single JSON object into dst. Unknown fields, trailing
// data and oversized bodies are all rejected as invalid_json, so a typo in a
// client payload fails loudly instead of being silently dropped.
func DecodeJSON(r *http.Request, dst any) error {
	body := http.MaxBytesReader(nil, r.Body, maxBodyBytes)

	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return &Error{
				Status:  http.StatusRequestEntityTooLarge,
				Code:    "body_too_large",
				Message: "The request body is too large.",
			}
		}
		return invalidJSON()
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return invalidJSON()
	}
	return nil
}

func invalidJSON() *Error {
	return &Error{
		Status:  http.StatusBadRequest,
		Code:    "invalid_json",
		Message: "The request body is not valid JSON for this endpoint.",
	}
}
