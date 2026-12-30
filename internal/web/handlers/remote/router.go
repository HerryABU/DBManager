// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves remote SSH discovery, tunnels and file fetch routes.
type Handler struct{ common.Deps }

// Register mounts remote routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/remote/{id}/scan", h.scan)
	mux.HandleFunc("GET /api/remote/{id}/tunnels", h.tunnels)
	mux.HandleFunc("POST /api/remote/{id}/tunnel", h.startTunnel)
	mux.HandleFunc("DELETE /api/remote/{id}/tunnels/{port}", h.stopTunnel)
	mux.HandleFunc("POST /api/remote/{id}/fetch", h.fetch)
}

func (h Handler) conn(w http.ResponseWriter, r *http.Request) (model.Connection, bool) {
	c, err := h.Mgr.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			common.NotFound(w, err.Error())
		} else {
			common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return c, false
	}
	if c.Type != model.TypeSSH {
		common.WriteError(w, http.StatusBadRequest, "wrong_type", "connection is not an SSH host", "")
		return c, false
	}
	return c, true
}
