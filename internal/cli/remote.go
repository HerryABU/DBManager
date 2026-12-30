// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/remote"
	"github.com/spf13/cobra"
)

func addRemoteCommand(root *cobra.Command, cfg *config.Config, mgr *connmgr.Manager) {
	cmd := &cobra.Command{Use: "remote", Short: "Inspect and connect to remote SSH hosts"}
	var connID, roots string
	var depth, max int
	scanCmd := &cobra.Command{
		Use:   "scan",
		Short: "Discover database software, ports and files on a remote host",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := sshConn(mgr, connID)
			if err != nil {
				return err
			}
			var rootList []string
			for _, r := range strings.Split(roots, ",") {
				if s := strings.TrimSpace(r); s != "" {
					rootList = append(rootList, s)
				}
			}
			res, err := remote.Scan(cmd.Context(), c, remote.Options{Roots: rootList, MaxDepth: depth, MaxFiles: max})
			if err != nil {
				return err
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return json.NewEncoder(os.Stdout).Encode(res)
			}
			fmt.Printf("Host: %s@%s (%s)\n", res.Host.User, res.Host.Hostname, res.Host.OS)
			printTable(os.Stdout, []string{"SOFTWARE", "BINARY", "SERVICE", "RUNNING"}, func() [][]string {
				r := make([][]string, len(res.Software))
				for i, s := range res.Software {
					r[i] = []string{s.Name, s.Binary, s.Service, strconv.FormatBool(s.Running)}
				}
				return r
			}())
			printTable(os.Stdout, []string{"PORT", "BIND", "TYPE", "TUNNEL"}, func() [][]string {
				r := make([][]string, len(res.Services))
				for i, s := range res.Services {
					r[i] = []string{strconv.Itoa(s.Port), s.Bind, s.Name, strconv.FormatBool(s.TunnelRequired)}
				}
				return r
			}())
			printTable(os.Stdout, []string{"SIZE", "PATH"}, func() [][]string {
				r := make([][]string, len(res.Files))
				for i, f := range res.Files {
					r[i] = []string{strconv.FormatInt(f.Size, 10), f.Path}
				}
				return r
			}())
			return nil
		},
	}
	scanCmd.Flags().StringVar(&connID, "conn", "", "SSH connection ID")
	scanCmd.Flags().StringVar(&roots, "roots", "", "comma-separated scan roots")
	scanCmd.Flags().IntVar(&depth, "depth", 4, "max directory depth")
	scanCmd.Flags().IntVar(&max, "max", 100, "max files")
	_ = scanCmd.MarkFlagRequired("conn")

	var tunnelPort int
	tunnelCmd := &cobra.Command{
		Use:   "tunnel",
		Short: "Open an SSH tunnel to a remote database port and create a connection",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := sshConn(mgr, connID)
			if err != nil {
				return err
			}
			t, err := mgr.Tunnels.Start(cmd.Context(), c, "127.0.0.1", tunnelPort)
			if err != nil {
				return err
			}
			typ := inferCLIType(tunnelPort)
			if typ == "" {
				typ = model.TypeMySQL
			}
			created, err := mgr.Add(model.Connection{
				Name: fmt.Sprintf("%s-%s:%d", c.Name, typ, tunnelPort),
				Type: typ, Host: "127.0.0.1", Port: t.LocalPort,
			})
			if err != nil {
				return err
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return json.NewEncoder(os.Stdout).Encode(map[string]any{"tunnel": t, "connection": created})
			}
			fmt.Printf("tunnel 127.0.0.1:%d -> %s:%d, connection=%s (%s)\n", t.LocalPort, c.Host, tunnelPort, created.ID, created.Name)
			return nil
		},
	}
	tunnelCmd.Flags().StringVar(&connID, "conn", "", "SSH connection ID")
	tunnelCmd.Flags().IntVar(&tunnelPort, "port", 3306, "remote database port")
	_ = tunnelCmd.MarkFlagRequired("conn")

	var remotePath string
	fetchCmd := &cobra.Command{
		Use:   "fetch",
		Short: "Download a remote SQLite/database file over SFTP and create a connection",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := sshConn(mgr, connID)
			if err != nil {
				return err
			}
			base := remotePath[strings.LastIndex(remotePath, "/")+1:]
			local := filepath.Join(cfg.DataDir, "remote_files", base)
			n, err := remote.FetchFile(cmd.Context(), c, remotePath, local)
			if err != nil {
				return err
			}
			created, err := mgr.Add(model.Connection{
				Name: strings.TrimSuffix(base, filepath.Ext(base)),
				Type: model.TypeSQLite, FilePath: local,
			})
			if err != nil {
				return err
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return json.NewEncoder(os.Stdout).Encode(map[string]any{"local_path": local, "size": n, "connection": created})
			}
			fmt.Printf("fetched %d bytes -> %s, connection=%s\n", n, local, created.ID)
			return nil
		},
	}
	fetchCmd.Flags().StringVar(&connID, "conn", "", "SSH connection ID")
	fetchCmd.Flags().StringVar(&remotePath, "remote-path", "", "absolute path on remote host")
	_ = fetchCmd.MarkFlagRequired("conn")
	_ = fetchCmd.MarkFlagRequired("remote-path")

	cmd.AddCommand(scanCmd, tunnelCmd, fetchCmd)
	root.AddCommand(cmd)
}

func inferCLIType(port int) string {
	switch port {
	case 3306, 3307:
		return model.TypeMySQL
	case 5432, 5433:
		return model.TypePostgres
	case 6379, 6380:
		return model.TypeRedis
	default:
		return ""
	}
}

func sshConn(mgr *connmgr.Manager, id string) (model.Connection, error) {
	c, err := mgr.Get(id)
	if err != nil {
		return c, err
	}
	if c.Type != model.TypeSSH {
		return c, fmt.Errorf("connection %s is not SSH", id)
	}
	return c, nil
}
