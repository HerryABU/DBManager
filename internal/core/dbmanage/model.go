// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"errors"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// Sentinel errors mapped to HTTP status codes by the web layer.
var (
	ErrInvalid = errors.New("invalid request")
	ErrExists  = errors.New("already exists")
)

// CreateRequest asks to create a database (or SQLite file / Redis DB binding).
type CreateRequest struct {
	Type         string `json:"type"`
	Name         string `json:"name"`
	ConnectionID string `json:"connection_id,omitempty"`
	Host         string `json:"host,omitempty"`
	Port         int    `json:"port,omitempty"`
	User         string `json:"user,omitempty"`
	Password     string `json:"password,omitempty"`
	Database     string `json:"database,omitempty"`
	SSLMode      string `json:"ssl_mode,omitempty"`
	TLS          bool   `json:"tls,omitempty"`
	FilePath     string `json:"file_path,omitempty"`
	CreateUser   bool   `json:"create_user,omitempty"`
	NewUser      string `json:"new_user,omitempty"`
	NewPassword  string `json:"new_password,omitempty"`
	RedisDB      int    `json:"redis_db,omitempty"`
	Key          string `json:"key,omitempty"`
	Value        string `json:"value,omitempty"`
	TTL          int64  `json:"ttl,omitempty"`
}

// Outcome describes what was created and the connection to persist.
type Outcome struct {
	Connection model.Connection `json:"-"`
	Statements []string         `json:"statements"`
	Message    string           `json:"message,omitempty"`
}

// Catalog lists selectable databases grouped by kind for the wizard UI.
type Catalog struct {
	Kinds []Kind `json:"kinds"`
}

// Kind groups the databases and server endpoints of one database engine type.
type Kind struct {
	Type      string         `json:"type"`
	Label     string         `json:"label"`
	Databases []DatabaseItem `json:"databases"`
	Servers   []ServerItem   `json:"servers"`
}

// DatabaseItem is a selectable database in the wizard (saved connection or discovered).
type DatabaseItem struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Path         string `json:"path,omitempty"`
	Host         string `json:"host,omitempty"`
	Port         int    `json:"port,omitempty"`
	ConnectionID string `json:"connection_id,omitempty"`
	Source       string `json:"source"`
	Saved        bool   `json:"saved"`
}

// ServerItem is a server endpoint usable as the target for creating a database.
type ServerItem struct {
	Type         string `json:"type"`
	Name         string `json:"name,omitempty"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	User         string `json:"user,omitempty"`
	ConnectionID string `json:"connection_id,omitempty"`
	Source       string `json:"source"`
}
