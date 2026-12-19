// Package store is the Postgres persistence layer (database/sql + pgx stdlib driver).
package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var ErrNotFound = errors.New("store: not found")

type User struct {
	ID            int64
	Email         string
	PasswordHash  string // empty when the account only signs in via GitHub/Google
	EmailVerified bool
	GitHubID      string
	GoogleSub     string
	CreatedAt     time.Time
}

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store { return &Store{db: db} }

// Open connects to Postgres and verifies reachability.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

const userCols = `id, email, password_hash, email_verified_at, github_id, google_sub, created_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(sc scanner) (User, error) {
	var u User
	var pw, gh, gs sql.NullString
	var verified sql.NullTime
	err := sc.Scan(&u.ID, &u.Email, &pw, &verified, &gh, &gs, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.PasswordHash = pw.String
	u.EmailVerified = verified.Valid
	u.GitHubID = gh.String
	u.GoogleSub = gs.String
	return u, nil
}

func (s *Store) userBy(ctx context.Context, query string, arg any) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, query, arg))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return s.userBy(ctx, `select `+userCols+` from users where email = $1`, email)
}

func (s *Store) GetUserByGitHubID(ctx context.Context, githubID string) (User, error) {
	return s.userBy(ctx, `select `+userCols+` from users where github_id = $1`, githubID)
}

func (s *Store) GetUserByGoogleSub(ctx context.Context, sub string) (User, error) {
	return s.userBy(ctx, `select `+userCols+` from users where google_sub = $1`, sub)
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`insert into users (email, password_hash) values ($1, $2) returning `+userCols,
		email, passwordHash))
}

// CreateOAuthUser creates an already-verified account from a provider identity.
func (s *Store) CreateOAuthUser(ctx context.Context, email, githubID, googleSub string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`insert into users (email, email_verified_at, github_id, google_sub)
		 values ($1, now(), $2, $3) returning `+userCols,
		email, nullIfEmpty(githubID), nullIfEmpty(googleSub)))
}

func nullIfEmpty(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func (s *Store) MarkEmailVerifiedByEmail(ctx context.Context, email string) error {
	_, err := s.db.ExecContext(ctx,
		`update users set email_verified_at = coalesce(email_verified_at, now()) where email = $1`, email)
	return err
}

func (s *Store) MarkEmailVerifiedByID(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx,
		`update users set email_verified_at = coalesce(email_verified_at, now()) where id = $1`, userID)
	return err
}

func (s *Store) SetPasswordHash(ctx context.Context, userID int64, hash string) error {
	_, err := s.db.ExecContext(ctx, `update users set password_hash = $1 where id = $2`, hash, userID)
	return err
}

func (s *Store) LinkGitHub(ctx context.Context, userID int64, githubID string) error {
	_, err := s.db.ExecContext(ctx, `update users set github_id = $1 where id = $2`, githubID, userID)
	return err
}

func (s *Store) LinkGoogle(ctx context.Context, userID int64, sub string) error {
	_, err := s.db.ExecContext(ctx, `update users set google_sub = $1 where id = $2`, sub, userID)
	return err
}
