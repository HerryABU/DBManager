// SPDX-License-Identifier: AGPL-3.0-or-later

package sql

import (
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/sqlengine"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

type queryRequest struct {
	SQL   string `json:"sql"`
	Multi bool   `json:"multi"`
	Force bool   `json:"force"`
}

func (h Handler) query(w http.ResponseWriter, r *http.Request) {
	var req queryRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	stmts := sqlengine.SplitStatements(req.SQL)
	if len(stmts) == 0 {
		common.BadRequest(w, errors.New("empty SQL"))
		return
	}
	for _, stmt := range stmts {
		if sqlengine.IsDangerous(stmt) && !req.Force {
			common.WriteError(w, http.StatusConflict, "confirmation_required",
				"this SQL contains a destructive statement; confirm to proceed", "")
			return
		}
	}
	db, _, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	results, err := h.Mgr.Engine().Query(r.Context(), db, req.SQL, req.Multi)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "query_failed", "SQL execution failed", err.Error())
		return
	}
	for i := range results {
		normalizeResult(&results[i])
	}
	common.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}
