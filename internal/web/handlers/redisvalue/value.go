// SPDX-License-Identifier: AGPL-3.0-or-later

package redisvalue

import (
	"errors"
	"net/http"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/redissrv"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves typed Redis value mutations.
type Handler struct{ common.Deps }

// Register mounts Redis value edit routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/redis/{id}/value", h.edit)
}

func (h Handler) edit(w http.ResponseWriter, r *http.Request) {
	c, err := h.Mgr.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, connmgr.ErrNotFound) {
			common.NotFound(w, err.Error())
		} else {
			common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		}
		return
	}
	if c.Type != model.TypeRedis {
		common.WriteError(w, http.StatusBadRequest, "wrong_type", "connection is not Redis", "")
		return
	}
	var in redissrv.ValueEdit
	if err := common.DecodeJSON(r, &in); err != nil {
		common.BadRequest(w, err)
		return
	}
	if err := h.Mgr.Redis().ApplyValueEdit(r.Context(), c, in); err != nil {
		common.WriteError(w, http.StatusBadGateway, "redis_error", "cannot update value", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"updated": true})
}
