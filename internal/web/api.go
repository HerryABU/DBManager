// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

func encodeJSON(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	return json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/connections", s.listConnections)
	mux.HandleFunc("POST /api/connections", s.createConnection)
	mux.HandleFunc("PUT /api/connections/{id}", s.updateConnection)
	mux.HandleFunc("DELETE /api/connections/{id}", s.deleteConnection)
	mux.HandleFunc("POST /api/connections/{id}/test", s.testConnection)

	mux.HandleFunc("GET /api/connections/{id}/schemas", s.schemas)
	mux.HandleFunc("GET /api/connections/{id}/tables", s.tables)
	mux.HandleFunc("GET /api/connections/{id}/schemas/{schema}/tables", s.tables)
	mux.HandleFunc("GET /api/connections/{id}/tables/{table}/columns", s.columns)
	mux.HandleFunc("GET /api/connections/{id}/tables/{table}/rows", s.rows)
	mux.HandleFunc("GET /api/connections/{id}/schemas/{schema}/tables/{table}/columns", s.columns)
	mux.HandleFunc("GET /api/connections/{id}/schemas/{schema}/tables/{table}/rows", s.rows)
	mux.HandleFunc("POST /api/connections/{id}/query", s.query)

	mux.HandleFunc("GET /api/redis/{id}/keys", s.redisKeys)
	mux.HandleFunc("GET /api/redis/{id}/key", s.redisKey)
	mux.HandleFunc("POST /api/redis/{id}/ttl", s.redisTTL)
	mux.HandleFunc("GET /api/redis/{id}/info", s.redisInfo)
	mux.HandleFunc("POST /api/redis/{id}/flush", s.redisFlush)
	mux.HandleFunc("DELETE /api/redis/{id}/keys", s.redisDelete)
}

func (s *Server) listConnections(w http.ResponseWriter, r *http.Request) {
	conns, err := s.mgr.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, conns)
}

