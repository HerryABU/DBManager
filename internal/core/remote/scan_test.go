// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"strings"
	"testing"
)

func TestParsers(t *testing.T) {
	host := parseHost("admin\nadmin-PC\nPRETTY_NAME=\"Deepin 25\"\n")
	if host.User != "admin" || host.Hostname != "admin-PC" || host.OS != "Deepin 25" {
		t.Fatalf("host: %+v", host)
	}
	sw := parseSoftware(`BIN:psql=/usr/bin/psql
BIN:sqlite3=/usr/bin/sqlite3
SVC:mariadb.service|active|/usr/sbin/mariadbd
SVC:postgresql@16-main.service|active|/usr/lib/postgresql/16/bin/postgres`)
	if len(sw) != 4 {
		t.Fatalf("software count: %+v", sw)
	}
	if got := cleanExecStart("{ path=/usr/sbin/mariadbd ; argv[]=/usr/sbin/mariadbd }"); got != "/usr/sbin/mariadbd" {
		t.Fatalf("cleanExecStart: %q", got)
	}
	merged := parseSoftware("BIN:mysql=/usr/bin/mysql\nSVC:mariadb.service|active|/usr/sbin/mariadbd")
	if len(merged) != 1 || merged[0].Name != "mariadb" || merged[0].Binary != "/usr/bin/mysql" || !merged[0].Running {
		t.Fatalf("mariadb/mysql merge failed: %+v", merged)
	}
	foundMaria := false
	for _, s := range sw {
		if s.Name == "mariadb" && s.Running && strings.Contains(s.ExecStart, "mariadbd") {
			foundMaria = true
		}
	}
	if !foundMaria {
		t.Fatalf("mariadb detection failed: %+v", sw)
	}
	svcs := parseServices("LISTEN 0 80 127.0.0.1:3306 0.0.0.0:*\nLISTEN 0 200 [::1]:5432 [::]:*\nLISTEN 0 200 0.0.0.0:6379 0.0.0.0:*\nLISTEN 0 128 0.0.0.0:22 0.0.0.0:*")
	if len(svcs) != 3 || !svcs[0].TunnelRequired || !svcs[1].TunnelRequired || svcs[2].TunnelRequired || svcs[2].Name != "redis" {
		t.Fatalf("services: %+v", svcs)
	}
	cfg := parseConfigs("CFG:/etc/mysql/my.cnf\nCFG:/etc/postgresql/16/main/postgresql.conf\n")
	if len(cfg) != 2 {
		t.Fatalf("configs: %+v", cfg)
	}
	files := parseFiles("1240\t2026-12-20 10:30\t/home/admin/demo.db\n99999\t2026-12-21 11:00\t/opt/app/data.sqlite\n", 10)
	if len(files) != 2 || files[0].Size != 1240 || files[1].Path != "/opt/app/data.sqlite" {
		t.Fatalf("files: %+v", files)
	}
}

func TestBuildScanCommandsSafety(t *testing.T) {
	cmds := buildScanCommands(Options{Roots: []string{"/home", "/tmp; rm -rf /"}, MaxDepth: 2, MaxFiles: 10})
	if len(cmds) != 6 {
		t.Fatalf("expected 6 commands, got %d", len(cmds))
	}
	parsed := parseRemoteDatabases("DATADIR:/var/lib/mysql\nDB:mysql|nvs_mysql_test|/var/lib/mysql/nvs_mysql_test\nDATADIR:/var/lib/postgresql/16/main\nDB:postgres|16384|/var/lib/postgresql/16/main/base/16384\n",
		[]Service{{Name: "mysql", Port: 3306}, {Name: "postgres", Port: 5432}},
		[]DBFile{{Path: "/home/admin/nvs.db", Size: 100}}, "192.168.1.191")
	if len(parsed) != 5 {
		t.Fatalf("remote databases: %+v", parsed)
	}
	dirs := parseDataDirs("DATADIR:/var/lib/mysql\nDATADIR:/var/lib/postgresql/16/main\n")
	if len(dirs) != 2 {
		t.Fatalf("data dirs: %+v", dirs)
	}
	if strings.Contains(cmds[4], "rm -rf") {
		t.Fatalf("unsafe root leaked into find command: %s", cmds[4])
	}
}
