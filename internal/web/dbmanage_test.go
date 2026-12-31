// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDBManageCatalogAndCreateSQLite(t *testing.T) {
	ts, cfg := newTestServer(t, "/")
	client := ts.Client()

	status, body := doJSON(t, client, "GET", ts.URL+"/api/dbmanage/catalog", nil)
	if status != 200 {
		t.Fatalf("catalog: %d %s", status, body)
	}
	var cat struct {
		Kinds []struct {
			Type      string `json:"type"`
			Databases []struct {
				Name         string `json:"name"`
				Saved        bool   `json:"saved"`
				ConnectionID string `json:"connection_id"`
			} `json:"databases"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal(body, &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Kinds) != 4 {
		t.Fatalf("kinds = %+v", cat.Kinds)
	}

	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/create", map[string]any{
		"type": "sqlite", "name": "wizarddb",
	})
	if status != 201 {
		t.Fatalf("create sqlite: %d %s", status, body)
	}
	var created struct {
		Connection struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			FilePath string `json:"file_path"`
		} `json:"connection"`
		Statements []string `json:"statements"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(cfg.DataDir, "databases", "wizarddb.db")
	if created.Connection.ID == "" || created.Connection.FilePath != wantPath {
		t.Fatalf("unexpected created connection: %+v", created)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("sqlite file missing: %v", err)
	}

	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/create", map[string]any{
		"type": "sqlite", "name": "wizarddb",
	})
	if status != http.StatusConflict || !strings.Contains(string(body), "already_exists") {
		t.Fatalf("duplicate sqlite: %d %s", status, body)
	}

	status, body = doJSON(t, client, "GET", ts.URL+"/api/dbmanage/catalog", nil)
	if status != 200 || !strings.Contains(string(body), `"name":"wizarddb"`) || !strings.Contains(string(body), `"saved":true`) {
		t.Fatalf("catalog after create: %d %s", status, body)
	}

	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/open", map[string]any{
		"type": "sqlite", "path": wantPath,
	})
	if status != 200 || !strings.Contains(string(body), `"id":"`+created.Connection.ID+`"`) {
		t.Fatalf("open sqlite: %d %s", status, body)
	}

	// Opening an unconnected SQLite file auto-creates a connection and reuses it.
	loose := filepath.Join(t.TempDir(), "loose.db")
	if err := os.WriteFile(loose, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/open", map[string]any{
		"type": "sqlite", "path": loose, "name": "loose",
	})
	if status != 200 || !strings.Contains(string(body), `"file_path":"`+strings.ReplaceAll(loose, `\`, `\\`)+`"`) {
		t.Fatalf("open loose sqlite: %d %s", status, body)
	}
	var firstID string
	_ = json.Unmarshal(body, &struct {
		ID *string `json:"id"`
	}{&firstID})
	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/open", map[string]any{
		"type": "sqlite", "path": loose,
	})
	if status != 200 || !strings.Contains(string(body), `"id":"`+firstID+`"`) {
		t.Fatalf("reopen loose sqlite should reuse connection: %d %s", status, body)
	}
}

func TestDBManageCreateValidationAndOpenSQL(t *testing.T) {
	ts, _ := newTestServer(t, "/")
	client := ts.Client()

	status, body := doJSON(t, client, "POST", ts.URL+"/api/dbmanage/create", map[string]any{
		"type": "mysql", "name": "bad/name", "user": "root",
	})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "invalid_request") {
		t.Fatalf("invalid mysql name: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/create", map[string]any{
		"type": "oracle", "name": "x",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("unsupported type: %d %s", status, body)
	}

	status, body = doJSON(t, client, "POST", ts.URL+"/api/connections", map[string]any{
		"name": "mysql-server", "type": "mysql", "host": "127.0.0.1", "port": 3306,
		"user": "root", "password": "secret",
	})
	if status != http.StatusCreated {
		t.Fatalf("seed mysql conn: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/open", map[string]any{
		"type": "mysql", "name": "appdb", "host": "127.0.0.1", "port": 3306,
	})
	if status != 200 || !strings.Contains(string(body), `"database":"appdb"`) || strings.Contains(string(body), "secret") {
		t.Fatalf("open mysql db: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", ts.URL+"/api/dbmanage/open", map[string]any{
		"type": "redis", "name": "cache",
	})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "credentials_required") {
		t.Fatalf("open redis without creds: %d %s", status, body)
	}
}
