// SPDX-License-Identifier: AGPL-3.0-or-later

package redis

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

type ttlRequest struct {
	Key string `json:"key"`
	TTL int64  `json:"ttl"`
}

func (h Handler) ttl(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	var req ttlRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if req.Key == "" {
		common.BadRequest(w, errors.New("key is required"))
		return
	}
	ttl, err := h.Mgr.Redis().SetTTL(r.Context(), c, req.Key, req.TTL)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "cannot update TTL", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]int64{"ttl": ttl})
}

type flushRequest struct {
	All   bool `json:"all"`
	Force bool `json:"force"`
}

func (h Handler) flush(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	var req flushRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if h.Mgr.Redis().DisableDangerous {
		common.WriteError(w, http.StatusForbidden, "operation_disabled", "dangerous Redis operations are disabled", "")
		return
	}
	if !req.Force {
		common.WriteError(w, http.StatusConflict, "confirmation_required", "flush requires explicit confirmation", "")
		return
	}
	if err := h.Mgr.Redis().Flush(r.Context(), c, req.All, req.Force); err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "flush failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"flushed": true})
}

func (h Handler) deleteKeys(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	keys := r.URL.Query()["key"]
	force, _ := strconv.ParseBool(r.URL.Query().Get("force"))
	if h.Mgr.Redis().DisableDangerous {
		common.WriteError(w, http.StatusForbidden, "operation_disabled", "dangerous Redis operations are disabled", "")
		return
	}
	if !force {
		common.WriteError(w, http.StatusConflict, "confirmation_required", "deleting keys requires explicit confirmation", "")
		return
	}
	n, err := h.Mgr.Redis().Delete(r.Context(), c, keys, force)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "delete failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]int64{"deleted": n})
}
