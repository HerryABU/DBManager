// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/HerryABU/DBManager/internal/core/model"
)

// Options configures a remote database discovery scan.
type Options struct {
	Roots    []string
	MaxDepth int
	MaxFiles int
}

// HostInfo identifies the remote machine.
type HostInfo struct {
	User     string `json:"user"`
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
}

// Software describes a detected database binary or systemd service.
type Software struct {
	Name      string `json:"name"`
	Binary    string `json:"binary,omitempty"`
	Service   string `json:"service,omitempty"`
	ExecStart string `json:"exec_start,omitempty"`
	Running   bool   `json:"running"`
}

// Service describes a listening database port.
type Service struct {
	Name           string `json:"name"`
	Bind           string `json:"bind"`
	Port           int    `json:"port"`
	TunnelRequired bool   `json:"tunnel_required"`
}

// DBFile describes a discovered SQLite/database file on the remote host.
type DBFile struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified,omitempty"`
}

// ScanResult is the structured output of a remote host scan.
type ScanResult struct {
	Host        HostInfo            `json:"host"`
	Software    []Software          `json:"software"`
	Services    []Service           `json:"services"`
	ConfigFiles []string            `json:"config_files"`
	DataDirs    []string            `json:"data_dirs"`
	Databases   []discover.Database `json:"databases"`
	Files       []DBFile            `json:"files"`
	Warnings    []string            `json:"warnings,omitempty"`
	ScannedAt   time.Time           `json:"scanned_at"`
}

var defaultRoots = []string{"/home", "/opt", "/srv", "/data", "/var/www"}

var excludedPaths = []string{
	".pki", ".cache", ".config", ".workbuddy", ".git", "node_modules",
	"/var/cache", "/var/lib", "/proc", "/sys",
}

// Scan inspects a remote host for database software, listening ports and database files.
func Scan(ctx context.Context, c model.Connection, opt Options) (ScanResult, error) {
	cl, err := Dial(ctx, c)
	if err != nil {
		return ScanResult{}, err
	}
	defer cl.Close()
	cmds := buildScanCommands(opt)
	outs := make([]string, len(cmds))
	res := ScanResult{ScannedAt: time.Now()}
	for i, cmd := range cmds {
		out, err := Run(ctx, cl, cmd, 20*time.Second)
		if err != nil && strings.TrimSpace(out) == "" {
			res.Warnings = append(res.Warnings, fmt.Sprintf("step %d: %v", i+1, err))
		}
		outs[i] = out
	}
	res.Host = parseHost(outs[0])
	res.Software = parseSoftware(outs[1])
	res.Services = parseServices(outs[2])
	res.ConfigFiles = parseConfigs(outs[3])
	res.Files = parseFiles(outs[4], opt.MaxFiles)
	res.DataDirs = parseDataDirs(outs[5])
	res.Databases = parseRemoteDatabases(outs[5], res.Services, res.Files, c.Host)
	return res, nil
}

func buildScanCommands(opt Options) []string {
	roots := opt.Roots
	if len(roots) == 0 {
		roots = defaultRoots
	}
	clean := make([]string, 0, len(roots))
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if strings.HasPrefix(r, "/") && !strings.ContainsAny(r, " \t;'\"$`|&") {
			clean = append(clean, r)
		}
	}
	if len(clean) == 0 {
		clean = defaultRoots
	}
	depth := opt.MaxDepth
	if depth <= 0 {
		depth = 4
	}
	if depth > 8 {
		depth = 8
	}
	maxFiles := opt.MaxFiles
	if maxFiles <= 0 {
		maxFiles = 100
	}
	if maxFiles > 500 {
		maxFiles = 500
	}
	prunes := make([]string, 0, len(excludedPaths))
	for _, ex := range excludedPaths {
		if strings.HasPrefix(ex, "/") {
			prunes = append(prunes, fmt.Sprintf("-path '%s/*' -o -path '%s'", ex, ex))
		} else {
			prunes = append(prunes, fmt.Sprintf("-path '*/%s'", ex))
		}
	}
	findCmd := fmt.Sprintf("find %s -maxdepth %d \\( %s \\) -prune -o -type f \\( -name '*.db' -o -name '*.sqlite' -o -name '*.sqlite3' -o -name '*.db3' -o -name '*.s3db' \\) -printf '%%s\\t%%TY-%%Tm-%%Td %%TH:%%TM\\t%%p\\n' 2>/dev/null | head -%d",
		strings.Join(clean, " "), depth, strings.Join(prunes, " -o "), maxFiles)

	return []string{
		"whoami; hostname; grep -m1 '^PRETTY_NAME' /etc/os-release 2>/dev/null",
		`for c in mysql mariadb mysqld mariadbd psql postgres pg_ctl redis-server redis-cli sqlite3 mongosh; do p=$(command -v "$c" 2>/dev/null); [ -n "$p" ] && echo "BIN:$c=$p"; done; for s in $(systemctl list-units --type=service --all --no-pager 2>/dev/null | awk '/mysql|mariadb|postgres|redis|mongod/{print $1}'); do echo "SVC:$s|$(systemctl is-active "$s" 2>/dev/null)|$(systemctl show -p ExecStart --value "$s" 2>/dev/null)"; done`,
		"ss -lnt 2>/dev/null || netstat -lnt 2>/dev/null",
		`for f in /etc/mysql/my.cnf /etc/mysql/mariadb.conf.d/*.cnf /etc/postgresql/*/main/postgresql.conf /etc/redis/redis.conf /etc/mongod.conf; do [ -f "$f" ] && echo "CFG:$f"; done`,
		findCmd,
		buildDatabaseCommand(),
	}
}

