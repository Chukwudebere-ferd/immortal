package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// --- Sessions (only the sha256 of the cookie token is stored) ---

func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`insert into sessions (token_hash, user_id, expires_at) values ($1, $2, $3)`,
		tokenHash, userID, expiresAt)
	return err
}

func (s *Store) UserBySessionToken(ctx context.Context, tokenHash string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`select u.id, u.email, u.password_hash, u.email_verified_at, u.github_id, u.google_sub, u.created_at
		 from sessions s join users u on u.id = s.user_id
		 where s.token_hash = $1 and s.expires_at > now()`, tokenHash))
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `delete from sessions where token_hash = $1`, tokenHash)
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `delete from sessions where user_id = $1`, userID)
	return err
}

// --- One-time codes (signup email verification) ---

type OTPCode struct {
	ID        int64
	CodeHash  string
	Attempts  int
	ExpiresAt time.Time
	Used      bool
	CreatedAt time.Time
}

func (s *Store) CreateOTP(ctx context.Context, email, codeHash string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`insert into otp_codes (email, code_hash, expires_at) values ($1, $2, $3)`,
		email, codeHash, expiresAt)
	return err
}

// LatestOTP returns the most recently issued code for an email (used or not).
func (s *Store) LatestOTP(ctx context.Context, email string) (OTPCode, error) {
	var o OTPCode
	var used sql.NullTime
	err := s.db.QueryRowContext(ctx,
		`select id, code_hash, attempts, expires_at, used_at, created_at
		 from otp_codes where email = $1 order by id desc limit 1`, email).
		Scan(&o.ID, &o.CodeHash, &o.Attempts, &o.ExpiresAt, &used, &o.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return OTPCode{}, ErrNotFound
	}
	if err != nil {
		return OTPCode{}, err
	}
	o.Used = used.Valid
	return o, nil
}

func (s *Store) BumpOTPAttempts(ctx context.Context, id int64) (int, error) {
	var attempts int
	err := s.db.QueryRowContext(ctx,
		`update otp_codes set attempts = attempts + 1 where id = $1 returning attempts`, id).Scan(&attempts)
	return attempts, err
}

func (s *Store) InvalidateOTP(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx,
		`update otp_codes set used_at = coalesce(used_at, now()) where id = $1`, id)
	return err
}

// --- Password resets (single-use link tokens, hashed at rest) ---

func (s *Store) CreateReset(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`update password_resets set used_at = now() where user_id = $1 and used_at is null`, userID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`insert into password_resets (token_hash, user_id, expires_at) values ($1, $2, $3)`,
		tokenHash, userID, expiresAt)
	return err
}

// ResetOwner returns the reset row id and its user for a live token.
func (s *Store) ResetOwner(ctx context.Context, tokenHash string) (resetID, userID int64, err error) {
	err = s.db.QueryRowContext(ctx,
		`select id, user_id from password_resets
		 where token_hash = $1 and used_at is null and expires_at > now()`, tokenHash).
		Scan(&resetID, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrNotFound
	}
	return resetID, userID, err
}

func (s *Store) UseReset(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx,
		`update password_resets set used_at = now() where id = $1`, id)
	return err
}
