// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/remote"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

func (h Handler) scan(w http.ResponseWriter, r *http.Request) {
	c, ok := h.conn(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	depth, _ := strconv.Atoi(q.Get("depth"))
	maxFiles, _ := strconv.Atoi(q.Get("max"))
	var roots []string
	if v := strings.TrimSpace(q.Get("roots")); v != "" {
		for _, p := range strings.Split(v, ",") {
			if root := strings.TrimSpace(p); root != "" {
				roots = append(roots, root)
			}
		}
	}
	res, err := remote.Scan(r.Context(), c, remote.Options{Roots: roots, MaxDepth: depth, MaxFiles: maxFiles})
	if err != nil {
		common.WriteError(w, http.StatusBadGateway, "remote_scan_failed", "remote scan failed", err.Error())
		return
	}
	common.WriteJSON(w, http.StatusOK, res)
}
