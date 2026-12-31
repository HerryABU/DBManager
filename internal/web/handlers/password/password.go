// SPDX-License-Identifier: AGPL-3.0-or-later

package password

import (
	"errors"
	"net/http"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/dbmanage"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves database account password changes.
type Handler struct{ common.Deps }

// Register mounts password routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/password/change", h.change)
}

func (h Handler) change(w http.ResponseWriter, r *http.Request) {
	var req dbmanage.PasswordRequest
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
		fillFromConnection(&req, c)
	}
	out, err := dbmanage.ChangePassword(r.Context(), req)
	if err != nil {
		if errors.Is(err, dbmanage.ErrInvalid) {
			common.WriteError(w, http.StatusBadRequest, "invalid_request", err.Error(), "")
		} else {
			common.WriteError(w, http.StatusBadGateway, "password_change_failed", "change password failed", err.Error())
		}
		return
	}
	resp := map[string]any{
		"type": out.Type, "user": out.User, "host": out.Host,
		"statements": out.Statements, "message": out.Message,
		"updated_connections": 0, "connection_ids": []string{},
	}
	updated, ids, err := h.syncConnections(req, out.User, req.NewPassword)
	if err != nil {
		resp["warning"] = "password changed but saved connections could not be synced: " + err.Error()
	} else {
		resp["updated_connections"] = updated
		resp["connection_ids"] = ids
	}
	common.WriteJSON(w, http.StatusOK, resp)
}

func fillFromConnection(req *dbmanage.PasswordRequest, c model.Connection) {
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
	if req.Database == "" {
		req.Database = c.Database
	}
	if req.SSLMode == "" {
		req.SSLMode = c.SSLMode
	}
	if c.Type == model.TypeRedis {
		if req.RedisDB == 0 {
			req.RedisDB = c.RedisDB
		}
		req.TLS = req.TLS || c.TLS
	}
}

// syncConnections updates saved connections that authenticate as the changed account.
func (h Handler) syncConnections(req dbmanage.PasswordRequest, targetUser, newPassword string) (int, []string, error) {
	conns, err := h.Mgr.Credentials()
	if err != nil {
		return 0, nil, err
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := req.Port
	if port <= 0 {
		switch req.Type {
		case model.TypeMySQL:
			port = 3306
		case model.TypePostgres:
			port = 5432
		case model.TypeRedis:
			port = 6379
		}
	}
	target := strings.TrimSpace(req.TargetUser)
	if target == "" {
		target = strings.TrimSpace(req.User)
	}
	var ids []string
	for _, c := range conns {
		if c.Type != req.Type || !strings.EqualFold(c.Host, host) || c.Port != port {
			continue
		}
		if req.Type != model.TypeRedis && c.User != target && c.User != targetUser {
			continue
		}
		if c.Password == newPassword {
			continue
		}
		c.Password = newPassword
		if _, err := h.Mgr.Update(c.ID, c); err != nil {
			return len(ids), ids, err
		}
		ids = append(ids, c.ID)
	}
	return len(ids), ids, nil
}
