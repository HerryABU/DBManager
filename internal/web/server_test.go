// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/crypto"
)

func newTestServer(t *testing.T, basePath string) (*httptest.Server, *config.Config) {
	t.Helper()
	cfg := &config.Config{
		Addr: "127.0.0.1:0", BasePath: basePath,
		DataDir: t.TempDir(), LogLevel: "error", AllowMultiStatement: true,
	}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	protector, err := crypto.Init("test-master-key", cfg.KeyPath())
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := connmgr.New(cfg, protector)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(cfg, mgr)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, cfg
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, b
}

func TestAPIFlow(t *testing.T) {
	ts, cfg := newTestServer(t, "/")
	client := ts.Client()
	base := ts.URL

	status, body := doJSON(t, client, "GET", base+"/api/health", nil)
	if status != 200 || !strings.Contains(string(body), `"ok"`) {
		t.Fatalf("health: %d %s", status, body)
	}
	res, err := client.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(page), "DBManager") {
		t.Fatalf("index: %d", res.StatusCode)
	}
	for _, asset := range []string{"/static/js/core.js", "/static/js/app.js", "/static/js/features/scan.js", "/static/js/features/dbmanage.js", "/static/js/features/password.js", "/static/js/editors/rows-edit.js", "/static/style.css"} {
		res, err := client.Get(base + asset)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("GET %s = %d", asset, res.StatusCode)
		}
	}

	dbPath := filepath.Join(cfg.DataDir, "demo.db")
	conn := map[string]any{
		"name": "demo", "type": "sqlite", "file_path": dbPath, "password": "top-secret-password",
	}
	status, body = doJSON(t, client, "POST", base+"/api/connections", conn)
	if status != 201 {
		t.Fatalf("create: %d %s", status, body)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &created)
	if created.ID == "" || strings.Contains(string(body), "top-secret-password") {
		t.Fatalf("connection response leaked secret or missing ID: %s", body)
	}
	raw, err := os.ReadFile(cfg.ConnectionsPath())
	if err != nil || strings.Contains(string(raw), "top-secret-password") {
		t.Fatalf("credentials stored in plaintext: %v", err)
	}

	id := created.ID
	status, body = doJSON(t, client, "POST", base+"/api/connections/"+id+"/query",
		map[string]any{"sql": "CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT); INSERT INTO t (name) VALUES ('alice');", "multi": true})
	if status != 200 {
		t.Fatalf("ddl/dml: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", base+"/api/connections/"+id+"/query",
		map[string]any{"sql": "SELECT * FROM t"})
	if status != 200 || !strings.Contains(string(body), "alice") {
		t.Fatalf("select: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", base+"/api/connections/"+id+"/query",
		map[string]any{"sql": "DROP TABLE t"})
	if status != http.StatusConflict || !strings.Contains(string(body), "confirmation_required") {
		t.Fatalf("expected confirmation required: %d %s", status, body)
	}
	for _, p := range []string{
		"/api/connections/" + id + "/schemas",
		"/api/connections/" + id + "/schemas/main/tables",
		"/api/connections/" + id + "/tables/t/columns",
		"/api/connections/" + id + "/tables/t/rows?limit=10",
	} {
		status, body = doJSON(t, client, "GET", base+p, nil)
		if status != 200 {
			t.Fatalf("GET %s: %d %s", p, status, body)
		}
	}
	status, body = doJSON(t, client, "POST", base+"/api/connections/"+id+"/query",
		map[string]any{"sql": "DROP TABLE t", "force": true})
	if status != 200 {
		t.Fatalf("forced drop: %d %s", status, body)
	}
	status, _ = doJSON(t, client, "DELETE", base+"/api/connections/"+id, nil)
	if status != 200 {
		t.Fatalf("delete: %d", status)
	}
}

func TestBasePath(t *testing.T) {
	ts, _ := newTestServer(t, "/dbm")
	client := ts.Client()
	for _, path := range []string{"/dbm/api/health", "/dbm/"} {
		res, err := client.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("GET %s = %d", path, res.StatusCode)
		}
	}
	res, err := client.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("outside base path should be 404, got %d", res.StatusCode)
	}
}

