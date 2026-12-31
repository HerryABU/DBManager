// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/HerryABU/DBManager/internal/cli"
	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/daemon"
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

	var daemonMode, stopMode, statusMode, daemonChild bool
	webCmd := &cobra.Command{
		Use:   "web",
		Short: "Start the WebUI server (default 127.0.0.1:8080)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if addr != "" {
				cfg.Addr = addr
			}
			if basePath != "" {
				cfg.BasePath = basePath
			}
			if err := cfg.Normalize(); err != nil {
				return err
			}
			pidFile := filepath.Join(cfg.DataDir, "dbmanager.pid")
			logFile := filepath.Join(cfg.DataDir, "dbmanager.log")
			if statusMode {
				st, _ := daemon.StatusOf(pidFile)
				st.LogFile = logFile
				shownAddr, shownBase := cfg.Addr, cfg.BasePath
				if saved, ok := readState(pidFile); ok {
					shownAddr, shownBase = saved.Addr, saved.BasePath
				}
				if st.Running {
					fmt.Printf("running pid=%d url=%s pid_file=%s log_file=%s\n", st.PID, displayURL(shownAddr, shownBase), pidFile, logFile)
					return nil
				}
				fmt.Printf("not running pid_file=%s log_file=%s\n", pidFile, logFile)
				return fmt.Errorf("daemon is not running")
			}
			if stopMode {
				pid, err := daemon.Stop(pidFile)
				if err != nil {
					return err
				}
				_ = os.Remove(statePath(pidFile))
				fmt.Printf("stopped pid=%d\n", pid)
				return nil
			}
			if daemonMode && !daemonChild {
				bin, err := os.Executable()
				if err != nil {
					return err
				}
				args := []string{"web", "--daemon-child", "--addr", cfg.Addr, "--base-path", cfg.BasePath}
				if logLevel != "" {
					args = append(args, "--log-level", logLevel)
				}
				pid, err := daemon.Spawn(bin, args, pidFile, logFile)
				if errors.Is(err, daemon.ErrAlreadyRunning) {
					fmt.Printf("already running pid=%d url=%s\n", pid, displayURL(cfg.Addr, cfg.BasePath))
					return nil
				}
				if err != nil {
					return err
				}
				if ok, detail := waitHealthy(cfg.Addr, cfg.BasePath, 10*time.Second, pidFile); !ok {
					_, _ = daemon.Stop(pidFile)
					return fmt.Errorf("daemon failed to start: %s\n%s", detail, logTail(logFile, 800))
				}
				_ = writeState(pidFile, daemonState{Addr: cfg.Addr, BasePath: cfg.BasePath, PID: pid})
				fmt.Printf("DBManager WebUI started in background\n  url:      %s\n  pid:      %d\n  pid_file: %s\n  log_file: %s\n",
					displayURL(cfg.Addr, cfg.BasePath), pid, pidFile, logFile)
				return nil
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
	webCmd.Flags().BoolVar(&daemonMode, "daemon", false, "run in background (detached), with PID and log files")
	webCmd.Flags().BoolVar(&stopMode, "stop", false, "stop the background daemon")
	webCmd.Flags().BoolVar(&statusMode, "status", false, "show background daemon status")
	webCmd.Flags().BoolVar(&daemonChild, "daemon-child", false, "internal detached child flag")
	_ = webCmd.Flags().MarkHidden("daemon-child")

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
