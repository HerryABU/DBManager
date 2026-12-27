// SPDX-License-Identifier: AGPL-3.0-or-later

package common

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// OpenSQL resolves a non-Redis connection and opens a verified SQL handle.
func OpenSQL(w http.ResponseWriter, r *http.Request, mgr *connmgr.Manager, id string) (*sql.DB, model.Connection, bool) {
	c, err := mgr.Get(id)
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			NotFound(w, err.Error())
		} else {
			WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return nil, c, false
	}
	if c.Type == model.TypeRedis {
		WriteError(w, http.StatusBadRequest, "wrong_type", "connection is Redis; use /api/redis endpoints", "")
		return nil, c, false
	}
	db, err := sqlengine.Open(r.Context(), c)
	if err != nil {
		WriteError(w, http.StatusBadGateway, "connection_failed", "cannot open connection", err.Error())
		return nil, c, false
	}
	return db, c, true
}

// SchemaFrom returns the schema from path/query/body in that priority order.
func SchemaFrom(r *http.Request, bodySchema string) string {
	if s := r.PathValue("schema"); s != "" {
		return s
	}
	if s := r.URL.Query().Get("schema"); s != "" {
		return s
	}
	return bodySchema
}