func TestScanAPI(t *testing.T) {
	ts, _ := newTestServer(t, "/")
	client := ts.Client()
	scanRoot := t.TempDir()
	dbFile := filepath.Join(scanRoot, "found.sqlite")
	if err := os.WriteFile(dbFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scanRoot, "ignore.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	status, body := doJSON(t, client, "GET", ts.URL+"/api/scan?dir="+url.QueryEscape(scanRoot)+"&depth=2", nil)
	if status != 200 {
		t.Fatalf("scan: %d %s", status, body)
	}
	var scanned struct {
		Files []struct {
			Path      string `json:"path"`
			Name      string `json:"name"`
			Connected bool   `json:"connected"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &scanned); err != nil {
		t.Fatal(err)
	}
	if len(scanned.Files) != 1 || scanned.Files[0].Name != "found.sqlite" || scanned.Files[0].Connected {
		t.Fatalf("unexpected scan result: %s", body)
	}

	status, body = doJSON(t, client, "POST", ts.URL+"/api/scan/import", map[string]any{"paths": []string{dbFile}})
	if status != 200 || !strings.Contains(string(body), "found") {
		t.Fatalf("import: %d %s", status, body)
	}
	status, body = doJSON(t, client, "GET", ts.URL+"/api/scan?dir="+url.QueryEscape(scanRoot)+"&depth=2", nil)
	if status != 200 || !strings.Contains(string(body), `"connected":true`) {
		t.Fatalf("rescan should mark connected: %d %s", status, body)
	}
}

func TestRowEditAPI(t *testing.T) {
	ts, cfg := newTestServer(t, "/")
	client := ts.Client()
	dbPath := filepath.Join(cfg.DataDir, "rows.db")
	status, body := doJSON(t, client, "POST", ts.URL+"/api/connections",
		map[string]any{"name": "rows", "type": "sqlite", "file_path": dbPath})
	if status != 201 {
		t.Fatalf("create conn: %d %s", status, body)
	}
	var conn struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &conn)
	base := ts.URL + "/api/connections/" + conn.ID + "/schemas/main/tables/users"

	status, body = doJSON(t, client, "POST", ts.URL+"/api/connections/"+conn.ID+"/query",
		map[string]any{"sql": "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)"})
	if status != 200 {
		t.Fatalf("create table: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", base+"/rows", map[string]any{"values": map[string]any{"name": "alice"}})
	if status != 200 || !strings.Contains(string(body), `"affected":1`) {
		t.Fatalf("insert row: %d %s", status, body)
	}
	status, body = doJSON(t, client, "PUT", base+"/rows",
		map[string]any{"pk": map[string]any{"id": 1}, "values": map[string]any{"name": "bob"}})
	if status != 200 {
		t.Fatalf("update row: %d %s", status, body)
	}
	status, body = doJSON(t, client, "GET", base+"/rows", nil)
	if status != 200 || !strings.Contains(string(body), "bob") {
		t.Fatalf("read rows: %d %s", status, body)
	}
	status, body = doJSON(t, client, "DELETE", base+"/rows?pk="+url.QueryEscape(`{"id":1}`), nil)
	if status != 200 || !strings.Contains(string(body), `"affected":1`) {
		t.Fatalf("delete row: %d %s", status, body)
	}
}

func TestDDLAPI(t *testing.T) {
	ts, cfg := newTestServer(t, "/")
	client := ts.Client()
	status, body := doJSON(t, client, "POST", ts.URL+"/api/connections", map[string]any{
		"name": "ddl", "type": "sqlite", "file_path": filepath.Join(cfg.DataDir, "ddl.db"),
	})
	if status != 201 {
		t.Fatalf("create conn: %d %s", status, body)
	}
	var conn struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &conn)
	base := ts.URL + "/api/connections/" + conn.ID + "/schemas/main/tables"

	status, body = doJSON(t, client, "POST", base, map[string]any{
		"name": "users",
		"columns": []map[string]any{
			{"name": "id", "type": "INTEGER", "pk": true},
			{"name": "name", "type": "TEXT", "nullable": false},
		},
	})
	if status != 200 {
		t.Fatalf("create table: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", base+"/users/columns", map[string]any{"name": "email", "type": "TEXT", "nullable": true})
	if status != 200 {
		t.Fatalf("add column: %d %s", status, body)
	}
	status, body = doJSON(t, client, "POST", base+"/users/indexes", map[string]any{"name": "idx_email", "columns": []string{"email"}, "unique": true})
	if status != 200 {
		t.Fatalf("create index: %d %s", status, body)
	}
	status, body = doJSON(t, client, "GET", base+"/users/columns", nil)
	if status != 200 || !strings.Contains(string(body), "idx_email") || !strings.Contains(string(body), "email") {
		t.Fatalf("inspect: %d %s", status, body)
	}
	status, body = doJSON(t, client, "DELETE", base+"/users/columns/email", nil)
	if status != http.StatusConflict || !strings.Contains(string(body), "confirmation_required") {
		t.Fatalf("expected confirmation: %d %s", status, body)
	}
	status, body = doJSON(t, client, "DELETE", base+"/users/indexes/idx_email?force=true", nil)
	if status != 200 {
		t.Fatalf("drop index: %d %s", status, body)
	}
	status, body = doJSON(t, client, "DELETE", base+"/users/columns/email?force=true", nil)
	if status != 200 {
		t.Fatalf("drop column: %d %s", status, body)
	}
	status, body = doJSON(t, client, "DELETE", base+"/users?force=true", nil)
	if status != 200 {
		t.Fatalf("drop table: %d %s", status, body)
	}
}

func TestOptionalSessionAuth(t *testing.T) {
	cfg := &config.Config{
		Addr: "127.0.0.1:0", BasePath: "/", DataDir: t.TempDir(), LogLevel: "error",
		AuthUser: "admin", AuthPassword: "secret",
	}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	protector, err := crypto.Init("test-master-key", cfg.KeyPath())
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := connmgr.New(cfg, protector)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewWithKey(cfg, mgr, protector.Key())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	client := ts.Client()

	status, body := doJSON(t, client, "GET", ts.URL+"/api/me", nil)
	if status != 200 || !strings.Contains(string(body), `"auth_required":true`) {
		t.Fatalf("me: %d %s", status, body)
	}
	status, _ = doJSON(t, client, "GET", ts.URL+"/api/connections", nil)
	if status != 401 {
		t.Fatalf("expected 401 without session, got %d", status)
	}
	status, _ = doJSON(t, client, "POST", ts.URL+"/api/login", map[string]any{"username": "admin", "password": "wrong"})
	if status != 401 {
		t.Fatalf("expected 401 on wrong password, got %d", status)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/login", strings.NewReader(`{"username":"admin","password":"secret"}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("login failed: %d", res.StatusCode)
	}
	var session *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "dbm_session" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("missing session cookie")
	}
	req, _ = http.NewRequest("GET", ts.URL+"/api/connections", nil)
	req.AddCookie(session)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("expected 200 with session, got %d", res.StatusCode)
	}
}
