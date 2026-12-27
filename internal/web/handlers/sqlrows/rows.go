// SPDX-License-Identifier: AGPL-3.0-or-later

package sqlrows

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/sqlengine/edit"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves row-level insert/update/delete operations.
type Handler struct{ common.Deps }

// Register mounts row editing routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/connections/{id}/tables/{table}/rows", h.insert)
	mux.HandleFunc("POST /api/connections/{id}/schemas/{schema}/tables/{table}/rows", h.insert)
	mux.HandleFunc("PUT /api/connections/{id}/tables/{table}/rows", h.update)
	mux.HandleFunc("PUT /api/connections/{id}/schemas/{schema}/tables/{table}/rows", h.update)
	mux.HandleFunc("DELETE /api/connections/{id}/tables/{table}/rows", h.remove)
	mux.HandleFunc("DELETE /api/connections/{id}/schemas/{schema}/tables/{table}/rows", h.remove)
}

type rowRequest struct {
	Schema string         `json:"schema"`
	PK     map[string]any `json:"pk"`
	Values map[string]any `json:"values"`
}

func (h Handler) insert(w http.ResponseWriter, r *http.Request) {
	var req rowRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	n, err := (edit.RowEditor{}).Insert(r.Context(), db, c,
		common.SchemaFrom(r, req.Schema), r.PathValue("table"), edit.ColumnValues(req.Values))
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "edit_failed", "insert failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]int64{"affected": n})
}

func (h Handler) update(w http.ResponseWriter, r *http.Request) {
	var req rowRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	n, err := (edit.RowEditor{}).Update(r.Context(), db, c,
		common.SchemaFrom(r, req.Schema), r.PathValue("table"),
		edit.ColumnValues(req.PK), edit.ColumnValues(req.Values))
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "edit_failed", "update failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]int64{"affected": n})
}

func (h Handler) remove(w http.ResponseWriter, r *http.Request) {
	pkRaw := r.URL.Query().Get("pk")
	if pkRaw == "" {
		common.BadRequest(w, errors.New("pk query parameter is required"))
		return
	}
	var pk map[string]any
	if err := json.Unmarshal([]byte(pkRaw), &pk); err != nil {
		common.BadRequest(w, errors.New("pk must be a JSON object"))
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	n, err := (edit.RowEditor{}).Delete(r.Context(), db, c,
		common.SchemaFrom(r, ""), r.PathValue("table"), edit.ColumnValues(pk))
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "edit_failed", "delete failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]int64{"affected": n})
}
