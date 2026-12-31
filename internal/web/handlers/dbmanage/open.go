// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

type openRequest struct {
	Type         string `json:"type"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	ConnectionID string `json:"connection_id"`
}

// open resolves a selected catalog database to a saved connection, creating one when possible.
func (h Handler) open(w http.ResponseWriter, r *http.Request) {
	var in openRequest
	if err := common.DecodeJSON(r, &in); err != nil {
		common.BadRequest(w, err)
		return
	}
	if id := strings.TrimSpace(in.ConnectionID); id != "" {
		c, ok, err := h.maskedByID(id)
		if err != nil {
			common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
			return
		}
		if !ok {
			common.NotFound(w, "connection not found")
			return
		}
		common.WriteJSON(w, http.StatusOK, c)
		return
	}
	conns, err := h.Mgr.Credentials()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	switch in.Type {
	case model.TypeSQLite:
		h.openSQLite(w, in, conns)
	case model.TypeMySQL, model.TypePostgres:
		h.openSQL(w, in, conns)
	case model.TypeRedis:
		h.openRedis(w, in, conns)
	default:
		common.WriteError(w, http.StatusBadRequest, "invalid_request", "unsupported type: "+in.Type, "")
	}
}

func (h Handler) openSQLite(w http.ResponseWriter, in openRequest, conns []model.Connection) {
	if strings.TrimSpace(in.Path) == "" {
		common.WriteError(w, http.StatusBadRequest, "invalid_request", "path is required", "")
		return
	}
	for _, c := range conns {
		if c.Type == model.TypeSQLite && samePath(c.FilePath, in.Path) {
			h.writeMasked(w, c.ID)
			return
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(in.Path), filepath.Ext(in.Path))
	}
	added, err := h.Mgr.Add(model.Connection{Name: name, Type: model.TypeSQLite, FilePath: in.Path})
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	common.WriteJSON(w, http.StatusOK, added)
}

func (h Handler) openSQL(w http.ResponseWriter, in openRequest, conns []model.Connection) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		common.WriteError(w, http.StatusBadRequest, "invalid_request", "database name is required", "")
		return
	}
	for _, c := range conns {
		if c.Type != in.Type || c.Database != name {
			continue
		}
		if in.Host != "" && !strings.EqualFold(c.Host, in.Host) {
			continue
		}
		h.writeMasked(w, c.ID)
		return
	}
	var server *model.Connection
	for i := range conns {
		c := conns[i]
		if c.Type != in.Type {
			continue
		}
		if in.Host != "" && !strings.EqualFold(c.Host, in.Host) {
			continue
		}
		if in.Port != 0 && c.Port != in.Port {
			continue
		}
		if c.Database == "" {
			server = &conns[i]
			break
		}
		if server == nil {
			server = &conns[i]
		}
	}
	if server == nil {
		common.WriteError(w, http.StatusBadRequest, "credentials_required",
			"no saved server connection for "+in.Type+" at "+in.Host, "请先在创建表单中选择服务器并填写凭据，或先新建连接")
		return
	}
	added, err := h.Mgr.Add(model.Connection{
		Name: name, Type: in.Type, Host: server.Host, Port: server.Port,
		User: server.User, Password: server.Password, Database: name, SSLMode: server.SSLMode,
	})
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	common.WriteJSON(w, http.StatusOK, added)
}

func (h Handler) openRedis(w http.ResponseWriter, in openRequest, conns []model.Connection) {
	for _, c := range conns {
		if c.Type != model.TypeRedis {
			continue
		}
		if in.Host != "" && !strings.EqualFold(c.Host, in.Host) {
			continue
		}
		if in.Port != 0 && c.Port != in.Port {
			continue
		}
		h.writeMasked(w, c.ID)
		return
	}
	common.WriteError(w, http.StatusBadRequest, "credentials_required",
		"no saved Redis connection", "请先在创建表单中选择服务器并填写 Redis 密码，或先新建连接")
}

func (h Handler) writeMasked(w http.ResponseWriter, id string) {
	c, ok, err := h.maskedByID(id)
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	if !ok {
		common.NotFound(w, "connection not found")
		return
	}
	common.WriteJSON(w, http.StatusOK, c)
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
