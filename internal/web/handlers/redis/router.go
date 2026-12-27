// SPDX-License-Identifier: AGPL-3.0-or-later

package redis

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves Redis browser routes.
type Handler struct{ common.Deps }

// Register mounts Redis routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/redis/{id}/keys", h.keys)
	mux.HandleFunc("GET /api/redis/{id}/key", h.key)
	mux.HandleFunc("POST /api/redis/{id}/ttl", h.ttl)
	mux.HandleFunc("GET /api/redis/{id}/info", h.info)
	mux.HandleFunc("POST /api/redis/{id}/flush", h.flush)
	mux.HandleFunc("DELETE /api/redis/{id}/keys", h.deleteKeys)
}

func (h Handler) conn(w http.ResponseWriter, r *http.Request) (model.Connection, bool) {
	c, err := h.Mgr.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			common.NotFound(w, err.Error())
		} else {
			common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return c, false
	}
	if c.Type != model.TypeRedis {
		common.WriteError(w, http.StatusBadRequest, "wrong_type", "connection is not Redis", "")
		return c, false
	}
	return c, true
}

func (h Handler) keys(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	cursor, _ := strconv.ParseUint(r.URL.Query().Get("cursor"), 10, 64)
	count, _ := strconv.ParseInt(r.URL.Query().Get("count"), 10, 64)
	keys, next, err := h.Mgr.Redis().Keys(r.Context(), c, cursor, r.URL.Query().Get("match"), count)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "cannot scan keys", err.Error())
		return
	}
	if keys == nil {
		keys = []model.RedisKeyInfo{}
	}
	common.WriteJSON(w, http.StatusOK, map[string]any{"keys": keys, "cursor": next})
}

func (h Handler) key(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		common.BadRequest(w, errors.New("key is required"))
		return
	}
	limit, _ := strconv.ParseInt(r.URL.Query().Get("limit"), 10, 64)
	val, err := h.Mgr.Redis().GetValue(r.Context(), c, key, limit)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "cannot read key", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, val)
}

func (h Handler) info(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	info, err := h.Mgr.Redis().Info(r.Context(), c)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "cannot read INFO", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, info)
}
