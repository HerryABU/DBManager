// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/dbmanage"
	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves the wizard catalog, database creation and open-database endpoints.
type Handler struct{ common.Deps }

// Register mounts database management wizard routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/dbmanage/catalog", h.catalog)
	mux.HandleFunc("POST /api/dbmanage/create", h.create)
	mux.HandleFunc("POST /api/dbmanage/open", h.open)
}

func (h Handler) catalog(w http.ResponseWriter, r *http.Request) {
	conns, err := h.Mgr.Credentials()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	res, err := discover.Discover(r.Context(), false, conns)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "discover_failed", "automatic discovery failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, dbmanage.BuildCatalog(conns, res.Databases))
}

func (h Handler) maskedByID(id string) (model.Connection, bool, error) {
	list, err := h.Mgr.List()
	if err != nil {
		return model.Connection{}, false, err
	}
	for _, c := range list {
		if c.ID == id {
			return c, true, nil
		}
	}
	return model.Connection{}, false, nil
}
