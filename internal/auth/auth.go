// Package auth implements sign-in: email+password, signup OTP verification,
// password reset, GitHub/Google OAuth, sessions, and the ADMIN_EMAIL admin gate.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"immortal/internal/store"
)

const (
	sessionCookie  = "immortal_session"
	stateCookie    = "immortal_oauth_state"
	sessionTTL     = 30 * 24 * time.Hour
	otpTTL         = 10 * time.Minute
	resetTTL       = 30 * time.Minute
	otpCooldown    = time.Minute
	otpMaxAttempts = 5
	minPasswordLen = 8
)

type Config struct {
	AdminEmail         string
	BaseURL            string
	ResendAPIKey       string
	ResendFrom         string
	GitHubClientID     string
	GitHubClientSecret string
	GoogleClientID     string
	GoogleClientSecret string
}

type Handler struct {
	store     *store.Store
	cfg       Config
	client    *http.Client
	resendURL string // field (not a const) so tests can point it at a local server
}

func New(s *store.Store, cfg Config) *Handler {
	return &Handler{
		store:     s,
		cfg:       cfg,
		client:    &http.Client{Timeout: 15 * time.Second},
		resendURL: "https://api.resend.com/emails",
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/login", h.handleLogin)
	mux.HandleFunc("POST /api/auth/otp/send", h.handleOTPSend)
	mux.HandleFunc("POST /api/auth/otp/verify", h.handleOTPVerify)
	mux.HandleFunc("POST /api/auth/forgot", h.handleForgot)
	mux.HandleFunc("POST /api/auth/reset", h.handleReset)
	mux.HandleFunc("POST /api/auth/logout", h.handleLogout)
	mux.HandleFunc("GET /api/auth/me", h.handleMe)
	mux.HandleFunc("GET /api/auth/github", h.handleGitHubStart)
	mux.HandleFunc("GET /api/auth/google", h.handleGoogleStart)
	mux.HandleFunc("GET /api/auth/github/callback", h.handleGitHubCallback)
	mux.HandleFunc("GET /api/auth/google/callback", h.handleGoogleCallback)
}

// --- Pure helpers (unit-tested) ---

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// IsAdmin reports whether email is the configured ADMIN_EMAIL. Empty admin
// config means nobody is admin (fail closed).
func IsAdmin(email, adminEmail string) bool {
	admin := NormalizeEmail(adminEmail)
	return admin != "" && NormalizeEmail(email) == admin
}

func validEmail(email string) bool {
	at := strings.LastIndex(email, "@")
	return at > 0 && strings.LastIndex(email, ".") > at+1 && !strings.ContainsAny(email, " \t\r\n")
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func hashOTP(email, code string) string {
	return hashToken(email + "\x00" + code)
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func generateOTPCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func cookieSecure(baseURL string) bool {
	return strings.HasPrefix(strings.ToLower(baseURL), "https://")
}

// --- Sessions ---

func (h *Handler) roleFor(email string) string {
	if IsAdmin(email, h.cfg.AdminEmail) {
		return "admin"
	}
	return "user"
}

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, user store.User) error {
	token, err := newToken()
	if err != nil {
		return err
	}
	if err := h.store.CreateSession(r.Context(), user.ID, hashToken(token), time.Now().Add(sessionTTL)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   cookieSecure(h.cfg.BaseURL),
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (h *Handler) currentUser(r *http.Request) (*store.User, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil, store.ErrNotFound
	}
	u, err := h.store.UserBySessionToken(r.Context(), hashToken(c.Value))
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   cookieSecure(h.cfg.BaseURL),
		SameSite: http.SameSiteLaxMode,
	})
}

// --- Page guards for the embedded static site ---

func (h *Handler) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.currentUser(r); err != nil {
			http.Redirect(w, r, "/auth/", http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := h.currentUser(r)
		if err != nil {
			http.Redirect(w, r, "/auth/", http.StatusFound)
			return
		}
		if h.roleFor(u.Email) != "admin" {
			http.Redirect(w, r, "/dashboard/", http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- JSON helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return false
	}
	return true
}

const errServer = "Something went wrong. Try again."
