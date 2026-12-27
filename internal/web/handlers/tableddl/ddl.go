// SPDX-License-Identifier: AGPL-3.0-or-later

package tableddl

import (
	"net/http"
	"strconv"

	"github.com/HerryABU/DBManager/internal/core/sqlengine/edit"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves online table schema editing routes.
type Handler struct{ common.Deps }

// Register mounts DDL routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/connections/{id}/schemas/{schema}/tables", h.createTable)
	mux.HandleFunc("DELETE /api/connections/{id}/schemas/{schema}/tables/{table}", h.dropTable)
	mux.HandleFunc("POST /api/connections/{id}/schemas/{schema}/tables/{table}/columns", h.addColumn)
	mux.HandleFunc("DELETE /api/connections/{id}/schemas/{schema}/tables/{table}/columns/{column}", h.dropColumn)
	mux.HandleFunc("POST /api/connections/{id}/schemas/{schema}/tables/{table}/indexes", h.createIndex)
	mux.HandleFunc("DELETE /api/connections/{id}/schemas/{schema}/tables/{table}/indexes/{index}", h.dropIndex)
}

type createTableRequest struct {
	Name    string           `json:"name"`
	Columns []edit.ColumnDef `json:"columns"`
}

func (h Handler) createTable(w http.ResponseWriter, r *http.Request) {
	var req createTableRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	if err := (edit.DDLEditor{}).CreateTable(r.Context(), db, c, r.PathValue("schema"), req.Name, req.Columns); err != nil {
		common.WriteError(w, http.StatusBadGateway, "ddl_failed", "create table failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"created": true})
}

func requireConfirm(w http.ResponseWriter, r *http.Request) bool {
	force, _ := strconv.ParseBool(r.URL.Query().Get("force"))
	if !force {
		common.WriteError(w, http.StatusConflict, "confirmation_required", "destructive DDL requires explicit confirmation", "")
		return false
	}
	return true
}

func (h Handler) dropTable(w http.ResponseWriter, r *http.Request) {
	if !requireConfirm(w, r) {
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	if err := (edit.DDLEditor{}).DropTable(r.Context(), db, c, r.PathValue("schema"), r.PathValue("table")); err != nil {
		common.WriteError(w, http.StatusBadGateway, "ddl_failed", "drop table failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"dropped": true})
}

func (h Handler) addColumn(w http.ResponseWriter, r *http.Request) {
	var col edit.ColumnDef
	if err := common.DecodeJSON(r, &col); err != nil {
		common.BadRequest(w, err)
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	if err := (edit.DDLEditor{}).AddColumn(r.Context(), db, c, r.PathValue("schema"), r.PathValue("table"), col); err != nil {
		common.WriteError(w, http.StatusBadGateway, "ddl_failed", "add column failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"created": true})
}

func (h Handler) dropColumn(w http.ResponseWriter, r *http.Request) {
	if !requireConfirm(w, r) {
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	if err := (edit.DDLEditor{}).DropColumn(r.Context(), db, c, r.PathValue("schema"), r.PathValue("table"), r.PathValue("column")); err != nil {
		common.WriteError(w, http.StatusBadGateway, "ddl_failed", "drop column failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"dropped": true})
}

func (h Handler) createIndex(w http.ResponseWriter, r *http.Request) {
	var idx edit.IndexDef
	if err := common.DecodeJSON(r, &idx); err != nil {
		common.BadRequest(w, err)
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	if err := (edit.DDLEditor{}).CreateIndex(r.Context(), db, c, r.PathValue("schema"), r.PathValue("table"), idx); err != nil {
		common.WriteError(w, http.StatusBadGateway, "ddl_failed", "create index failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"created": true})
}

func (h Handler) dropIndex(w http.ResponseWriter, r *http.Request) {
	if !requireConfirm(w, r) {
		return
	}
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	if err := (edit.DDLEditor{}).DropIndex(r.Context(), db, c, r.PathValue("schema"), r.PathValue("table"), r.PathValue("index")); err != nil {
		common.WriteError(w, http.StatusBadGateway, "ddl_failed", "drop index failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"dropped": true})
}
