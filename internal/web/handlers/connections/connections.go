// SPDX-License-Identifier: AGPL-3.0-or-later

package connections

import (
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves connection CRUD and health checks.
type Handler struct{ common.Deps }

// connectionInput accepts a password on write without ever returning it in responses.
type connectionInput struct {
	model.Connection
	Password string `json:"password,omitempty"`
}

func (in connectionInput) connection() model.Connection {
	c := in.Connection
	c.Password = in.Password
	return c
}

// Register mounts connection routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/connections", h.list)
	mux.HandleFunc("POST /api/connections", h.create)
	mux.HandleFunc("PUT /api/connections/{id}", h.update)
	mux.HandleFunc("DELETE /api/connections/{id}", h.delete)
	mux.HandleFunc("POST /api/connections/{id}/test", h.test)
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	conns, err := h.Mgr.List()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	common.WriteJSON(w, http.StatusOK, conns)
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) {
	var in connectionInput
	if err := common.DecodeJSON(r, &in); err != nil {
		common.BadRequest(w, err)
		return
	}
	created, err := h.Mgr.Add(in.connection())
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	common.WriteJSON(w, http.StatusCreated, created)
}

func (h Handler) update(w http.ResponseWriter, r *http.Request) {
	var in connectionInput
	if err := common.DecodeJSON(r, &in); err != nil {
		common.BadRequest(w, err)
		return
	}
	updated, err := h.Mgr.Update(r.PathValue("id"), in.connection())
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			common.NotFound(w, err.Error())
		} else {
			common.BadRequest(w, err)
		}
		return
	}
	common.WriteJSON(w, http.StatusOK, updated)
}

func (h Handler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.Mgr.Delete(r.PathValue("id")); err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			common.NotFound(w, err.Error())
		} else {
			common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h Handler) test(w http.ResponseWriter, r *http.Request) {
	if err := h.Mgr.Test(r.Context(), r.PathValue("id")); err != nil {
		common.WriteError(w, http.StatusBadGateway, "connection_failed", "connection test failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
