// SPDX-License-Identifier: AGPL-3.0-or-later

package model

// Supported connection types.
const (
	TypeMySQL    = "mysql"
	TypePostgres = "postgres"
	TypeSQLite   = "sqlite"
	TypeRedis    = "redis"
	TypeSSH      = "ssh"
)

// Connection describes a database connection. Password is never serialized.
type Connection struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"-"`
	Database string `json:"database,omitempty"`
	FilePath string `json:"file_path,omitempty"`
	SSLMode  string `json:"ssl_mode,omitempty"`
	RedisDB  int    `json:"redis_db,omitempty"`
	TLS      bool   `json:"tls,omitempty"`
}

// Validate checks minimal required fields.
func (c *Connection) Validate() error {
	switch c.Type {
	case TypeSQLite:
		if c.FilePath == "" {
			return errField("file_path")
		}
	case TypeMySQL, TypePostgres:
		if c.Host == "" {
			return errField("host")
		}
		if c.Port == 0 {
			c.Port = defaultPort(c.Type)
		}
		if c.User == "" {
			return errField("user")
		}
	case TypeRedis:
		if c.Host == "" {
			return errField("host")
		}
		if c.Port == 0 {
			c.Port = 6379
		}
	case TypeSSH:
		if c.Host == "" {
			return errField("host")
		}
		if c.Port == 0 {
			c.Port = 22
		}
		if c.User == "" {
			return errField("user")
		}
	default:
		return errField("type")
	}
	return nil
}

func defaultPort(typ string) int {
	switch typ {
	case TypeMySQL:
		return 3306
	case TypePostgres:
		return 5432
	case TypeRedis:
		return 6379
	}
	return 0
}

func errField(name string) error { return &FieldError{Field: name} }

// FieldError indicates a missing or invalid field.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return "invalid or missing field: " + e.Field }

// SchemaInfo is a database or PostgreSQL schema.
type SchemaInfo struct {
	Name string `json:"name"`
}

// TableInfo is a table or view.
type TableInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ColumnInfo describes a table column.
type ColumnInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default,omitempty"`
	PK       bool   `json:"pk"`
}

// IndexInfo describes an index.
type IndexInfo struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
}

// ForeignKeyInfo describes a foreign key constraint.
type ForeignKeyInfo struct {
	Name       string   `json:"name"`
	Columns    []string `json:"columns"`
	RefTable   string   `json:"ref_table"`
	RefColumns []string `json:"ref_columns"`
}

// TableSchema bundles columns, indexes and foreign keys.
type TableSchema struct {
	Columns     []ColumnInfo     `json:"columns"`
	Indexes     []IndexInfo      `json:"indexes"`
	ForeignKeys []ForeignKeyInfo `json:"foreign_keys"`
}

// QueryResult is a normalized result of a SQL statement.
type QueryResult struct {
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	Affected   int64    `json:"affected"`
	DurationMs float64  `json:"duration_ms"`
	Statement  string   `json:"statement,omitempty"`
}

// RedisKeyInfo is a SCAN result item.
type RedisKeyInfo struct {
	Key  string `json:"key"`
	Type string `json:"type"`
	TTL  int64  `json:"ttl"`
	Size int64  `json:"size,omitempty"`
}

// RedisValue is the typed value of a Redis key.
type RedisValue struct {
	Key   string   `json:"key"`
	Type  string   `json:"type"`
	TTL   int64    `json:"ttl"`
	Value string   `json:"value,omitempty"`
	Items []string `json:"items,omitempty"`
	Total int64    `json:"total,omitempty"`
}

// APIError is the unified JSON error envelope.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

func (e *APIError) Error() string { return e.Message }
