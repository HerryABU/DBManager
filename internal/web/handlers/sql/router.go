// SPDX-License-Identifier: AGPL-3.0-or-later

package sql

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves schema introspection and SQL execution routes.
type Handler struct{ common.Deps }

// Register mounts SQL routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/connections/{id}/schemas", h.schemas)
	mux.HandleFunc("GET /api/connections/{id}/tables", h.tables)
	mux.HandleFunc("GET /api/connections/{id}/schemas/{schema}/tables", h.tables)
	mux.HandleFunc("GET /api/connections/{id}/tables/{table}/columns", h.columns)
	mux.HandleFunc("GET /api/connections/{id}/tables/{table}/rows", h.rows)
	mux.HandleFunc("GET /api/connections/{id}/schemas/{schema}/tables/{table}/columns", h.columns)
	mux.HandleFunc("GET /api/connections/{id}/schemas/{schema}/tables/{table}/rows", h.rows)
	mux.HandleFunc("POST /api/connections/{id}/query", h.query)
}

func (h Handler) open(w http.ResponseWriter, r *http.Request) (*sql.DB, model.Connection, bool) {
	id := r.PathValue("id")
	c, err := h.Mgr.Get(id)
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			common.NotFound(w, err.Error())
		} else {
			common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return nil, c, false
	}
	if c.Type == model.TypeRedis {
		common.WriteError(w, http.StatusBadRequest, "wrong_type", "connection is Redis; use /api/redis endpoints", "")
		return nil, c, false
	}
	db, err := sqlengine.Open(r.Context(), c)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "connection_failed", "cannot open connection", err.Error())
		return nil, c, false
	}
	return db, c, true
}

func normalizeResult(r *model.QueryResult) {
	if r.Columns == nil {
		r.Columns = []string{}
	}
	if r.Rows == nil {
		r.Rows = [][]any{}
	}
}