func parseHost(out string) HostInfo {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	h := HostInfo{}
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if h.User == "" {
			h.User = l
		} else if h.Hostname == "" {
			h.Hostname = l
		} else if strings.HasPrefix(l, "PRETTY_NAME=") {
			h.OS = strings.Trim(strings.TrimPrefix(l, "PRETTY_NAME="), `"`)
		}
	}
	return h
}

func parseSoftware(out string) []Software {
	byName := map[string]*Software{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "BIN:"):
			kv := strings.SplitN(strings.TrimPrefix(line, "BIN:"), "=", 2)
			if len(kv) != 2 {
				continue
			}
			s := ensureSW(byName, kv[0])
			s.Binary = kv[1]
		case strings.HasPrefix(line, "SVC:"):
			parts := strings.SplitN(strings.TrimPrefix(line, "SVC:"), "|", 3)
			if len(parts) == 0 {
				continue
			}
			s := ensureSW(byName, serviceName(parts[0]))
			s.Service = parts[0]
			if len(parts) > 1 {
				s.Running = strings.EqualFold(strings.TrimSpace(parts[1]), "active")
			}
			if len(parts) > 2 {
				s.ExecStart = cleanExecStart(strings.TrimSpace(parts[2]))
			}
		}
	}
	return mergeMySQLMariaDB(sortedSoftware(byName))
}

func mergeMySQLMariaDB(list []Software) []Software {
	maria, mysql := -1, -1
	for i, s := range list {
		if s.Name == "mariadb" {
			maria = i
		}
		if s.Name == "mysql" {
			mysql = i
		}
	}
	if maria < 0 || mysql < 0 {
		return list
	}
	if list[maria].Binary == "" {
		list[maria].Binary = list[mysql].Binary
	}
	if list[mysql].Running {
		list[maria].Running = true
	}
	return append(list[:mysql], list[mysql+1:]...)
}

func cleanExecStart(s string) string {
	if i := strings.Index(s, "path="); i >= 0 {
		rest := s[i+5:]
		if j := strings.IndexAny(rest, " ;"); j >= 0 {
			return strings.TrimSpace(rest[:j])
		}
		return strings.TrimSpace(rest)
	}
	return s
}

func serviceName(unit string) string {
	unit = strings.TrimSuffix(unit, ".service")
	if i := strings.Index(unit, "@"); i > 0 {
		unit = unit[:i]
	}
	switch {
	case strings.Contains(unit, "maria"):
		return "mariadb"
	case strings.Contains(unit, "mysql"):
		return "mysql"
	case strings.Contains(unit, "postgres"):
		return "postgres"
	case strings.Contains(unit, "redis"):
		return "redis"
	case strings.Contains(unit, "mongo"):
		return "mongodb"
	default:
		return unit
	}
}

func ensureSW(m map[string]*Software, name string) *Software {
	if s, ok := m[name]; ok {
		return s
	}
	s := &Software{Name: name}
	m[name] = s
	return s
}

func sortedSoftware(m map[string]*Software) []Software {
	out := make([]Software, 0, len(m))
	for _, s := range m {
		out = append(out, *s)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Name < out[i].Name {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

var dbPorts = map[int]string{
	3306: "mysql", 3307: "mysql", 5432: "postgres", 5433: "postgres",
	6379: "redis", 6380: "redis", 27017: "mongodb",
}

func parseServices(out string) []Service {
	var outServices []Service
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || !strings.EqualFold(fields[0], "LISTEN") {
			continue
		}
		addr := fields[3]
		idx := strings.LastIndex(addr, ":")
		if idx < 0 {
			continue
		}
		port, err := strconv.Atoi(addr[idx+1:])
		if err != nil {
			continue
		}
		name, ok := dbPorts[port]
		if !ok {
			continue
		}
		bind := addr[:idx]
		outServices = append(outServices, Service{
			Name: name, Bind: bind, Port: port,
			TunnelRequired: bind == "127.0.0.1" || bind == "::1" || bind == "[::1]" || bind == "localhost",
		})
	}
	return outServices
}

func parseConfigs(out string) []string {
	var cfg []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "CFG:") {
			cfg = append(cfg, strings.TrimPrefix(line, "CFG:"))
		}
	}
	return cfg
}

func parseFiles(out string, limit int) []DBFile {
	var files []DBFile
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		size, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			continue
		}
		files = append(files, DBFile{Path: parts[2], Size: size, Modified: parts[1]})
		if len(files) >= limit {
			break
		}
	}
	return files
}