func (s *Server) createConnection(w http.ResponseWriter, r *http.Request) {
	var c model.Connection
	if err := decodeJSON(r, &c); err != nil {
		badRequest(w, err)
		return
	}
	created, err := s.mgr.Add(c)
	if err != nil {
		badRequest(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateConnection(w http.ResponseWriter, r *http.Request) {
	var c model.Connection
	if err := decodeJSON(r, &c); err != nil {
		badRequest(w, err)
		return
	}
	updated, err := s.mgr.Update(r.PathValue("id"), c)
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			notFound(w, err.Error())
		} else {
			badRequest(w, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Delete(r.PathValue("id")); err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			notFound(w, err.Error())
		} else {
			writeError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) testConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Test(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusBadGateway, "connection_failed", "connection test failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) sqlDB(r *http.Request, id string) (*sql.DB, model.Connection, error) {
	c, err := s.mgr.Get(id)
	if err != nil {
		return nil, c, err
	}
	if c.Type == model.TypeRedis {
		return nil, c, errors.New("connection is Redis; use /api/redis endpoints")
	}
	db, err := sqlengine.Open(r.Context(), c)
	if err != nil {
		return nil, c, err
	}
	return db, c, nil
}

func (s *Server) openSQL(w http.ResponseWriter, r *http.Request) (*sql.DB, model.Connection, bool) {
	db, c, err := s.sqlDB(r, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			notFound(w, err.Error())
		} else {
			writeError(w, http.StatusBadGateway, "connection_failed", "cannot open connection", err.Error())
		}
		return nil, c, false
	}
	return db, c, true
}

func (s *Server) schemas(w http.ResponseWriter, r *http.Request) {
	db, c, ok := s.openSQL(w, r)
	if !ok {
		return
	}
	defer db.Close()
	list, err := sqlengine.Schemas(r.Context(), db, c)
	if err != nil {
		writeError(w, http.StatusBadGateway, "query_failed", "cannot list schemas", err.Error())
		return
	}
	if list == nil {
		list = []model.SchemaInfo{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) tables(w http.ResponseWriter, r *http.Request) {
	db, c, ok := s.openSQL(w, r)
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
		writeError(w, http.StatusBadGateway, "query_failed", "cannot list tables", err.Error())
		return
	}
	if list == nil {
		list = []model.TableInfo{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) columns(w http.ResponseWriter, r *http.Request) {
	db, c, ok := s.openSQL(w, r)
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
		writeError(w, http.StatusBadGateway, "query_failed", "cannot inspect table", err.Error())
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
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) rows(w http.ResponseWriter, r *http.Request) {
	db, c, ok := s.openSQL(w, r)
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
		writeError(w, http.StatusBadGateway, "query_failed", "cannot read rows", err.Error())
		return
	}
	normalizeResult(&res)
	writeJSON(w, http.StatusOK, res)
}

type queryRequest struct {
	SQL   string `json:"sql"`
	Multi bool   `json:"multi"`
	Force bool   `json:"force"`
}

func (s *Server) query(w http.ResponseWriter, r *http.Request) {
	var req queryRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	stmts := sqlengine.SplitStatements(req.SQL)
	if len(stmts) == 0 {
		badRequest(w, errors.New("empty SQL"))
		return
	}
	dangerous := false
	for _, stmt := range stmts {
		if sqlengine.IsDangerous(stmt) {
			dangerous = true
			break
		}
	}
	if dangerous && !req.Force {
		writeError(w, http.StatusConflict, "confirmation_required",
			"this SQL contains a destructive statement; confirm to proceed", "")
		return
	}
	db, _, ok := s.openSQL(w, r)
	if !ok {
		return
	}
	defer db.Close()
	results, err := s.mgr.Engine().Query(r.Context(), db, req.SQL, req.Multi)
	if err != nil {
		writeError(w, http.StatusBadGateway, "query_failed", "SQL execution failed", err.Error())
		return
	}
	for i := range results {
		normalizeResult(&results[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func normalizeResult(r *model.QueryResult) {
	if r.Columns == nil {
		r.Columns = []string{}
	}
	if r.Rows == nil {
		r.Rows = [][]any{}
	}
}

func (s *Server) redisConn(w http.ResponseWriter, r *http.Request) (model.Connection, bool) {
	c, err := s.mgr.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			notFound(w, err.Error())
		} else {
			writeError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return c, false
	}
	if c.Type != model.TypeRedis {
		writeError(w, http.StatusBadRequest, "wrong_type", "connection is not Redis", "")
		return c, false
	}
	return c, true
}

func (s *Server) redisKeys(w http.ResponseWriter, r *http.Request) {
	c, ok := s.redisConn(w, r)
	if !ok {
		return
	}
	cursor, _ := strconv.ParseUint(r.URL.Query().Get("cursor"), 10, 64)
	count, _ := strconv.ParseInt(r.URL.Query().Get("count"), 10, 64)
	keys, next, err := s.mgr.Redis().Keys(r.Context(), c, cursor, r.URL.Query().Get("match"), count)
	if err != nil {
		writeError(w, http.StatusBadGateway, "redis_error", "cannot scan keys", err.Error())
		return
	}
	if keys == nil {
		keys = []model.RedisKeyInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys, "cursor": next})
}

func (s *Server) redisKey(w http.ResponseWriter, r *http.Request) {
	c, ok := s.redisConn(w, r)
	if !ok {
		return
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		badRequest(w, errors.New("key is required"))
		return
	}
	limit, _ := strconv.ParseInt(r.URL.Query().Get("limit"), 10, 64)
	val, err := s.mgr.Redis().GetValue(r.Context(), c, key, limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, "redis_error", "cannot read key", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, val)
}

type redisTTLRequest struct {
	Key string `json:"key"`
	TTL int64  `json:"ttl"`
}

func (s *Server) redisTTL(w http.ResponseWriter, r *http.Request) {
	c, ok := s.redisConn(w, r)
	if !ok {
		return
	}
	var req redisTTLRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Key == "" {
		badRequest(w, errors.New("key is required"))
		return
	}
	ttl, err := s.mgr.Redis().SetTTL(r.Context(), c, req.Key, req.TTL)
	if err != nil {
		writeError(w, http.StatusBadGateway, "redis_error", "cannot update TTL", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"ttl": ttl})
}

func (s *Server) redisInfo(w http.ResponseWriter, r *http.Request) {
	c, ok := s.redisConn(w, r)
	if !ok {
		return
	}
	info, err := s.mgr.Redis().Info(r.Context(), c)
	if err != nil {
		writeError(w, http.StatusBadGateway, "redis_error", "cannot read INFO", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

type redisFlushRequest struct {
	All   bool `json:"all"`
	Force bool `json:"force"`
}

func (s *Server) redisFlush(w http.ResponseWriter, r *http.Request) {
	c, ok := s.redisConn(w, r)
	if !ok {
		return
	}
	var req redisFlushRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if s.mgr.Redis().DisableDangerous {
		writeError(w, http.StatusForbidden, "operation_disabled", "dangerous Redis operations are disabled", "")
		return
	}
	if !req.Force {
		writeError(w, http.StatusConflict, "confirmation_required", "flush requires explicit confirmation", "")
		return
	}
	if err := s.mgr.Redis().Flush(r.Context(), c, req.All, req.Force); err != nil {
		writeError(w, http.StatusBadGateway, "redis_error", "flush failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"flushed": true})
}

func (s *Server) redisDelete(w http.ResponseWriter, r *http.Request) {
	c, ok := s.redisConn(w, r)
	if !ok {
		return
	}
	keys := r.URL.Query()["key"]
	force, _ := strconv.ParseBool(r.URL.Query().Get("force"))
	if s.mgr.Redis().DisableDangerous {
		writeError(w, http.StatusForbidden, "operation_disabled", "dangerous Redis operations are disabled", "")
		return
	}
	if !force {
		writeError(w, http.StatusConflict, "confirmation_required", "deleting keys requires explicit confirmation", "")
		return
	}
	n, err := s.mgr.Redis().Delete(r.Context(), c, keys, force)
	if err != nil {
		writeError(w, http.StatusBadGateway, "redis_error", "delete failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"deleted": n})
}

// IsConfirmationRequired reports whether an APIError asks the client to confirm.
func IsConfirmationRequired(code string) bool {
	return strings.EqualFold(code, "confirmation_required")
}
