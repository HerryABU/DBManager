// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/web/handlers/auth"
	"github.com/HerryABU/DBManager/internal/web/handlers/common"
	"github.com/HerryABU/DBManager/internal/web/handlers/connections"
	dbmanagehandler "github.com/HerryABU/DBManager/internal/web/handlers/dbmanage"
	"github.com/HerryABU/DBManager/internal/web/handlers/discover"
	passwordhandler "github.com/HerryABU/DBManager/internal/web/handlers/password"
	redishandler "github.com/HerryABU/DBManager/internal/web/handlers/redis"
	"github.com/HerryABU/DBManager/internal/web/handlers/redisvalue"
	remotehandler "github.com/HerryABU/DBManager/internal/web/handlers/remote"
	"github.com/HerryABU/DBManager/internal/web/handlers/scan"
	sqlhandler "github.com/HerryABU/DBManager/internal/web/handlers/sql"
	"github.com/HerryABU/DBManager/internal/web/handlers/sqlrows"
	"github.com/HerryABU/DBManager/internal/web/handlers/tableddl"
)

//go:embed static/*
var staticFS embed.FS

// Server serves the WebUI and REST API.
type Server struct {
	cfg     *config.Config
	mgr     *connmgr.Manager
	handler http.Handler
}

// New builds the HTTP handler, loading the signing key from the local key file.
func New(cfg *config.Config, mgr *connmgr.Manager) (*Server, error) {
	key, err := os.ReadFile(cfg.KeyPath())
	if err != nil {
		key = []byte(cfg.MasterKey)
	}
	return NewWithKey(cfg, mgr, key)
}

// NewWithKey builds the HTTP handler with an explicit session signing key.
func NewWithKey(cfg *config.Config, mgr *connmgr.Manager, key []byte) (*Server, error) {
	s := &Server{cfg: cfg, mgr: mgr}
	mux := http.NewServeMux()
	deps := common.Deps{Cfg: cfg, Mgr: mgr}

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		common.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	authHandler := auth.Handler{Deps: deps, Key: key}
	authHandler.Register(mux)
	connections.Handler{Deps: deps}.Register(mux)
	sqlhandler.Handler{Deps: deps}.Register(mux)
	sqlrows.Handler{Deps: deps}.Register(mux)
	tableddl.Handler{Deps: deps}.Register(mux)
	redishandler.Handler{Deps: deps}.Register(mux)
	redisvalue.Handler{Deps: deps}.Register(mux)
	scan.Handler{Deps: deps}.Register(mux)
	remotehandler.Handler{Deps: deps}.Register(mux)
	discover.Handler{Deps: deps}.Register(mux)
	dbmanagehandler.Handler{Deps: deps}.Register(mux)
	passwordhandler.Handler{Deps: deps}.Register(mux)
	s.registerStatic(mux)
	protected := authHandler.Wrap(mux)

	base := cfg.BasePath
	if base == "/" || base == "" {
		s.handler = s.recoverMiddleware(protected)
	} else {
		prefix := strings.TrimRight(base, "/")
		s.handler = s.recoverMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == prefix {
				http.Redirect(w, r, prefix+"/", http.StatusMovedPermanently)
				return
			}
			if !strings.HasPrefix(r.URL.Path, prefix+"/") {
				http.NotFound(w, r)
				return
			}
			clone := r.Clone(r.Context())
			clone.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
			protected.ServeHTTP(w, clone)
		}))
	}
	return s, nil
}

func (s *Server) registerStatic(mux *http.ServeMux) {
	assets := http.FileServer(http.FS(staticFS))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			b, err := fs.ReadFile(staticFS, "static/index.html")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			page := strings.ReplaceAll(string(b), "__DBM_BASE__", s.cfg.BasePath)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(page))
			return
		}
		assets.ServeHTTP(w, r)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("http panic", "path", r.URL.Path, "panic", v)
				common.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error", fmt.Sprint(v))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// Handler exposes the composed HTTP handler (useful for tests).
func (s *Server) Handler() http.Handler { return s.handler }

// Addr returns the configured listening address.
func (s *Server) Addr() string { return s.cfg.Addr }

// Run starts the HTTP server and shuts down gracefully on context cancellation.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("WebUI listening", "addr", s.cfg.Addr, "base_path", s.cfg.BasePath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
