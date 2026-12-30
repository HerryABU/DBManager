// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	remotecore "github.com/HerryABU/DBManager/internal/core/remote"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

type fetchRequest struct {
	RemotePath string `json:"remote_path"`
	Name       string `json:"name"`
}

func (h Handler) fetch(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	var req fetchRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	base := filepath.Base(strings.TrimSpace(req.RemotePath))
	if base == "" || base == "." || base == "/" {
		common.BadRequest(w, fmt.Errorf("invalid remote_path"))
		return
	}
	dir := filepath.Join(h.Cfg.DataDir, "remote_files")
	dest := filepath.Join(dir, base)
	if _, err := os.Stat(dest); err == nil {
		ext := filepath.Ext(base)
		dest = filepath.Join(dir, fmt.Sprintf("%s_%d%s", strings.TrimSuffix(base, ext), time.Now().Unix(), ext))
	}
	n, err := remotecore.FetchFile(r.Context(), c, strings.TrimSpace(req.RemotePath), dest)
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "fetch_failed", "cannot download remote database file", err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
	}
	conn, err := h.Mgr.Add(model.Connection{Name: name, Type: model.TypeSQLite, FilePath: dest})
	if err != nil {
		common.WriteError(w, http.StatusBadRequest, "connection_failed", "cannot import fetched file", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, map[string]any{
		"local_path": dest, "size": n, "connection": conn,
	})
}
