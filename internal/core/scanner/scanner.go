// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// Database file extensions recognized by directory scanning.
var Extensions = []string{".db", ".sqlite", ".sqlite3", ".db3", ".s3db", ".sdb"}

var excludedDirs = map[string]bool{
	".git": true, ".workbuddy": true, "node_modules": true, "__pycache__": true,
	".venv": true, "venv": true, ".idea": true, ".vscode": true, "$recycle.bin": true,
	"system volume information": true, "windows": true, "program files": true,
	"program files (x86)": true, "programdata": true,
}

// FileEntry describes one discovered database file.
type FileEntry struct {
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"mod_time"`
	Ext       string    `json:"ext"`
	Connected bool      `json:"connected"`
	ConnID    string    `json:"conn_id,omitempty"`
}

// Result is the outcome of a directory scan.
type Result struct {
	Root        string      `json:"root"`
	Files       []FileEntry `json:"files"`
	DirsScanned int         `json:"dirs_scanned"`
	Truncated   bool        `json:"truncated"`
}

// Options controls a directory scan.
type Options struct {
	Root         string
	MaxDepth     int
	MaxFiles     int
	AllowedRoots []string
	Connected    map[string]string // absolute file path -> connection ID
}

// Scan walks Root and returns database files, bounded by depth and file count.
func Scan(ctx context.Context, opt Options) (Result, error) {
	root := filepath.Clean(opt.Root)
	abs, err := filepath.Abs(root)
	if err != nil {
		return Result{}, err
	}
	root = abs
	info, err := os.Stat(root)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		return Result{}, fmt.Errorf("not a directory: %s", root)
	}
	if len(opt.AllowedRoots) > 0 {
		ok := false
		for _, allowed := range opt.AllowedRoots {
			if IsUnder(root, allowed) || IsUnder(allowed, root) {
				ok = true
				break
			}
		}
		if !ok {
			return Result{}, fmt.Errorf("directory is outside configured scan roots (DBM_SCAN_ROOTS)")
		}
	}
	depth := opt.MaxDepth
	if depth <= 0 {
		depth = 3
	}
	if depth > 12 {
		depth = 12
	}
	maxFiles := opt.MaxFiles
	if maxFiles <= 0 {
		maxFiles = 500
	}
	if maxFiles > 5000 {
		maxFiles = 5000
	}
	res := Result{Root: root, Files: []FileEntry{}}
	connByPath := normalizeConnected(opt.Connected)

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return nil // skip unreadable entries
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		curDepth := 0
		if rel != "." {
			curDepth = strings.Count(rel, string(filepath.Separator)) + 1
		}
		if d.IsDir() {
			if curDepth >= depth {
				return filepath.SkipDir
			}
			if rel != "." && excludedDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			res.DirsScanned++
			return nil
		}
		if curDepth > depth {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !isDBExt(ext) {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return nil
		}
		id := connByPath[Canonical(path)]
		res.Files = append(res.Files, FileEntry{
			Path: path, Name: d.Name(), Size: st.Size(), ModTime: st.ModTime(),
			Ext: ext, Connected: id != "", ConnID: id,
		})
		if len(res.Files) >= maxFiles {
			res.Truncated = true
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil && !errors.Is(err, filepath.SkipAll) {
		return res, err
	}
	sort.Slice(res.Files, func(i, j int) bool {
		return strings.ToLower(res.Files[i].Path) < strings.ToLower(res.Files[j].Path)
	})
	return res, nil
}

func isDBExt(ext string) bool {
	for _, e := range Extensions {
		if ext == e {
			return true
		}
	}
	return false
}

// IsUnder reports whether path lies inside root (case-insensitive on Windows).
func IsUnder(path, root string) bool {
	p, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return false
	}
	r, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(r, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

// Canonical returns a cleaned absolute path for connection matching.
func Canonical(p string) string {
	abs, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		return filepath.Clean(p)
	}
	return abs
}

func normalizeConnected(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[Canonical(k)] = v
	}
	return out
}

// ConnectedPaths builds a map of SQLite connection file paths to IDs.
func ConnectedPaths(conns []model.Connection) map[string]string {
	m := make(map[string]string)
	for _, c := range conns {
		if c.Type == "sqlite" && c.FilePath != "" {
			m[Canonical(c.FilePath)] = c.ID
		}
	}
	return m
}
