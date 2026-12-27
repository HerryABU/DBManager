// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/HerryABU/DBManager/internal/cli"
	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/crypto"
	"github.com/HerryABU/DBManager/internal/tui"
	"github.com/HerryABU/DBManager/internal/web"
	"github.com/spf13/cobra"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	setupLogger(cfg.LogLevel)
	protector, err := crypto.Init(cfg.MasterKey, cfg.KeyPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "crypto:", err)
		os.Exit(1)
	}
	if protector.Generated() {
		fmt.Fprintf(os.Stderr, "DBManager: generated master key at %s — back it up or set DBM_MASTER_KEY\n", protector.KeyPath())
	}
	mgr, err := connmgr.New(cfg, protector)
	if err != nil {
		fmt.Fprintln(os.Stderr, "store:", err)
		os.Exit(1)
	}

	var logLevel, addr, basePath string
	root := &cobra.Command{
		Use:           "dbmanager",
		Short:         "Independent database manager (WebUI / CLI / TUI) for MySQL, PostgreSQL, SQLite and Redis",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			if logLevel != "" {
				setupLogger(logLevel)
			}
		},
	}
	root.PersistentFlags().StringVar(&logLevel, "log-level", "", "debug|info|warn|error (or DBM_LOG_LEVEL)")

	webCmd := &cobra.Command{
		Use:   "web",
		Short: "Start the WebUI server (default 127.0.0.1:8080)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if addr != "" {
				cfg.Addr = addr
			}
			if basePath != "" {
				cfg.BasePath = basePath
				if err := cfg.Normalize(); err != nil {
					return err
				}
			}
			srv, err := web.NewWithKey(cfg, mgr, protector.Key())
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return srv.Run(ctx)
		},
	}
	webCmd.Flags().StringVar(&addr, "addr", "", "listen address (or DBM_ADDR)")
	webCmd.Flags().StringVar(&basePath, "base-path", "", "URL base path (or DBM_BASE_PATH)")

	tuiCmd := &cobra.Command{
		Use:   "tui",
		Short: "Start the full-screen terminal UI",
		RunE: func(_ *cobra.Command, _ []string) error {
			return tui.Run(cfg, mgr)
		},
	}

	root.AddCommand(webCmd, cli.NewCommand(cfg, mgr), tuiCmd)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func setupLogger(level string) {
	var l slog.Level
	switch level {
	case "debug":
		l = slog.LevelDebug
	case "warn", "warning":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		l = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: l})))
}
