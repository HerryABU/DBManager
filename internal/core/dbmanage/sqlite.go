// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
)

// createSQLite creates a new SQLite database file without overwriting existing ones.
func createSQLite(ctx context.Context, dataDir string, req CreateRequest) (Outcome, error) {
	name := strings.TrimSpace(req.Name)
	path := strings.TrimSpace(req.FilePath)
	if name == "" && path == "" {
		return Outcome{}, invalidf("name or file_path is required")
	}
	if path == "" {
		if err := validateDBName(name, 120); err != nil {
			return Outcome{}, err
		}
		file := name
		if !hasSQLiteExt(file) {
			file += ".db"
		}
		path = filepath.Join(dataDir, "databases", file)
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(dataDir, "databases", path)
	}
	path = filepath.Clean(path)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if _, err := os.Stat(path); err == nil {
		return Outcome{}, existsf("SQLite database file %q already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Outcome{}, fmt.Errorf("stat %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Outcome{}, fmt.Errorf("create directory: %w", err)
	}
	c := model.Connection{Type: model.TypeSQLite, FilePath: path}
	db, err := sqlengine.Open(ctx, c)
	if err != nil {
		return Outcome{}, fmt.Errorf("create sqlite database: %w", err)
	}
	_, execErr := db.ExecContext(ctx, "PRAGMA user_version")
	_ = db.Close()
	if execErr != nil {
		_ = os.Remove(path)
		return Outcome{}, fmt.Errorf("initialize sqlite database: %w", execErr)
	}
	return Outcome{
		Connection: model.Connection{Name: name, Type: model.TypeSQLite, FilePath: path},
		Statements: []string{"CREATE FILE " + path},
		Message:    "已创建 SQLite 数据库文件 " + path,
	}, nil
}

func hasSQLiteExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".db", ".sqlite", ".sqlite3", ".db3", ".s3db", ".sdb":
		return true
	default:
		return false
	}
}
