// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves local automatic database discovery and content lookup.
type Handler struct{ common.Deps }

// Register mounts discovery routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/discover", h.discover)
	mux.HandleFunc("GET /api/discover/inspect", h.inspectOne)
}

func (h Handler) discover(w http.ResponseWriter, r *http.Request) {
	inspect := r.URL.Query().Get("inspect") != "false"
	conns, err := h.Mgr.Credentials()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	res, err := discover.Discover(r.Context(), inspect, conns)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "discover_failed", "automatic discovery failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, res)
}

func (h Handler) inspectOne(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	db := discover.Database{
		Name: q.Get("name"), Type: q.Get("type"),
		Path: q.Get("path"), Host: q.Get("host"),
	}
	port, _ := strconv.Atoi(q.Get("port"))
	db.Port = port
	if db.Type == "" || (db.Path == "" && db.Name == "") {
		common.BadRequest(w, fmt.Errorf("type and (name or path) are required"))
		return
	}
	conns, err := h.Mgr.Credentials()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	contents := discover.Inspect(r.Context(), []discover.Database{db}, discover.InspectOptions{Connections: conns})
	common.WriteJSON(w, http.StatusOK, contents)
}
