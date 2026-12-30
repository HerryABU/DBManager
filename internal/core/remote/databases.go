// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/discover"
)

// buildDatabaseCommand reads database software data directories and lists databases inside them.
func buildDatabaseCommand() string {
	return `d=""; for f in /etc/mysql/my.cnf /etc/mysql/mariadb.conf.d/50-server.cnf /etc/my.cnf; do [ -f "$f" ] && v=$(grep -m1 -E '^[[:space:]]*datadir[[:space:]]*=' "$f" 2>/dev/null | sed -E 's/^[^=]+=[[:space:]]*//; s/["'\'' ]//g') && [ -n "$v" ] && d="$v" && break; done; [ -z "$d" ] && [ -d /var/lib/mysql ] && d=/var/lib/mysql; if [ -n "$d" ]; then echo "DATADIR:$d"; find "$d" -maxdepth 1 -mindepth 1 -type d -printf 'DB:mysql|%f|%p\n' 2>/dev/null | head -30; fi; for pdir in $(pg_lsclusters --no-header 2>/dev/null | awk '{print $6}'); do [ -d "$pdir" ] && echo "DATADIR:$pdir" && find "$pdir/base" -maxdepth 1 -mindepth 1 -type d 2>/dev/null | head -20 | while read x; do echo "DB:postgres|$(basename "$x")|$x"; done; done; [ -f /etc/redis/redis.conf ] && rdir=$(grep -m1 '^dir ' /etc/redis/redis.conf | awk '{print $2}') && rdb=$(grep -m1 '^dbfilename ' /etc/redis/redis.conf | awk '{print $2}') && [ -n "$rdir" ] && [ -n "$rdb" ] && [ -f "$rdir/$rdb" ] && echo "DATADIR:$rdir" && echo "DB:redis|$rdb|$rdir/$rdb"; true`
}

func parseDataDirs(out string) []string {
	seen := map[string]bool{}
	var dirs []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "DATADIR:") {
			d := strings.TrimPrefix(line, "DATADIR:")
			if d != "" && !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

func parseRemoteDatabases(out string, services []Service, files []DBFile, host string) []discover.Database {
	var dbs []discover.Database
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "DB:") {
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(line, "DB:"), "|", 3)
		if len(parts) != 3 {
			continue
		}
		typ, name, path := parts[0], parts[1], parts[2]
		dbs = append(dbs, discover.Database{
			Name: name, Type: typ, Path: path, Host: host,
			Port: servicePort(services, typ), Source: "datadir",
		})
	}
	// Include discovered SQLite files as databases.
	for _, f := range files {
		dbs = append(dbs, discover.Database{
			Name: filepath.Base(f.Path), Type: "sqlite", Path: f.Path, Size: f.Size, Host: host, Source: "scan",
		})
	}
	// Include listening services as discoverable database endpoints.
	seenService := map[string]bool{}
	for _, s := range services {
		key := s.Name + ":" + s.Bind + ":" + strconv.Itoa(s.Port)
		if seenService[key] {
			continue
		}
		seenService[key] = true
		dbs = append(dbs, discover.Database{
			Name: s.Name + "@" + s.Bind + ":" + strconv.Itoa(s.Port),
			Type: s.Name, Host: s.Bind, Port: s.Port, Source: "service",
		})
	}
	return dbs
}

func servicePort(services []Service, typ string) int {
	for _, s := range services {
		if s.Name == typ || (typ == "mysql" && s.Name == "mariadb") {
			return s.Port
		}
	}
	return 0
}
