// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import "time"

// Software describes a locally installed database engine or client.
type Software struct {
	Name       string `json:"name"`
	Binary     string `json:"binary,omitempty"`
	Version    string `json:"version,omitempty"`
	DataDir    string `json:"data_dir,omitempty"`
	ConfigPath string `json:"config_path,omitempty"`
}

// Database describes a database found in a data directory or file scan.
type Database struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Path   string `json:"path,omitempty"`
	Host   string `json:"host,omitempty"`
	Port   int    `json:"port,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Source string `json:"source,omitempty"`
}

// TableContent is a bounded preview of one table's columns and rows.
type TableContent struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Count   int64    `json:"count,omitempty"`
}

// DatabaseContent is the automatic lookup result for one database.
type DatabaseContent struct {
	Database          string         `json:"database"`
	Type              string         `json:"type"`
	Tables            []TableContent `json:"tables"`
	Error             string         `json:"error,omitempty"`
	CredentialsNeeded bool           `json:"credentials_needed,omitempty"`
}

// DiscoveryResult aggregates software, databases and optional auto-inspected content.
type DiscoveryResult struct {
	Software  []Software        `json:"software"`
	Databases []Database        `json:"databases"`
	Contents  []DatabaseContent `json:"contents,omitempty"`
	Warnings  []string          `json:"warnings,omitempty"`
	ScannedAt time.Time         `json:"scanned_at"`
}
