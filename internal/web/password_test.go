// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestPasswordChangeErrors(t *testing.T) {
	ts, _ := newTestServer(t, "/")
	client := ts.Client()

	status, body := doJSON(t, client, "POST", ts.URL+"/api/password/change", map[string]any{
		"type": "sqlite", "new_password": "x",
	})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "SQLite") {
		t.Fatalf("sqlite change: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/password/change", map[string]any{
		"type": "mysql", "user": "root",
	})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "invalid_request") {
		t.Fatalf("missing new password: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/password/change", map[string]any{
		"connection_id": "missing-id", "new_password": "x",
	})
	if status != http.StatusNotFound {
		t.Fatalf("unknown connection: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/password/change", map[string]any{
		"type": "mysql", "host": "127.0.0.1", "port": 1, "user": "root", "new_password": "x",
	})
	if status != http.StatusBadGateway || !strings.Contains(string(body), "password_change_failed") {
		t.Fatalf("unreachable mysql: %d %s", status, body)
	}
}
