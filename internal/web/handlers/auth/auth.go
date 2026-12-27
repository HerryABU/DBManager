// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/web/handlers/common"
)

const cookieName = "dbm_session"
const sessionTTL = 12 * time.Hour

// Handler provides optional session-based login and request protection.
type Handler struct {
	common.Deps
	Key []byte
}

// Register mounts authentication routes on mux.
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/login", h.login)
	mux.HandleFunc("POST /api/logout", h.logout)
	mux.HandleFunc("GET /api/me", h.me)
}

// Wrap enforces authentication when auth_user is configured; otherwise it is a no-op.
func (h Handler) Wrap(next http.Handler) http.Handler {
	if h.Cfg.AuthUser == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/api/login" || p == "/api/me" || p == "/" || p == "/index.html" || strings.HasPrefix(p, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		if !h.validSession(r) {
			common.WriteError(w, http.StatusUnauthorized, "unauthorized", "login required", "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := common.DecodeJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	okUser := hmac.Equal([]byte(req.Username), []byte(h.Cfg.AuthUser))
	okPass := hmac.Equal([]byte(req.Password), []byte(h.Cfg.AuthPassword))
	if !okUser || !okPass {
		common.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password", "")
		return
	}
	token := h.signToken(h.Cfg.AuthUser, time.Now().Add(sessionTTL))
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: h.cookiePath(),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds()),
	})
	common.WriteJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (h Handler) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: h.cookiePath(),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
	common.WriteJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (h Handler) me(w http.ResponseWriter, r *http.Request) {
	common.WriteJSON(w, http.StatusOK, map[string]any{
		"auth_required": h.Cfg.AuthUser != "",
		"authenticated": h.Cfg.AuthUser == "" || h.validSession(r),
	})
}

func (h Handler) cookiePath() string {
	p := strings.TrimRight(h.Cfg.BasePath, "/")
	if p == "" {
		return "/"
	}
	return p + "/"
}

func (h Handler) signToken(user string, exp time.Time) string {
	payload := user + "|" + strconv.FormatInt(exp.Unix(), 10)
	mac := hmac.New(sha256.New, h.Key)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." +
		base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (h Handler) validSession(r *http.Request) bool {
	if h.Cfg.AuthUser == "" {
		return true
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, h.Key)
	_, _ = mac.Write(payload)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return false
	}
	fields := strings.Split(string(payload), "|")
	if len(fields) != 2 || fields[0] != h.Cfg.AuthUser {
		return false
	}
	exp, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return true
}
