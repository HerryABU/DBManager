// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	remotecore "github.com/HerryABU/DBManager/internal/core/remote"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

type tunnelRequest struct {
	TargetHost string `json:"target_host"`
	TargetPort int    `json:"target_port"`
	Type       string `json:"type"`
	Name       string `json:"name"`
	User       string `json:"user"`
	Password   string `json:"password"`
	Database   string `json:"database"`
}

func inferType(port int) string {
	switch port {
	case 3306, 3307:
		return model.TypeMySQL
	case 5432, 5433:
		return model.TypePostgres
	case 6379, 6380:
		return model.TypeRedis
	default:
		return ""
	}
}

func (h Handler) startTunnel(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	var req tunnelRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	t, err := h.Mgr.Tunnels.Start(r.Context(), c, req.TargetHost, req.TargetPort)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "tunnel_failed", "cannot start SSH tunnel", err.Error())
		return
	}
	typ := req.Type
	if typ == "" {
		typ = inferType(req.TargetPort)
	}
	var created *model.Connection
	if typ == model.TypeMySQL || typ == model.TypePostgres || typ == model.TypeRedis {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = fmt.Sprintf("%s-%s:%d", c.Name, typ, req.TargetPort)
		}
		conn, err := h.Mgr.Add(model.Connection{
			Name: name, Type: typ, Host: "127.0.0.1", Port: t.LocalPort,
			User: req.User, Password: req.Password, Database: req.Database,
		})
		if err != nil {
			common.WriteError(w, http.StatusBadRequest, "connection_failed", "cannot create tunneled connection", err.Error())
			return
		}
		created = &conn
	}
	common.WriteJSON(w, http.StatusOK, map[string]any{"tunnel": t, "connection": created})
}

func (h Handler) tunnels(w http.ResponseWriter, r *http.Request) {
	_, ok := h.conn(w, r)
	if !ok {
		return
	}
	list := h.Mgr.Tunnels.List()
	if list == nil {
		list = []remotecore.TunnelInfo{}
	}
	common.WriteJSON(w, http.StatusOK, list)
}

func (h Handler) stopTunnel(w http.ResponseWriter, r *http.Request) {
	_, ok := h.conn(w, r)
	if !ok {
		return
	}
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil {
		common.BadRequest(w, fmt.Errorf("invalid local port"))
		return
	}
	if err := h.Mgr.Tunnels.StopByPort(port); err != nil {
		common.NotFound(w, err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]bool{"closed": true})
}
