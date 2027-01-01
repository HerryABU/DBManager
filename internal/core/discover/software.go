// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type binaryCandidate struct {
	typ    string
	name   string
	server bool
	extra  []string
}

var candidates = []binaryCandidate{
	{typ: "mariadb", name: "mariadbd", server: true, extra: []string{"/usr/sbin/mariadbd", "/usr/libexec/mariadbd"}},
	{typ: "mariadb", name: "mariadb", server: false},
	{typ: "mysql", name: "mysqld", server: true, extra: []string{"/usr/sbin/mysqld", "/usr/libexec/mysqld"}},
	{typ: "mysql", name: "mysql", server: false},
	{typ: "postgres", name: "postgres", server: true, extra: []string{"/usr/lib/postgresql/*/bin/postgres"}},
	{typ: "postgres", name: "pg_ctl", server: false, extra: []string{"/usr/lib/postgresql/*/bin/pg_ctl"}},
	{typ: "postgres", name: "psql", server: false},
	{typ: "redis", name: "redis-server", server: true, extra: []string{"/usr/bin/redis-server", "/usr/local/bin/redis-server"}},
	{typ: "redis", name: "redis-cli", server: false},
	{typ: "sqlite", name: "sqlite3", server: false},
}

// DetectSoftware discovers installed database binaries on the local machine.
func DetectSoftware(ctx context.Context) ([]Software, []string) {
	found := map[string]*Software{}
	var warnings []string
	for _, c := range candidates {
		path := findBinary(c)
		if path == "" {
			continue
		}
		s, ok := found[c.typ]
		if !ok {
			s = &Software{Name: c.typ}
			found[c.typ] = s
		}
		if c.server || s.Binary == "" {
			s.Binary = path
			if c.server {
				s.Version = versionOf(ctx, path)
			}
		}
	}
	// Running instances reveal custom installation paths (e.g. /opt/mysql8).
	instances := DetectRunningMySQLInstances(ctx)
	runningMySQL := false
	for _, inst := range instances {
		if inst.Type == "mysql" {
			runningMySQL = true
		}
		s, ok := found[inst.Type]
		if !ok {
			s = &Software{Name: inst.Type}
			found[inst.Type] = s
		}
		if inst.Binary != "" {
			s.Binary = inst.Binary
		}
		if inst.Version != "" {
			s.Version = inst.Version
		}
		if inst.DataDir != "" {
			s.DataDir = inst.DataDir
		}
		if inst.ConfigPath != "" {
			s.ConfigPath = inst.ConfigPath
		}
	}
	// MariaDB commonly provides mysql/mysqld compatibility binaries.
	// Only merge them away when no distinct MySQL server is running.
	if m, ok := found["mariadb"]; ok && !runningMySQL {
		if my, ok2 := found["mysql"]; ok2 {
			if m.Binary == "" {
				m.Binary = my.Binary
			}
			delete(found, "mysql")
		}
	}
	out := make([]Software, 0, len(found))
	for _, s := range found {
		out = append(out, *s)
	}
	sortSoftware(out)
	return out, warnings
}

func findBinary(c binaryCandidate) string {
	if p, err := exec.LookPath(c.name); err == nil {
		return p
	}
	for _, pattern := range c.extra {
		if runtime.GOOS == "windows" {
			pattern = filepath.FromSlash(pattern)
			if strings.HasPrefix(pattern, "/usr") {
				continue
			}
		}
		matches, err := filepath.Glob(pattern)
		if err == nil && len(matches) > 0 {
			return matches[len(matches)-1]
		}
	}
	if runtime.GOOS == "windows" {
		roots := []string{`C:\Program Files`, `C:\Program Files (x86)`, `C:\ProgramData`}
		for _, root := range roots {
			patterns := []string{
				filepath.Join(root, "MySQL", "MySQL Server*", "bin", c.name+".exe"),
				filepath.Join(root, "PostgreSQL", "*", "bin", c.name+".exe"),
				filepath.Join(root, "Redis", c.name+".exe"),
			}
			for _, p := range patterns {
				if matches, err := filepath.Glob(p); err == nil && len(matches) > 0 {
					return matches[len(matches)-1]
				}
			}
		}
	}
	return ""
}

func versionOf(ctx context.Context, bin string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	if len(line) > 120 {
		line = line[:120]
	}
	return line
}

func sortSoftware(list []Software) {
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].Name < list[i].Name {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
}
