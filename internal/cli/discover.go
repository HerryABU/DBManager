// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/discover"
	"github.com/spf13/cobra"
)

func addDiscoverCommand(root *cobra.Command, _ *config.Config, mgr *connmgr.Manager) {
	var inspect bool
	var maxDB int
	cmd := &cobra.Command{
		Use:   "discover",
		Short: "Auto-detect local database software, data directories and contents",
		RunE: func(cmd *cobra.Command, _ []string) error {
			conns, err := mgr.Credentials()
			if err != nil {
				return err
			}
			res, err := discover.Discover(cmd.Context(), inspect, conns)
			if err != nil {
				return err
			}
			if maxDB > 0 && len(res.Databases) > maxDB {
				res.Databases = res.Databases[:maxDB]
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return json.NewEncoder(os.Stdout).Encode(res)
			}
			printTable(os.Stdout, []string{"SOFTWARE", "VERSION", "BINARY", "DATA_DIR"}, func() [][]string {
				r := make([][]string, len(res.Software))
				for i, s := range res.Software {
					r[i] = []string{s.Name, s.Version, s.Binary, s.DataDir}
				}
				return r
			}())
			printTable(os.Stdout, []string{"TYPE", "NAME", "PATH", "SIZE"}, func() [][]string {
				r := make([][]string, len(res.Databases))
				for i, d := range res.Databases {
					r[i] = []string{d.Type, d.Name, d.Path, strconv.FormatInt(d.Size, 10)}
				}
				return r
			}())
			if inspect {
				for _, c := range res.Contents {
					fmt.Printf("\n%s (%s): %d tables", c.Database, c.Type, len(c.Tables))
					if c.Error != "" {
						fmt.Printf(" [%s]", c.Error)
					}
					fmt.Println()
					for _, t := range c.Tables {
						fmt.Printf("  - %s (%d rows): %v\n", t.Name, len(t.Rows), t.Columns)
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&inspect, "inspect", true, "automatically execute lookup queries for database contents")
	cmd.Flags().IntVar(&maxDB, "max", 0, "limit number of databases displayed (0=all)")
	root.AddCommand(cmd)
}
