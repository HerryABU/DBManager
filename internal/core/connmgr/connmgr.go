// SPDX-License-Identifier: AGPL-3.0-or-later

package connmgr

import (
	"context"
	"errors"
	"fmt"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/HerryABU/DBManager/internal/core/redissrv"
	"github.com/HerryABU/DBManager/internal/core/remote"
	"github.com/HerryABU/DBManager/internal/core/sqlengine"
	"github.com/HerryABU/DBManager/internal/crypto"
	"github.com/HerryABU/DBManager/internal/store"
)

// ErrNotFound is returned when a connection ID does not exist.
var ErrNotFound = errors.New("connection not found")

// Manager provides connection CRUD and health checks to all three frontends.
type Manager struct {
	store   *store.Store
	engine  sqlengine.Engine
	redis   *redissrv.Service
	Tunnels *remote.TunnelManager
}

// New opens the encrypted connection store.
func New(cfg *config.Config, protector *crypto.Protector) (*Manager, error) {
	st, err := store.Open(cfg.ConnectionsPath(), protector)
	if err != nil {
		return nil, err
	}
	return &Manager{
		store:   st,
		engine:  sqlengine.Engine{AllowMultiStatement: cfg.AllowMultiStatement},
		redis:   redissrv.New(cfg.DisableDangerousRedis),
		Tunnels: remote.NewTunnelManager(),
	}, nil
}

// List returns masked connections (no passwords).
func (m *Manager) List() ([]model.Connection, error) {
	all, err := m.store.List()
	if err != nil {
		return nil, err
	}
	out := make([]model.Connection, len(all))
	for i, c := range all {
		out[i] = store.Mask(c)
	}
	return out, nil
}

// Credentials returns stored connections including secrets for internal inspection only.
func (m *Manager) Credentials() ([]model.Connection, error) {
	return m.store.List()
}

// Get returns a connection with credentials for internal engine use.
func (m *Manager) Get(id string) (model.Connection, error) {
	c, ok, err := m.store.Get(id)
	if err != nil {
		return model.Connection{}, err
	}
	if !ok {
		return model.Connection{}, ErrNotFound
	}
	return c, nil
}

// Add validates and stores a new connection, returning a masked copy.
func (m *Manager) Add(in model.Connection) (model.Connection, error) {
	if in.ID == "" {
		in.ID = store.NewID()
	}
	if in.Name == "" {
		return model.Connection{}, errors.New("name is required")
	}
	if err := in.Validate(); err != nil {
		return model.Connection{}, err
	}
	if err := m.store.Put(in); err != nil {
		return model.Connection{}, err
	}
	return store.Mask(in), nil
}

// Update edits an existing connection; empty password keeps the old secret.
func (m *Manager) Update(id string, in model.Connection) (model.Connection, error) {
	old, err := m.Get(id)
	if err != nil {
		return model.Connection{}, err
	}
	in.ID = id
	if in.Name == "" {
		in.Name = old.Name
	}
	if in.Password == "" {
		in.Password = old.Password
	}
	if err := in.Validate(); err != nil {
		return model.Connection{}, err
	}
	if err := m.store.Put(in); err != nil {
		return model.Connection{}, err
	}
	return store.Mask(in), nil
}

// Delete removes a connection.
func (m *Manager) Delete(id string) error {
	ok, err := m.store.Delete(id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// Test verifies that a stored connection is reachable.
func (m *Manager) Test(ctx context.Context, id string) error {
	c, err := m.Get(id)
	if err != nil {
		return err
	}
	switch c.Type {
	case model.TypeRedis:
		return redissrv.Ping(ctx, c)
	case model.TypeSSH:
		_, err := remote.Ping(ctx, c)
		return err
	case model.TypeMySQL, model.TypePostgres, model.TypeSQLite:
		db, err := sqlengine.Open(ctx, c)
		if err != nil {
			return err
		}
		return db.Close()
	default:
		return fmt.Errorf("unsupported connection type: %s", c.Type)
	}
}

// Engine exposes SQL engine options.
func (m *Manager) Engine() *sqlengine.Engine { return &m.engine }

// Redis exposes the Redis service.
func (m *Manager) Redis() *redissrv.Service { return m.redis }
