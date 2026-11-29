package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/internal/proxies"
)

// ErrorCode is a stable, machine-readable error identifier returned by the API.
type ErrorCode string

const (
	// Generic codes.
	CodeInvalidParameters ErrorCode = "INVALID_PARAMETERS"
	CodeUnauthorized      ErrorCode = "UNAUTHORIZED"
	CodeNotFound          ErrorCode = "NOT_FOUND"
	CodeConflict          ErrorCode = "CONFLICT"
	CodeUnexpected        ErrorCode = "UNEXPECTED_ERROR"

	// Specific codes.
	CodeMissingAPIKey      ErrorCode = "MISSING_API_KEY"
	CodeInvalidAPIKey      ErrorCode = "INVALID_API_KEY" //nolint:gosec // error code constant, not a credential
	CodeServiceNotFound    ErrorCode = "SERVICE_NOT_FOUND"
	CodeSourcePortInUse    ErrorCode = "SOURCE_PORT_IN_USE"
	CodeNameInUse          ErrorCode = "NAME_IN_USE"
	CodeReconcileFailed    ErrorCode = "RECONCILE_FAILED"
	CodeServiceUnavailable ErrorCode = "SERVICE_UNAVAILABLE"
	CodeRateLimited        ErrorCode = "RATE_LIMITED"
)

type ErrorEnvelope struct {
	Message   string `json:"message"`
	ErrorCode string `json:"error_code"`
	Extra     any    `json:"extra,omitempty"`
}

type apiError ErrorEnvelope

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, status int, code ErrorCode, msg string) {
	WriteJSON(w, status, apiError{Message: msg, ErrorCode: string(code)})
}

func WriteErrorExtra(w http.ResponseWriter, status int, code ErrorCode, msg string, extra any) {
	WriteJSON(w, status, apiError{Message: msg, ErrorCode: string(code), Extra: extra})
}

// writeValidationErrors serializes a proxies.ValidationErrors as 422
// INVALID_PARAMETERS with per-field details in the extra payload.
func writeValidationErrors(w http.ResponseWriter, err error) {
	var verrs proxies.ValidationErrors
	if errors.As(err, &verrs) {
		WriteErrorExtra(w, http.StatusUnprocessableEntity, CodeInvalidParameters, "invalid parameters", map[string]any{
			"validation_errors": verrs,
		})
		return
	}
	WriteError(w, http.StatusUnprocessableEntity, CodeInvalidParameters, "invalid parameters")
}

// bufferedResponseWriter captures a handler response so it can be replaced
// when a post-write step (listener reconcile) fails.
type bufferedResponseWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newBufferedResponseWriter() *bufferedResponseWriter {
	return &bufferedResponseWriter{header: make(http.Header)}
}

func (b *bufferedResponseWriter) Header() http.Header { return b.header }

func (b *bufferedResponseWriter) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponseWriter) Write(p []byte) (int, error) {
	return b.body.Write(p)
}

func (b *bufferedResponseWriter) success() bool {
	return b.status >= 200 && b.status < 300
}

func (b *bufferedResponseWriter) commit(w http.ResponseWriter) {
	for k, vs := range b.header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	if b.status != 0 {
		w.WriteHeader(b.status)
	}
	_, _ = w.Write(b.body.Bytes())
}
