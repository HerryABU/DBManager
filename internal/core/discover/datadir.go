// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/scanner"
)

// DetectDataDirs locates database software data directories and lists databases inside them.
func DetectDataDirs(ctx context.Context, sw []Software) ([]Database, map[string]string, []string) {
	dbs := []Database{}
	dirs := map[string]string{}
	var warnings []string

	has := func(name string) bool {
		for _, s := range sw {
			if s.Name == name {
				return true
			}
		}
		return false
	}

	if has("mysql") || has("mariadb") {
		instances := DetectRunningMySQLInstances(ctx)
		if len(instances) == 0 {
			typ := "mysql"
			if has("mariadb") {
				typ = "mariadb"
			}
			dir, cfg := mysqlDataDir()
			if dir != "" {
				port := 3306
				if typ == "mariadb" {
					port = 3306
				}
				instances = append(instances, DBInstance{
					Type: typ, DataDir: dir, ConfigPath: cfg, Host: "127.0.0.1", Port: port,
				})
			}
		}
		seen := map[string]bool{}
		for _, inst := range instances {
			if inst.DataDir == "" {
				continue
			}
			key := inst.Type
			if dirs[key] != "" {
				key = inst.Type + ":" + strconv.Itoa(inst.Port)
			}
			dirs[key] = inst.DataDir
			entries, err := os.ReadDir(inst.DataDir)
			if err != nil {
				warnings = append(warnings, "read "+inst.DataDir+": "+err.Error())
			} else {
				for _, e := range entries {
					if !e.IsDir() || !isMySQLDatabaseDir(e.Name()) {
						continue
					}
					dk := fmt.Sprintf("%s|%s|%d|%s", inst.Type, inst.Host, inst.Port, e.Name())
					if seen[dk] {
						continue
					}
					seen[dk] = true
					dbs = append(dbs, Database{
						Name: e.Name(), Type: inst.Type, Path: filepath.Join(inst.DataDir, e.Name()),
						Host: inst.Host, Port: inst.Port, Source: "datadir",
					})
				}
			}
			for i := range sw {
				if sw[i].Name == inst.Type && sw[i].DataDir == "" {
					sw[i].DataDir = inst.DataDir
					sw[i].ConfigPath = inst.ConfigPath
				}
			}
		}
	}

	if has("postgres") {
		dir, port, cfg := postgresDataDir(ctx)
		if dir != "" {
			dirs["postgres"] = dir
			for i := range sw {
				if sw[i].Name == "postgres" {
					sw[i].DataDir = dir
					sw[i].ConfigPath = cfg
				}
			}
			base := filepath.Join(dir, "base")
			entries, err := os.ReadDir(base)
			if err != nil {
				warnings = append(warnings, "read "+base+": "+err.Error())
			} else {
				for _, e := range entries {
					if e.IsDir() && isNumeric(e.Name()) {
						dbs = append(dbs, Database{
							Name: "oid:" + e.Name(), Type: "postgres",
							Path: filepath.Join(base, e.Name()), Port: port, Source: "datadir",
						})
					}
				}
			}
		}
	}

	if has("redis") {
		path, cfg := redisDumpFile()
		if path != "" {
			if st, err := os.Stat(path); err == nil {
				dirs["redis"] = filepath.Dir(path)
				name := filepath.Base(path)
				dbs = append(dbs, Database{
					Name: name, Type: "redis", Path: path, Size: st.Size(), Source: "datadir",
				})
				for i := range sw {
					if sw[i].Name == "redis" {
						sw[i].DataDir = filepath.Dir(path)
						sw[i].ConfigPath = cfg
					}
				}
			}
		}
	}

	// SQLite databases in user-accessible directories.
	home, _ := os.UserHomeDir()
	if home != "" {
		res, err := scanner.Scan(ctx, scanner.Options{Root: home, MaxDepth: 3, MaxFiles: 40})
		if err == nil {
			for _, f := range res.Files {
				dbs = append(dbs, Database{
					Name: f.Name, Type: "sqlite", Path: f.Path, Size: f.Size, Source: "scan",
				})
			}
		}
	}
	return dbs, dirs, warnings
}

func mysqlDataDir() (string, string) {
	candidates := []string{"/etc/mysql/my.cnf", "/etc/mysql/mariadb.conf.d/50-server.cnf", "/etc/my.cnf"}
	if runtime.GOOS == "windows" {
		candidates, _ = filepath.Glob(`C:\ProgramData\MySQL\MySQL Server*\my.ini`)
	}
	for _, cfg := range candidates {
		if v := parseConfigValue(cfg, "datadir"); v != "" {
			return v, cfg
		}
	}
	fallbacks := []string{"/var/lib/mysql", "/usr/local/var/mysql"}
	if runtime.GOOS == "windows" {
		fallbacks, _ = filepath.Glob(`C:\ProgramData\MySQL\MySQL Server*\Data`)
	}
	for _, dir := range fallbacks {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, ""
		}
	}
	return "", ""
}

func postgresDataDir(ctx context.Context) (string, int, string) {
	if out, err := exec.CommandContext(ctx, "pg_lsclusters", "--no-header").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 6 {
				port, _ := strconv.Atoi(fields[2])
				if st, err := os.Stat(fields[5]); err == nil && st.IsDir() {
					return fields[5], port, ""
				}
			}
		}
	}
	cfgs, _ := filepath.Glob("/etc/postgresql/*/main/postgresql.conf")
	for _, cfg := range cfgs {
		if v := parseConfigValue(cfg, "data_directory"); v != "" {
			return v, 5432, cfg
		}
	}
	if runtime.GOOS == "windows" {
		dirs, _ := filepath.Glob(`C:\Program Files\PostgreSQL\*\data`)
		if len(dirs) > 0 {
			return dirs[len(dirs)-1], 5432, ""
		}
	}
	return "", 0, ""
}

func redisDumpFile() (string, string) {
	for _, cfg := range []string{"/etc/redis/redis.conf", "/usr/local/etc/redis.conf"} {
		dir := parseConfigValue(cfg, "dir")
		db := parseConfigValue(cfg, "dbfilename")
		if dir != "" && db != "" {
			return filepath.Join(dir, db), cfg
		}
	}
	return "/var/lib/redis/dump.rdb", ""
}

func parseConfigValue(path, key string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 || !strings.EqualFold(strings.TrimSpace(parts[0]), key) {
			continue
		}
		v := strings.TrimSpace(parts[1])
		v = strings.Trim(v, `"'`)
		if v != "" {
			return v
		}
	}
	return ""
}

func isMySQLDatabaseDir(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "#") || strings.HasPrefix(name, "@") {
		return false
	}
	switch strings.ToLower(name) {
	case "mysql-files", "mysql-files.old", "lost+found":
		return false
	}
	return true
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
