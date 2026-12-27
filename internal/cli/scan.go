// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/scanner"
	"github.com/spf13/cobra"
)

func addScanCommand(root *cobra.Command, cfg *config.Config, mgr *connmgr.Manager) {
	var dir string
	var depth, max int
	var add bool
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan a local directory for SQLite/database files",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dir == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				dir = home
			}
			conns, err := mgr.List()
			if err != nil {
				return err
			}
			res, err := scanner.Scan(cmd.Context(), scanner.Options{
				Root: dir, MaxDepth: depth, MaxFiles: max,
				AllowedRoots: cfg.ScanRoots,
				Connected:    scanner.ConnectedPaths(conns),
			})
			if err != nil {
				return err
			}
			created := []model.Connection{}
			if add {
				existing := scanner.ConnectedPaths(conns)
				for _, f := range res.Files {
					if _, ok := existing[scanner.Canonical(f.Path)]; ok {
						continue
					}
					name := strings.TrimSuffix(f.Name, f.Ext)
					c, err := mgr.Add(model.Connection{Name: name, Type: model.TypeSQLite, FilePath: f.Path})
					if err != nil {
						return err
					}
					f.Connected, f.ConnID = true, c.ID
					created = append(created, c)
					existing[scanner.Canonical(f.Path)] = c.ID
				}
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return json.NewEncoder(os.Stdout).Encode(map[string]any{
					"root": res.Root, "files": res.Files, "created": created, "truncated": res.Truncated,
				})
			}
			printTable(os.Stdout, []string{"PATH", "SIZE", "TYPE", "CONNECTED"}, func() [][]string {
				rows := make([][]string, len(res.Files))
				for i, f := range res.Files {
					rows[i] = []string{f.Path, strconv.FormatInt(f.Size, 10), f.Ext, strconv.FormatBool(f.Connected)}
				}
				return rows
			}())
			if len(created) > 0 {
				fmt.Fprintf(os.Stderr, "imported %d connections\n", len(created))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "directory to scan (default: home directory)")
	cmd.Flags().IntVar(&depth, "depth", 3, "maximum directory depth (1-12)")
	cmd.Flags().IntVar(&max, "max", 500, "maximum number of files returned")
	cmd.Flags().BoolVar(&add, "add", false, "import discovered files as SQLite connections")
	root.AddCommand(cmd)
}
