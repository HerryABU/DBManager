// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/HerryABU/DBManager/internal/core/model"
)

type kindDef struct {
	Type  string
	Label string
}

var kindDefs = []kindDef{
	{model.TypeSQLite, "SQLite"},
	{model.TypeMySQL, "MySQL / MariaDB"},
	{model.TypePostgres, "PostgreSQL"},
	{model.TypeRedis, "Redis"},
}

// BuildCatalog merges saved connections with locally discovered databases per engine kind.
func BuildCatalog(conns []model.Connection, discovered []discover.Database) Catalog {
	kinds := make([]Kind, 0, len(kindDefs))
	index := make(map[string]int, len(kindDefs))
	for i, d := range kindDefs {
		kinds = append(kinds, Kind{Type: d.Type, Label: d.Label, Databases: []DatabaseItem{}, Servers: []ServerItem{}})
		index[d.Type] = i
	}
	seenDB := map[string]bool{}
	seenServer := map[string]bool{}

	for _, c := range conns {
		ki, ok := index[c.Type]
		if !ok {
			continue
		}
		k := &kinds[ki]
		switch c.Type {
		case model.TypeSQLite:
			if c.FilePath == "" {
				continue
			}
			key := "sqlite|" + strings.ToLower(filepath.Clean(c.FilePath))
			if seenDB[key] {
				continue
			}
			seenDB[key] = true
			k.Databases = append(k.Databases, DatabaseItem{
				Name: c.Name, Type: c.Type, Path: c.FilePath,
				ConnectionID: c.ID, Source: "saved", Saved: true,
			})
		case model.TypeMySQL, model.TypePostgres:
			dbName := c.Database
			if dbName == "" {
				dbName = c.Name
			}
			if dbName != "" {
				key := fmt.Sprintf("%s|%s|%d|%s", c.Type, strings.ToLower(c.Host), c.Port, dbName)
				if !seenDB[key] {
					seenDB[key] = true
					k.Databases = append(k.Databases, DatabaseItem{
						Name: dbName, Type: c.Type, Host: c.Host, Port: c.Port,
						ConnectionID: c.ID, Source: "saved", Saved: true,
					})
				}
			}
			skey := fmt.Sprintf("%s|%s|%d", c.Type, strings.ToLower(c.Host), c.Port)
			if !seenServer[skey] {
				seenServer[skey] = true
				k.Servers = append(k.Servers, ServerItem{
					Type: c.Type, Name: c.Name, Host: c.Host, Port: c.Port,
					User: c.User, ConnectionID: c.ID, Source: "connection",
				})
			}
		case model.TypeRedis:
			key := fmt.Sprintf("redis|%s|%d|%d", strings.ToLower(c.Host), c.Port, c.RedisDB)
			if !seenDB[key] {
				seenDB[key] = true
				k.Databases = append(k.Databases, DatabaseItem{
					Name: fmt.Sprintf("%s (DB %d)", c.Name, c.RedisDB), Type: c.Type,
					Host: c.Host, Port: c.Port, ConnectionID: c.ID, Source: "saved", Saved: true,
				})
			}
			skey := fmt.Sprintf("redis|%s|%d", strings.ToLower(c.Host), c.Port)
			if !seenServer[skey] {
				seenServer[skey] = true
				k.Servers = append(k.Servers, ServerItem{
					Type: c.Type, Name: c.Name, Host: c.Host, Port: c.Port,
					ConnectionID: c.ID, Source: "connection",
				})
			}
		}
	}

	for _, d := range discovered {
		typ := normalizeType(d.Type)
		ki, ok := index[typ]
		if !ok {
			continue
		}
		k := &kinds[ki]
		switch typ {
		case model.TypeSQLite:
			if d.Path == "" {
				continue
			}
			key := "sqlite|" + strings.ToLower(filepath.Clean(d.Path))
			if seenDB[key] {
				continue
			}
			seenDB[key] = true
			k.Databases = append(k.Databases, DatabaseItem{
				Name: d.Name, Type: typ, Path: d.Path, Source: d.Source, Saved: false,
			})
		case model.TypeMySQL, model.TypePostgres:
			name := d.Name
			if name == "" || strings.HasPrefix(name, "oid:") {
				continue
			}
			host := discoveredHost(d.Host)
			port := defaultPortFor(typ, d.Port)
			key := fmt.Sprintf("%s|%s|%d|%s", typ, strings.ToLower(host), port, name)
			if !seenDB[key] {
				seenDB[key] = true
				k.Databases = append(k.Databases, DatabaseItem{
					Name: name, Type: typ, Host: host, Port: port, Source: d.Source, Saved: false,
				})
			}
			skey := fmt.Sprintf("%s|%s|%d", typ, strings.ToLower(host), port)
			if !seenServer[skey] {
				seenServer[skey] = true
				k.Servers = append(k.Servers, ServerItem{
					Type: typ, Name: host + ":" + strconv.Itoa(port), Host: host, Port: port, Source: "discovered",
				})
			}
		case model.TypeRedis:
			host := discoveredHost(d.Host)
			port := defaultPortFor(typ, d.Port)
			skey := fmt.Sprintf("redis|%s|%d", strings.ToLower(host), port)
			if !seenServer[skey] {
				seenServer[skey] = true
				k.Servers = append(k.Servers, ServerItem{
					Type: typ, Name: host + ":" + strconv.Itoa(port), Host: host, Port: port, Source: "discovered",
				})
			}
		}
	}

	for i := range kinds {
		sort.SliceStable(kinds[i].Databases, func(a, b int) bool {
			if kinds[i].Databases[a].Saved != kinds[i].Databases[b].Saved {
				return kinds[i].Databases[a].Saved
			}
			return strings.ToLower(kinds[i].Databases[a].Name) < strings.ToLower(kinds[i].Databases[b].Name)
		})
	}
	return Catalog{Kinds: kinds}
}

func normalizeType(t string) string {
	switch strings.ToLower(t) {
	case "mariadb":
		return model.TypeMySQL
	case "postgresql":
		return model.TypePostgres
	default:
		return strings.ToLower(t)
	}
}

func discoveredHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		return "127.0.0.1"
	}
	return host
}

func defaultPortFor(typ string, port int) int {
	if port > 0 {
		return port
	}
	switch typ {
	case model.TypeMySQL:
		return 3306
	case model.TypePostgres:
		return 5432
	case model.TypeRedis:
		return 6379
	default:
		return 0
	}
}
