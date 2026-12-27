// SPDX-License-Identifier: AGPL-3.0-or-later

package common

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
)

// Deps carries shared dependencies for feature handlers.
type Deps struct {
	Cfg *config.Config
	Mgr *connmgr.Manager
}

// WriteJSON encodes v with the given HTTP status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes the unified JSON error envelope.
func WriteError(w http.ResponseWriter, status int, code, message, detail string) {
	WriteJSON(w, status, model.APIError{Code: code, Message: message, Detail: detail})
}

// BadRequest writes a 400 error.
func BadRequest(w http.ResponseWriter, err error) {
	WriteError(w, http.StatusBadRequest, "bad_request", err.Error(), "")
}

// NotFound writes a 404 error.
func NotFound(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusNotFound, "not_found", msg, "")
}

// DecodeJSON parses a JSON request body into dst.
func DecodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

// IsConfirmationRequired reports whether an API error asks for user confirmation.
func IsConfirmationRequired(code string) bool {
	return strings.EqualFold(code, "confirmation_required")
}
