// Immortal server: serves the embedded web/ assets and the auth API.
// Run: go run .   (configuration comes from env vars or a local .env file)
package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"immortal/internal/auth"
	"immortal/internal/store"
)

//go:embed all:web
var webFS embed.FS

//go:embed migrations/0001_auth.sql
var authMigration string

// splitStatements splits SQL on ";" outside of -- comments, /* */ comments,
// and single-quoted strings (a naive Split breaks on comment text like
// "-- sha256(code); never stored").
// shortcut: dollar-quoted ($$...$$) bodies are not understood — avoid them in migrations.
func splitStatements(sql string) []string {
	var stmts []string
	var b strings.Builder
	inComment, inBlock, inString := false, false, false
	runes := []rune(sql)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		if inComment {
			b.WriteRune(c)
			if c == '\n' {
				inComment = false
			}
			continue
		}
		if inBlock {
			b.WriteRune(c)
			if c == '*' && i+1 < len(runes) && runes[i+1] == '/' {
				b.WriteRune('/')
				i++
				inBlock = false
			}
			continue
		}
		if inString {
			b.WriteRune(c)
			if c == '\'' {
				if i+1 < len(runes) && runes[i+1] == '\'' {
					b.WriteRune('\'')
					i++
				} else {
					inString = false
				}
			}
			continue
		}
		switch {
		case c == '-' && i+1 < len(runes) && runes[i+1] == '-':
			inComment = true
			b.WriteRune(c)
		case c == '/' && i+1 < len(runes) && runes[i+1] == '*':
			inBlock = true
			b.WriteRune(c)
		case c == '\'':
			inString = true
			b.WriteRune(c)
		case c == ';':
			stmts = append(stmts, b.String())
			b.Reset()
		default:
			b.WriteRune(c)
		}
	}
	if strings.TrimSpace(b.String()) != "" {
		stmts = append(stmts, b.String())
	}
	return stmts
}

// applyMigrations runs the embedded SQL on startup. The file is idempotent
// (create ... if not exists), so re-running on every boot is a no-op after the first.
// Statements are split because the pgx stdlib driver rejects multi-statement Exec.
func applyMigrations(ctx context.Context, db *sql.DB) error {
	for _, chunk := range splitStatements(authMigration) {
		var kept []string
		for _, line := range strings.Split(chunk, "\n") {
			if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "--") {
				kept = append(kept, line)
			}
		}
		stmt := strings.TrimSpace(strings.Join(kept, "\n"))
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// loadDotEnv reads KEY=VALUE lines from path into the process environment.
// Real environment variables always win; values in .env are never logged.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		if k == "" {
			continue
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func main() {
	loadDotEnv(".env")

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		slog.Error("DATABASE_URL is required — copy .env.example to .env and fill it in")
		os.Exit(1)
	}
	cfg := auth.Config{
		AdminEmail:         os.Getenv("ADMIN_EMAIL"),
		BaseURL:            strings.TrimRight(envOr("BASE_URL", "http://127.0.0.1:8080"), "/"),
		ResendAPIKey:       os.Getenv("RESEND_API_KEY"),
		ResendFrom:         os.Getenv("RESEND_FROM"),
		GitHubClientID:     os.Getenv("GITHUB_CLIENT_ID"),
		GitHubClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
	}
	if auth.NormalizeEmail(cfg.AdminEmail) == "" {
		slog.Warn("ADMIN_EMAIL not set — no account will have admin access")
	}

	ctx := context.Background()
	db, err := store.Open(ctx, dsn)
	if err != nil {
		slog.Error("connect database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := applyMigrations(ctx, db); err != nil {
		slog.Error("apply migration 0001_auth.sql", "err", err)
		os.Exit(1)
	}
	slog.Info("migration applied", "file", "0001_auth.sql")

	h := auth.New(store.New(db), cfg)
	mux := http.NewServeMux()
	h.Register(mux)

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		slog.Error("embed web assets", "err", err)
		os.Exit(1)
	}
	files := http.FileServer(http.FS(sub))
	mux.Handle("/dashboard/", h.RequireSession(files))
	mux.Handle("/admin/", h.RequireAdmin(files))
	mux.Handle("/", files)

	port := envOr("PORT", "8080")
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stopCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		slog.Info("Immortal listening",
			"port", port,
			"baseURL", cfg.BaseURL,
			"adminConfigured", auth.NormalizeEmail(cfg.AdminEmail) != "",
			"mailConfigured", cfg.ResendAPIKey != "" && cfg.ResendFrom != "",
			"githubConfigured", cfg.GitHubClientID != "" && cfg.GitHubClientSecret != "",
			"googleConfigured", cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "")
		err := srv.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case err := <-errCh:
		if err != nil {
			slog.Error("server", "err", err)
			os.Exit(1)
		}
	case <-stopCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}
}
