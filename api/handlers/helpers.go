// Package handlers holds the HTTP layer: one file per resource, each translating
// requests into repository calls and repository errors into status codes. The
// wire contract (JSON shapes) lives in models; SQL lives in repository.
package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// ErrorResponse is the body of every error. Error is the status's text, and
// Message says what went wrong. Code is set where a client may branch on why:
// unknown_field on the 422 for a body field this API does not know, which Field
// names, or the reason the auth middleware refused the request.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
	Code    string `json:"code,omitempty"`
	Field   string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}

func writeNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: http.StatusText(status), Message: msg})
}

func writeBadRequest(w http.ResponseWriter, msg string) { writeError(w, http.StatusBadRequest, msg) }
func writeNotFound(w http.ResponseWriter, msg string)   { writeError(w, http.StatusNotFound, msg) }
func writeConflict(w http.ResponseWriter, msg string)   { writeError(w, http.StatusConflict, msg) }
func writeInternalError(w http.ResponseWriter, err error) {
	writeError(w, http.StatusInternalServerError, err.Error())
}

// unknownFieldError is a body field the request's type does not declare.
type unknownFieldError struct{ field string }

func (e *unknownFieldError) Error() string {
	return fmt.Sprintf("this API does not know the field %q; it may be older than the client that sent it", e.field)
}

// decodeJSON reads the body into v and refuses a field v does not declare. The
// CLI is released apart from the API, so a CLI newer than the server can send a
// field the server would otherwise drop behind a success status. A caller
// answers its error with writeDecodeError.
func decodeJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return fmt.Errorf("request body is empty")
	}
	defer func() { _ = r.Body.Close() }()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		if field, ok := unknownField(err); ok {
			return &unknownFieldError{field: field}
		}
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

// unknownField reads the field's name out of the decoder's error text, because
// encoding/json returns no typed error for an unknown field.
func unknownField(err error) (string, bool) {
	quoted, ok := strings.CutPrefix(err.Error(), "json: unknown field ")
	if !ok {
		return "", false
	}
	field, err := strconv.Unquote(quoted)
	return field, err == nil
}

// writeDecodeError answers a decodeJSON error: a 422 naming the field for one
// the API does not know, and a 400 for a body it cannot read.
func writeDecodeError(w http.ResponseWriter, err error) {
	if unknown, ok := errors.AsType[*unknownFieldError](err); ok {
		writeJSON(w, http.StatusUnprocessableEntity, ErrorResponse{
			Error:   http.StatusText(http.StatusUnprocessableEntity),
			Message: unknown.Error(),
			Code:    "unknown_field",
			Field:   unknown.field,
		})
		return
	}
	writeBadRequest(w, err.Error())
}

// parseID reads a numeric path value (movements use a Postgres identity PK, so
// their ids are integers). A non-numeric id is a client error, not a 404.
func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid id %q", raw)
	}
	return id, nil
}
