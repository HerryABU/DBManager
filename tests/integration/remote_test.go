// SPDX-License-Identifier: AGPL-3.0-or-later

package integration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/remote"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
)

// Optional integration tests: run only when DBM_TEST_SSH_HOST is set.
// Credentials are supplied via environment variables and never hardcoded.
func sshConnection(t *testing.T) model.Connection {
	t.Helper()
	host := os.Getenv("DBM_TEST_SSH_HOST")
	if host == "" {
		t.Skip("set DBM_TEST_SSH_HOST (and DBM_TEST_SSH_USER/PASSWORD) to run remote integration tests")
	}
	port := 22
	if v := os.Getenv("DBM_TEST_SSH_PORT"); v != "" {
		port, _ = strconv.Atoi(v)
	}
	return model.Connection{
		Type: model.TypeSSH, Host: host, Port: port,
		User: os.Getenv("DBM_TEST_SSH_USER"), Password: os.Getenv("DBM_TEST_SSH_PASSWORD"),
	}
}

func TestRemotePingAndScan(t *testing.T) {
	c := sshConnection(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	user, err := remote.Ping(ctx, c)
	if err != nil {
		t.Fatalf("ssh ping: %v", err)
	}
	if user == "" {
		t.Fatal("empty remote user")
	}
	t.Logf("SSH login OK as %s", user)

	res, err := remote.Scan(ctx, c, remote.Options{MaxDepth: 4, MaxFiles: 100})
	if err != nil {
		t.Fatalf("remote scan: %v", err)
	}
	t.Logf("host=%s@%s (%s)", res.Host.User, res.Host.Hostname, res.Host.OS)
	t.Logf("software=%d services=%d configs=%d files=%d",
		len(res.Software), len(res.Services), len(res.ConfigFiles), len(res.Files))
	if res.Host.Hostname == "" {
		t.Fatal("missing hostname")
	}
	for _, s := range res.Services {
		if s.TunnelRequired != (s.Bind == "127.0.0.1" || s.Bind == "[::1]" || s.Bind == "::1" || s.Bind == "localhost") {
			t.Fatalf("wrong tunnel flag for %+v", s)
		}
	}
}

func TestRemoteTunnelAndFetch(t *testing.T) {
	c := sshConnection(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if portStr := os.Getenv("DBM_TEST_TUNNEL_PORT"); portStr != "" {
		targetPort, err := strconv.Atoi(portStr)
		if err != nil {
			t.Fatal(err)
		}
		mgr := remote.NewTunnelManager()
		defer mgr.CloseAll()
		tun, err := mgr.Start(ctx, c, "127.0.0.1", targetPort)
		if err != nil {
			t.Fatalf("start tunnel: %v", err)
		}
		t.Logf("tunnel 127.0.0.1:%d -> 127.0.0.1:%d", tun.LocalPort, targetPort)
		typ := os.Getenv("DBM_TEST_TUNNEL_TYPE")
		if typ == "" {
			typ = inferType(targetPort)
		}
		user := os.Getenv("DBM_TEST_TUNNEL_USER")
		pass := os.Getenv("DBM_TEST_TUNNEL_PASSWORD")
		var db *sql.DB
		switch typ {
		case "postgres":
			db, err = sql.Open("postgres", fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/postgres?sslmode=disable", user, pass, tun.LocalPort))
		default:
			db, err = sql.Open("mysql", fmt.Sprintf("%s:%s@tcp(127.0.0.1:%d)/", user, pass, tun.LocalPort))
		}
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var one int
		if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
			t.Fatalf("query through tunnel: %v (got %d)", err, one)
		}
		t.Logf("SELECT 1 through tunnel OK")
	}

	if remotePath := os.Getenv("DBM_TEST_REMOTE_FILE"); remotePath != "" {
		local := filepath.Join(t.TempDir(), filepath.Base(remotePath))
		n, err := remote.FetchFile(ctx, c, remotePath, local)
		if err != nil {
			t.Fatalf("sftp fetch: %v", err)
		}
		st, err := os.Stat(local)
		if err != nil || st.Size() != n {
			t.Fatalf("fetched size mismatch: %d vs %v", n, err)
		}
		t.Logf("SFTP fetch OK: %d bytes -> %s", n, local)
	}
}

func inferType(port int) string {
	switch port {
	case 5432, 5433:
		return "postgres"
	default:
		return "mysql"
	}
}
