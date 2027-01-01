// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseMySQLProcessWithDefaultsFile(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "my.cnf")
	content := "[mysqld]\nbasedir=/opt/mysql8\ndatadir=" + filepath.Join(dir, "data") + "\nport=3307\nbind-address=127.0.0.1\n"
	if err := os.WriteFile(cfg, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"/opt/mysql8/usr/sbin/mysqld", "--defaults-file=" + cfg}
	inst := parseMySQLProcess(context.Background(), "/opt/mysql8/usr/sbin/mysqld", args)
	if inst.Type != "mysql" {
		t.Fatalf("type = %q, want mysql", inst.Type)
	}
	if inst.Port != 3307 {
		t.Fatalf("port = %d, want 3307", inst.Port)
	}
	if inst.DataDir != filepath.Join(dir, "data") {
		t.Fatalf("datadir = %q", inst.DataDir)
	}
	if inst.ConfigPath != cfg {
		t.Fatalf("config = %q", inst.ConfigPath)
	}
}

func TestParseMySQLProcessWithInlineFlags(t *testing.T) {
	args := []string{"/usr/sbin/mariadbd", "--datadir=/srv/mysql", "--port", "3308", "--bind-address=0.0.0.0"}
	inst := parseMySQLProcess(context.Background(), "/usr/sbin/mariadbd", args)
	if inst.Type != "mariadb" || inst.Port != 3308 || inst.DataDir != "/srv/mysql" || inst.Host != "127.0.0.1" {
		t.Fatalf("unexpected instance: %+v", inst)
	}
}

func TestIsMySQLDatabaseDir(t *testing.T) {
	cases := map[string]bool{
		"mysql":        true,
		"sports_db":    true,
		"mysql-files":  false,
		"#innodb_redo": false,
		"@tmp":         false,
		".hidden":      false,
		"lost+found":   false,
	}
	for name, want := range cases {
		if got := isMySQLDatabaseDir(name); got != want {
			t.Errorf("isMySQLDatabaseDir(%q) = %v, want %v", name, got, want)
		}
	}
}
