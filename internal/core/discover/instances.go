// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// DBInstance describes a running local MySQL or MariaDB server process.
type DBInstance struct {
	Type       string
	Binary     string
	ConfigPath string
	DataDir    string
	Port       int
	Host       string
	Version    string
}

// DetectRunningMySQLInstances inspects running server processes to locate
// custom-path MySQL/MariaDB installations that are absent from PATH and /etc.
func DetectRunningMySQLInstances(ctx context.Context) []DBInstance {
	if runtime.GOOS != "linux" {
		return nil
	}
	out := []DBInstance{}
	seen := map[string]bool{}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() || !isNumeric(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
		if len(args) == 0 {
			continue
		}
		bin := args[0]
		if exe, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe")); err == nil {
			bin = exe
		}
		if !isMySQLServerBinary(bin) && !isMySQLServerBinary(args[0]) {
			continue
		}
		inst := parseMySQLProcess(ctx, bin, args)
		if inst.DataDir == "" && inst.ConfigPath == "" {
			if dir, cfg := mysqlDataDir(); dir != "" {
				inst.DataDir = dir
				inst.ConfigPath = cfg
			}
		}
		key := inst.Type + "|" + inst.ConfigPath + "|" + inst.DataDir + "|" + strconv.Itoa(inst.Port)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, inst)
	}
	return out
}

func isMySQLServerBinary(bin string) bool {
	name := strings.ToLower(filepath.Base(bin))
	return name == "mysqld" || name == "mariadbd" || strings.HasPrefix(name, "mysqld-")
}

func parseMySQLProcess(ctx context.Context, bin string, args []string) DBInstance {
	typ := "mysql"
	if strings.Contains(strings.ToLower(bin), "mariadb") {
		typ = "mariadb"
	}
	inst := DBInstance{
		Type:    typ,
		Binary:  bin,
		Port:    3306,
		Host:    "127.0.0.1",
		Version: versionOf(ctx, bin),
	}
	opts := map[string]string{}
	for i := 1; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			continue
		}
		a = strings.TrimPrefix(a, "--")
		if k, v, ok := strings.Cut(a, "="); ok {
			opts[strings.ToLower(k)] = strings.Trim(v, `"'`)
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			opts[strings.ToLower(a)] = strings.Trim(args[i+1], `"'`)
			i++
		}
	}
	cfg := opts["defaults-file"]
	if cfg != "" {
		inst.ConfigPath = cfg
		if v := parseConfigValue(cfg, "datadir"); v != "" {
			inst.DataDir = v
		}
		if v := parseConfigValue(cfg, "port"); v != "" {
			if p, err := strconv.Atoi(v); err == nil && p > 0 {
				inst.Port = p
			}
		}
		if v := parseConfigValue(cfg, "bind-address"); v != "" {
			inst.Host = normalizeBindHost(v)
		}
	}
	if v := opts["datadir"]; v != "" {
		inst.DataDir = v
	}
	if v := opts["port"]; v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			inst.Port = p
		}
	}
	if v := opts["bind-address"]; v != "" {
		inst.Host = normalizeBindHost(v)
	}
	return inst
}

func normalizeBindHost(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "0.0.0.0" || v == "::" || v == "[::]" || v == "*" {
		return "127.0.0.1"
	}
	return v
}
