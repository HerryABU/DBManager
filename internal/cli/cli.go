// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
	"github.com/spf13/cobra"
)

// NewCommand builds the `dbmanager cli` command tree.
func NewCommand(cfg *config.Config, mgr *connmgr.Manager) *cobra.Command {
	root := &cobra.Command{Use: "cli", Short: "Scriptable command-line interface"}
	var asJSON bool
	root.PersistentFlags().BoolVar(&asJSON, "json", false, "output JSON")
	out := func(v any, headers []string, rows [][]string) error {
		if asJSON {
			return json.NewEncoder(os.Stdout).Encode(v)
		}
		printTable(os.Stdout, headers, rows)
		return nil
	}

	// conn
	connCmd := &cobra.Command{Use: "conn", Short: "Manage connections"}
	connCmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List connections",
			RunE: func(cmd *cobra.Command, _ []string) error {
				list, err := mgr.List()
				if err != nil {
					return err
				}
				rows := make([][]string, len(list))
				for i, c := range list {
					rows[i] = []string{c.ID, c.Name, c.Type, endpoint(c)}
				}
				return out(list, []string{"ID", "NAME", "TYPE", "ENDPOINT"}, rows)
			},
		},
		&cobra.Command{
			Use:   "add",
			Short: "Add a connection",
			RunE: func(cmd *cobra.Command, _ []string) error {
				c, err := flagsToConnection(cmd)
				if err != nil {
					return err
				}
				created, err := mgr.Add(c)
				if err != nil {
					return err
				}
				return out(created, []string{"ID", "NAME", "TYPE"}, [][]string{{created.ID, created.Name, created.Type}})
			},
		},
		&cobra.Command{
			Use:   "edit <id>",
			Short: "Edit a connection",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				c, err := flagsToConnection(cmd)
				if err != nil {
					return err
				}
				updated, err := mgr.Update(args[0], c)
				if err != nil {
					return err
				}
				return out(updated, []string{"ID", "NAME", "TYPE"}, [][]string{{updated.ID, updated.Name, updated.Type}})
			},
		},
		&cobra.Command{
			Use:   "del <id>",
			Short: "Delete a connection",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				if err := mgr.Delete(args[0]); err != nil {
					return err
				}
				return out(map[string]bool{"deleted": true}, []string{"DELETED"}, [][]string{{args[0]}})
			},
		},
		&cobra.Command{
			Use:   "test <id>",
			Short: "Test a connection",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				if err := mgr.Test(cmd.Context(), args[0]); err != nil {
					return err
				}
				return out(map[string]string{"status": "ok"}, []string{"STATUS"}, [][]string{{"ok"}})
			},
		},
	)
	addConnFlags(connCmd)

	// sql
	var connID, query string
	var multi, force bool
	sqlCmd := &cobra.Command{
		Use:   "sql",
		Short: "Execute SQL",
		RunE: func(cmd *cobra.Command, _ []string) error {
			db, _, err := openSQL(cmd.Context(), mgr, connID)
			if err != nil {
				return err
			}
			defer db.Close()
			stmts := sqlengine.SplitStatements(query)
			for _, s := range stmts {
				if sqlengine.IsDangerous(s) && !force {
					return fmt.Errorf("destructive SQL detected; re-run with --force: %s", s)
				}
			}
			results, err := mgr.Engine().Query(cmd.Context(), db, query, multi)
			if err != nil {
				return err
			}
			for i := range results {
				if results[i].Columns == nil {
					results[i].Columns = []string{}
				}
				if results[i].Rows == nil {
					results[i].Rows = [][]any{}
				}
			}
			return out(results, []string{"RESULT", "COLUMNS", "ROWS", "AFFECTED", "MS"},
				func() [][]string {
					rows := make([][]string, len(results))
					for i, r := range results {
						rows[i] = []string{strconv.Itoa(i + 1), strconv.Itoa(len(r.Columns)), strconv.Itoa(len(r.Rows)), strconv.FormatInt(r.Affected, 10), fmt.Sprintf("%.2f", r.DurationMs)}
					}
					return rows
				}())
		},
	}
	sqlCmd.Flags().StringVar(&connID, "conn", "", "connection ID")
	sqlCmd.Flags().StringVar(&query, "query", "", "SQL statement")
	sqlCmd.Flags().BoolVar(&multi, "multi", false, "allow multiple statements (requires DBM_ALLOW_MULTI_STATEMENT=true)")
	sqlCmd.Flags().BoolVar(&force, "force", false, "confirm destructive SQL")
	_ = sqlCmd.MarkFlagRequired("conn")
	_ = sqlCmd.MarkFlagRequired("query")

	// schema
	var schemaDB string
	schemaCmd := &cobra.Command{
		Use:   "schema",
		Short: "Inspect schemas, tables and columns",
		RunE: func(cmd *cobra.Command, _ []string) error {
			db, c, err := openSQL(cmd.Context(), mgr, connID)
			if err != nil {
				return err
			}
			defer db.Close()
			if !cmd.Flags().Changed("db") && schemaDB == "" {
				schemas, err := sqlengine.Schemas(cmd.Context(), db, c)
				if err != nil {
					return err
				}
				return out(schemas, []string{"SCHEMA"}, func() [][]string {
					r := make([][]string, len(schemas))
					for i, s := range schemas {
						r[i] = []string{s.Name}
					}
					return r
				}())
			}
			if !cmd.Flags().Changed("table") {
				tables, err := sqlengine.Tables(cmd.Context(), db, c, schemaDB)
				if err != nil {
					return err
				}
				return out(tables, []string{"TABLE", "TYPE"}, func() [][]string {
					r := make([][]string, len(tables))
					for i, t := range tables {
						r[i] = []string{t.Name, t.Type}
					}
					return r
				}())
			}
			table, _ := cmd.Flags().GetString("table")
			ts, err := sqlengine.TableSchema(cmd.Context(), db, c, schemaDB, table)
			if err != nil {
				return err
			}
			if ts.Columns == nil {
				ts.Columns = []model.ColumnInfo{}
			}
			if ts.Indexes == nil {
				ts.Indexes = []model.IndexInfo{}
			}
			if ts.ForeignKeys == nil {
				ts.ForeignKeys = []model.ForeignKeyInfo{}
			}
			return out(ts, []string{"COLUMN", "TYPE", "NULLABLE", "DEFAULT", "PK"}, func() [][]string {
				r := make([][]string, len(ts.Columns))
				for i, c := range ts.Columns {
					r[i] = []string{c.Name, c.Type, strconv.FormatBool(c.Nullable), c.Default, strconv.FormatBool(c.PK)}
				}
				return r
			}())
		},
	}
	schemaCmd.Flags().StringVar(&connID, "conn", "", "connection ID")
	schemaCmd.Flags().StringVar(&schemaDB, "db", "", "schema/database name")
	schemaCmd.Flags().String("table", "", "table name (shows columns/indexes/FKs)")
	_ = schemaCmd.MarkFlagRequired("conn")

	// redis
	redisCmd := &cobra.Command{Use: "redis", Short: "Redis operations"}
	var rMatch string
	var rCount int64
	keysCmd := &cobra.Command{
		Use:   "keys",
		Short: "SCAN keys",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := mgr.Get(connID)
			if err != nil {
				return err
			}
			keys, next, err := mgr.Redis().Keys(cmd.Context(), c, 0, rMatch, rCount)
			if err != nil {
				return err
			}
			return out(map[string]any{"keys": keys, "cursor": next}, []string{"KEY", "TYPE", "TTL"}, func() [][]string {
				r := make([][]string, len(keys))
				for i, k := range keys {
					r[i] = []string{k.Key, k.Type, strconv.FormatInt(k.TTL, 10)}
				}
				return r
			}())
		},
	}
	keysCmd.Flags().StringVar(&rMatch, "match", "*", "SCAN MATCH pattern")
	keysCmd.Flags().Int64Var(&rCount, "count", 100, "SCAN COUNT")
	keysCmd.Flags().StringVar(&connID, "conn", "", "connection ID")
	_ = keysCmd.MarkFlagRequired("conn")

	var rKey string
	var rLimit int64
	getCmd := &cobra.Command{
		Use:   "get",
		Short: "Read a key value",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := mgr.Get(connID)
			if err != nil {
				return err
			}
			v, err := mgr.Redis().GetValue(cmd.Context(), c, rKey, rLimit)
			if err != nil {
				return err
			}
			val := v.Value
			if len(v.Items) > 0 {
				val = strings.Join(v.Items, "\n")
			}
			return out(v, []string{"KEY", "TYPE", "TTL", "VALUE"}, [][]string{{v.Key, v.Type, strconv.FormatInt(v.TTL, 10), val}})
		},
	}
	getCmd.Flags().StringVar(&connID, "conn", "", "connection ID")
	getCmd.Flags().StringVar(&rKey, "key", "", "key name")
	getCmd.Flags().Int64Var(&rLimit, "limit", 200, "max items")
	_ = getCmd.MarkFlagRequired("conn")
	_ = getCmd.MarkFlagRequired("key")

	var rSet int64
	var rClear bool
	ttlCmd := &cobra.Command{
		Use:   "ttl",
		Short: "Get or set key TTL",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := mgr.Get(connID)
			if err != nil {
				return err
			}
			ttl := int64(0)
			if rClear {
				ttl = -1
			} else if cmd.Flags().Changed("set") {
				ttl = rSet
			}
			v, err := mgr.Redis().SetTTL(cmd.Context(), c, rKey, ttl)
			if err != nil {
				return err
			}
			return out(map[string]int64{"ttl": v}, []string{"TTL"}, [][]string{{strconv.FormatInt(v, 10)}})
		},
	}
	ttlCmd.Flags().StringVar(&connID, "conn", "", "connection ID")
	ttlCmd.Flags().StringVar(&rKey, "key", "", "key name")
	ttlCmd.Flags().Int64Var(&rSet, "set", 60, "set TTL in seconds")
	ttlCmd.Flags().BoolVar(&rClear, "clear", false, "clear TTL (persist key)")
	_ = ttlCmd.MarkFlagRequired("conn")
	_ = ttlCmd.MarkFlagRequired("key")

	infoCmd := &cobra.Command{
		Use:   "info",
		Short: "Show Redis INFO and DBSIZE",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := mgr.Get(connID)
			if err != nil {
				return err
			}
			info, err := mgr.Redis().Info(cmd.Context(), c)
			if err != nil {
				return err
			}
			return out(info, []string{"FIELD", "VALUE"}, [][]string{
				{"redis_version", info["redis_version"]},
				{"db_size", info["db_size"]},
			})
		},
	}
	infoCmd.Flags().StringVar(&connID, "conn", "", "connection ID")
	_ = infoCmd.MarkFlagRequired("conn")

	redisCmd.AddCommand(keysCmd, getCmd, ttlCmd, infoCmd)
	root.AddCommand(connCmd, sqlCmd, schemaCmd, redisCmd)
	addScanCommand(root, cfg, mgr)
	addRemoteCommand(root, cfg, mgr)
	addDiscoverCommand(root, cfg, mgr)
	return root
}

