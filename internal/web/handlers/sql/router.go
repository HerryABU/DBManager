// SPDX-License-Identifier: AGPL-3.0-or-later

package sql

import (
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/model"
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

func normalizeResult(r *model.QueryResult) {
	if r.Columns == nil {
		r.Columns = []string{}
	}
	if r.Rows == nil {
		r.Rows = [][]any{}
	}
}
