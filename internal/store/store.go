// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/crypto"
)

type record struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	User        string `json:"user,omitempty"`
	PasswordEnc string `json:"password_enc,omitempty"`
	Database    string `json:"database,omitempty"`
	FilePath    string `json:"file_path,omitempty"`
	SSLMode     string `json:"ssl_mode,omitempty"`
	RedisDB     int    `json:"redis_db,omitempty"`
	TLS         bool   `json:"tls,omitempty"`
}

type fileData struct {
	Version     int      `json:"version"`
	Connections []record `json:"connections"`
}

// Store persists connections with encrypted passwords in a JSON file.
type Store struct {
	mu        sync.Mutex
	path      string
	protector *crypto.Protector
	records   map[string]record
	order     []string
}

// Open loads the connection file, creating it if absent.
func Open(path string, protector *crypto.Protector) (*Store, error) {
	s := &Store{
		path:      path,
		protector: protector,
		records:   make(map[string]record),
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read connections: %w", err)
	}
	var data fileData
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, fmt.Errorf("parse connections: %w", err)
	}
	for _, r := range data.Connections {
		s.records[r.ID] = r
		s.order = append(s.order, r.ID)
	}
	return s, nil
}

func toRecord(c model.Connection) record {
	return record{
		ID:       c.ID,
		Name:     c.Name,
		Type:     c.Type,
		Host:     c.Host,
		Port:     c.Port,
		User:     c.User,
		Database: c.Database,
		FilePath: c.FilePath,
		SSLMode:  c.SSLMode,
		RedisDB:  c.RedisDB,
		TLS:      c.TLS,
	}
}

func (s *Store) toModel(r record) (model.Connection, error) {
	pass, err := s.protector.Decrypt(r.PasswordEnc)
	if err != nil {
		return model.Connection{}, err
	}
	return model.Connection{
		ID:       r.ID,
		Name:     r.Name,
		Type:     r.Type,
		Host:     r.Host,
		Port:     r.Port,
		User:     r.User,
		Password: pass,
		Database: r.Database,
		FilePath: r.FilePath,
		SSLMode:  r.SSLMode,
		RedisDB:  r.RedisDB,
		TLS:      r.TLS,
	}, nil
}

// List returns all connections with decrypted credentials (internal use only).
func (s *Store) List() ([]model.Connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Connection, 0, len(s.order))
	for _, id := range s.order {
		r, ok := s.records[id]
		if !ok {
			continue
		}
		c, err := s.toModel(r)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get returns one connection including its decrypted password.
func (s *Store) Get(id string) (model.Connection, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[id]
	if !ok {
		return model.Connection{}, false, nil
	}
	c, err := s.toModel(r)
	if err != nil {
		return model.Connection{}, true, err
	}
	return c, true, nil
}

// Put inserts or replaces a connection, encrypting its password.
func (s *Store) Put(c model.Connection) error {
	r := toRecord(c)
	enc, err := s.protector.Encrypt(c.Password)
	if err != nil {
		return fmt.Errorf("encrypt password: %w", err)
	}
	r.PasswordEnc = enc

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.records[r.ID]; !exists {
		s.order = append(s.order, r.ID)
	}
	s.records[r.ID] = r
	return s.flushLocked()
}

// Delete removes a connection by ID.
func (s *Store) Delete(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.records[id]; !ok {
		return false, nil
	}
	delete(s.records, id)
	next := s.order[:0]
	for _, x := range s.order {
		if x != id {
			next = append(next, x)
		}
	}
	s.order = next
	return true, s.flushLocked()
}

func (s *Store) flushLocked() error {
	conns := make([]record, 0, len(s.order))
	for _, id := range s.order {
		if r, ok := s.records[id]; ok {
			conns = append(conns, r)
		}
	}
	b, err := json.MarshalIndent(fileData{Version: 1, Connections: conns}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// NewID generates a random 16-character hex identifier.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Mask returns a copy of c with the password removed.
func Mask(c model.Connection) model.Connection {
	c.Password = ""
	return c
}
