// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds runtime configuration shared by WebUI, CLI and TUI.
type Config struct {
	Addr                  string   `json:"addr"`
	BasePath              string   `json:"base_path"`
	DataDir               string   `json:"data_dir"`
	LogLevel              string   `json:"log_level"`
	AllowMultiStatement   bool     `json:"allow_multi_statement"`
	DisableDangerousRedis bool     `json:"disable_dangerous_redis"`
	ScanRoots             []string `json:"scan_roots,omitempty"`
	AuthUser              string   `json:"auth_user,omitempty"`
	AuthPassword          string   `json:"auth_password,omitempty"`
	MasterKey             string   `json:"master_key,omitempty"`
	ConfigFile            string   `json:"-"`
}

// Default returns configuration with safe local-only defaults.
// DBM_DATA_DIR is honored before any HOME/XDG lookup so the server can start
// under service managers (e.g. systemd) that do not define HOME.
func Default() (*Config, error) {
	dataDir := os.Getenv("DBM_DATA_DIR")
	if dataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base, err = os.UserHomeDir()
			if err != nil {
				return nil, err
			}
		}
		dataDir = filepath.Join(base, "dbmanager")
	}
	return &Config{
		Addr:                  "127.0.0.1:8080",
		BasePath:              "/",
		DataDir:               dataDir,
		LogLevel:              "info",
		AllowMultiStatement:   false,
		DisableDangerousRedis: false,
	}, nil
}

// Load merges config.json (if present) with DBM_* environment overrides.
func Load() (*Config, error) {
	cfg, err := Default()
	if err != nil {
		return nil, err
	}
	path := os.Getenv("DBM_CONFIG")
	if path == "" {
		path = filepath.Join(cfg.DataDir, "config.json")
	}
	cfg.ConfigFile = path
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	applyEnv(cfg)
	if err := cfg.Normalize(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("DBM_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("DBM_BASE_PATH"); v != "" {
		cfg.BasePath = v
	}
	if v := os.Getenv("DBM_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("DBM_LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
	if v := os.Getenv("DBM_MASTER_KEY"); v != "" {
		cfg.MasterKey = v
	}
	if v := os.Getenv("DBM_ALLOW_MULTI_STATEMENT"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.AllowMultiStatement = b
		}
	}
	if v := os.Getenv("DBM_DISABLE_DANGEROUS_REDIS"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.DisableDangerousRedis = b
		}
	}
	if v := os.Getenv("DBM_AUTH_USER"); v != "" {
		cfg.AuthUser = v
	}
	if v := os.Getenv("DBM_AUTH_PASSWORD"); v != "" {
		cfg.AuthPassword = v
	}
	if v := os.Getenv("DBM_SCAN_ROOTS"); v != "" {
		parts := strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == ',' })
		cfg.ScanRoots = nil
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				cfg.ScanRoots = append(cfg.ScanRoots, s)
			}
		}
	}
}

// Normalize validates and canonicalizes path-like fields.
func (c *Config) Normalize() error {
	if c.Addr == "" {
		c.Addr = "127.0.0.1:8080"
	}
	bp := strings.TrimSpace(c.BasePath)
	if bp == "" {
		bp = "/"
	}
	if !strings.HasPrefix(bp, "/") {
		bp = "/" + bp
	}
	bp = strings.TrimRight(bp, "/")
	if bp == "" {
		bp = "/"
	}
	c.BasePath = bp
	c.DataDir = filepath.Clean(c.DataDir)
	c.LogLevel = strings.ToLower(strings.TrimSpace(c.LogLevel))
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	return os.MkdirAll(c.DataDir, 0o700)
}

// KeyPath returns the path of the auto-generated master key file.
func (c *Config) KeyPath() string { return filepath.Join(c.DataDir, "master.key") }

// ConnectionsPath returns the path of the encrypted connection store.
func (c *Config) ConnectionsPath() string { return filepath.Join(c.DataDir, "connections.json") }