func openSQL(ctx context.Context, mgr *connmgr.Manager, id string) (*sql.DB, model.Connection, error) {
	if id == "" {
		return nil, model.Connection{}, fmt.Errorf("--conn is required")
	}
	c, err := mgr.Get(id)
	if err != nil {
		return nil, c, err
	}
	if c.Type == model.TypeRedis {
		return nil, c, fmt.Errorf("connection %s is Redis", id)
	}
	db, err := sqlengine.Open(ctx, c)
	return db, c, err
}

func endpoint(c model.Connection) string {
	switch c.Type {
	case model.TypeSQLite:
		return c.FilePath
	case model.TypeRedis:
		return fmt.Sprintf("%s:%d/%d", c.Host, c.Port, c.RedisDB)
	default:
		return fmt.Sprintf("%s:%d/%s", c.Host, c.Port, c.Database)
	}
}

func addConnFlags(cmd *cobra.Command) {
	for _, c := range cmd.Commands() {
		c.Flags().String("name", "", "connection name")
		c.Flags().String("type", "sqlite", "sqlite|mysql|postgres|redis")
		c.Flags().String("host", "127.0.0.1", "host")
		c.Flags().Int("port", 0, "port (auto by type)")
		c.Flags().String("user", "", "user")
		c.Flags().String("password", "", "password")
		c.Flags().String("database", "", "database")
		c.Flags().String("file-path", "", "SQLite file path")
		c.Flags().String("ssl-mode", "", "SSL mode")
		c.Flags().Int("redis-db", 0, "Redis database index")
		c.Flags().Bool("tls", false, "Redis TLS")
	}
}

func flagsToConnection(cmd *cobra.Command) (model.Connection, error) {
	get := func(name string) string { v, _ := cmd.Flags().GetString(name); return v }
	port, _ := cmd.Flags().GetInt("port")
	rdb, _ := cmd.Flags().GetInt("redis-db")
	tls, _ := cmd.Flags().GetBool("tls")
	c := model.Connection{
		Name: get("name"), Type: get("type"), Host: get("host"), Port: port,
		User: get("user"), Password: get("password"), Database: get("database"),
		FilePath: get("file-path"), SSLMode: get("ssl-mode"), RedisDB: rdb, TLS: tls,
	}
	return c, c.Validate()
}

func printTable(w io.Writer, headers []string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	_ = tw.Flush()
}
