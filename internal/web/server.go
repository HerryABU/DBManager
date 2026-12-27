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
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/config"
	"github.com/HerryABU/DBManager/internal/core/connmgr"
	"github.com/HerryABU/DBManager/internal/core/model"
)

//go:embed static/*
var staticFS embed.FS

// Server serves the WebUI and REST API.
type Server struct {
	cfg     *config.Config
	mgr     *connmgr.Manager
	handler http.Handler
}

// New builds the HTTP handler with routes rooted at cfg.BasePath.
func New(cfg *config.Config, mgr *connmgr.Manager) (*Server, error) {
	s := &Server{cfg: cfg, mgr: mgr}
	mux := http.NewServeMux()
	s.registerRoutes(mux)

	assets := http.FileServer(http.FS(staticFS))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			b, err := fs.ReadFile(staticFS, "static/index.html")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			page := strings.ReplaceAll(string(b), "__DBM_BASE__", cfg.BasePath)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(page))
			return
		}
		assets.ServeHTTP(w, r)
	})

	base := cfg.BasePath
	if base == "/" || base == "" {
		s.handler = s.recoverMiddleware(mux)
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
			mux.ServeHTTP(w, clone)
		}))
	}
	return s, nil
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("http panic", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal_error", "internal server error", fmt.Sprint(v))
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = encodeJSON(w, v)
}

func writeError(w http.ResponseWriter, status int, code, message, detail string) {
	writeJSON(w, status, model.APIError{Code: code, Message: message, Detail: detail})
}

func badRequest(w http.ResponseWriter, err error) {
	writeError(w, http.StatusBadRequest, "bad_request", err.Error(), "")
}

func notFound(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusNotFound, "not_found", msg, "")
}
