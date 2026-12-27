// SPDX-License-Identifier: AGPL-3.0-or-later

package sql

import (
	"net/http"
	"strconv"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

func (h Handler) schemas(w http.ResponseWriter, r *http.Request) {
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	list, err := sqlengine.Schemas(r.Context(), db, c)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "query_failed", "cannot list schemas", err.Error())
		return
	}
	if list == nil {
		list = []model.SchemaInfo{}
	}
	common.WriteJSON(w, http.StatusOK, list)
}

func (h Handler) tables(w http.ResponseWriter, r *http.Request) {
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	schema := r.PathValue("schema")
	if schema == "" {
		schema = r.URL.Query().Get("schema")
	}
	list, err := sqlengine.Tables(r.Context(), db, c, schema)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "query_failed", "cannot list tables", err.Error())
		return
	}
	if list == nil {
		list = []model.TableInfo{}
	}
	common.WriteJSON(w, http.StatusOK, list)
}

func (h Handler) columns(w http.ResponseWriter, r *http.Request) {
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	schema := r.PathValue("schema")
	if schema == "" {
		schema = r.URL.Query().Get("schema")
	}
	res, err := sqlengine.TableSchema(r.Context(), db, c, schema, r.PathValue("table"))
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "query_failed", "cannot inspect table", err.Error())
		return
	}
	if res.Columns == nil {
		res.Columns = []model.ColumnInfo{}
	}
	if res.Indexes == nil {
		res.Indexes = []model.IndexInfo{}
	}
	if res.ForeignKeys == nil {
		res.ForeignKeys = []model.ForeignKeyInfo{}
	}
	common.WriteJSON(w, http.StatusOK, res)
}

func (h Handler) rows(w http.ResponseWriter, r *http.Request) {
	db, c, ok := common.OpenSQL(w, r, h.Mgr, r.PathValue("id"))
	if !ok {
		return
	}
	defer db.Close()
	schema := r.PathValue("schema")
	if schema == "" {
		schema = r.URL.Query().Get("schema")
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	res, err := sqlengine.Rows(r.Context(), db, c, schema, r.PathValue("table"), limit, offset)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "query_failed", "cannot read rows", err.Error())
		return
	}
	normalizeResult(&res)
	common.WriteJSON(w, http.StatusOK, res)
}
