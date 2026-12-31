// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/dbmanage"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

func (h Handler) create(w http.ResponseWriter, r *http.Request) {
	var req dbmanage.CreateRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if id := strings.TrimSpace(req.ConnectionID); id != "" {
		c, err := h.Mgr.Get(id)
		if err != nil {
			if errors.Is(err, connmgr.ErrNotFound) {
				common.NotFound(w, err.Error())
			} else {
				common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
			}
			return
		}
		fillServerFrom(&req, c)
	}
	out, err := dbmanage.Create(r.Context(), h.Cfg.DataDir, req)
	if err != nil {
		writeCreateError(w, err)
		return
	}
	name, err := h.uniqueName(out.Connection.Name)
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	out.Connection.Name = name
	saved, err := h.Mgr.Add(out.Connection)
	if err != nil {
		common.WriteError(w, http.StatusBadRequest, "save_failed", "database created but saving connection failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusCreated, map[string]any{
		"connection": saved,
		"statements": out.Statements,
		"message":    out.Message,
	})
}

func fillServerFrom(req *dbmanage.CreateRequest, c model.Connection) {
	if req.Type == "" {
		req.Type = c.Type
	}
	if req.Host == "" {
		req.Host = c.Host
	}
	if req.Port == 0 {
		req.Port = c.Port
	}
	if req.User == "" {
		req.User = c.User
	}
	if req.Password == "" {
		req.Password = c.Password
	}
	if req.SSLMode == "" {
		req.SSLMode = c.SSLMode
	}
	if req.Database == "" {
		req.Database = c.Database
	}
	if c.Type == model.TypeRedis {
		if req.RedisDB == 0 {
			req.RedisDB = c.RedisDB
		}
		req.TLS = req.TLS || c.TLS
	}
}

func writeCreateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, dbmanage.ErrInvalid):
		common.WriteError(w, http.StatusBadRequest, "invalid_request", err.Error(), "")
	case errors.Is(err, dbmanage.ErrExists):
		common.WriteError(w, http.StatusConflict, "already_exists", err.Error(), "")
	default:
		common.WriteError(w, http.StatusBadGateway, "create_failed", "create database failed", err.Error())
	}
}

// uniqueName picks a non-colliding connection name (base, base (2), ...).
func (h Handler) uniqueName(base string) (string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "database"
	}
	list, err := h.Mgr.List()
	if err != nil {
		return "", err
	}
	used := make(map[string]bool, len(list))
	for _, c := range list {
		used[strings.ToLower(c.Name)] = true
	}
	if !used[strings.ToLower(base)] {
		return base, nil
	}
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s (%d)", base, i)
		if !used[strings.ToLower(candidate)] {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("cannot allocate a unique connection name for %q", base)
}
