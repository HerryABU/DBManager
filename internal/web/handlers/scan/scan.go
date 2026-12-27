// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/scanner"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

// Handler serves local directory scanning and SQLite connection import.
type Handler struct{ common.Deps }

// Register mounts directory scan routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/scan", h.scanDir)
	mux.HandleFunc("POST /api/scan/import", h.importScanned)
}

func (h Handler) scanDir(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = home
		} else {
			dir = h.Cfg.DataDir
		}
	}
	depth, _ := strconv.Atoi(r.URL.Query().Get("depth"))
	maxFiles, _ := strconv.Atoi(r.URL.Query().Get("max"))
	conns, err := h.Mgr.List()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	res, err := scanner.Scan(r.Context(), scanner.Options{
		Root: dir, MaxDepth: depth, MaxFiles: maxFiles,
		AllowedRoots: h.Cfg.ScanRoots,
		Connected:    scanner.ConnectedPaths(conns),
	})
	if err != nil {
		common.WriteError(w, http.StatusBadRequest, "scan_failed", "directory scan failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, res)
}

type importRequest struct {
	Paths []string `json:"paths"`
}

func (h Handler) importScanned(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if len(req.Paths) == 0 {
		common.BadRequest(w, errors.New("no paths supplied"))
		return
	}
	conns, err := h.Mgr.List()
	if err != nil {
		common.WriteError(w, http.StatusInternalServerError, "store_error", err.Error(), "")
		return
	}
	existing := scanner.ConnectedPaths(conns)
	created := make([]model.Connection, 0, len(req.Paths))
	skipped := make([]string, 0)
	for _, p := range req.Paths {
		abs, err := filepath.Abs(filepath.Clean(p))
		if err != nil {
			skipped = append(skipped, p+": invalid path")
			continue
		}
		key := scanner.Canonical(abs)
		if _, ok := existing[key]; ok {
			skipped = append(skipped, abs+": already connected")
			continue
		}
		st, err := os.Stat(abs)
		if err != nil || st.IsDir() {
			skipped = append(skipped, abs+": not a readable file")
			continue
		}
		if !isSupported(abs) {
			skipped = append(skipped, abs+": unsupported extension")
			continue
		}
		name := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		if name == "" {
			name = filepath.Base(abs)
		}
		c, err := h.Mgr.Add(model.Connection{Name: name, Type: model.TypeSQLite, FilePath: abs})
		if err != nil {
			skipped = append(skipped, abs+": "+err.Error())
			continue
		}
		created = append(created, c)
		existing[key] = c.ID
	}
	common.WriteJSON(w, http.StatusOK, map[string]any{"created": created, "skipped": skipped})
}

func isSupported(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	for _, e := range scanner.Extensions {
		if ext == e {
			return true
		}
	}
	return false
}
