package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrUsernameTaken = errors.New("username taken")
	ErrEmailTaken    = errors.New("email taken")
	ErrUserNotFound  = errors.New("user not found")
	ErrNoSession     = errors.New("no session")
)

type User struct {
	ID       int64
	Username string
	Email    string
}

func (s *Store) CreateUser(ctx context.Context, username, email, passwordHash string, now time.Time) (User, error) {
	var user User
	err := s.pool.QueryRow(ctx, `
INSERT INTO users (username, email, password_hash, created_at)
VALUES ($1, $2, $3, $4)
RETURNING id, username, email`, username, email, passwordHash, now).Scan(&user.ID, &user.Username, &user.Email)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch pgErr.ConstraintName {
			case "users_username_active":
				return User{}, ErrUsernameTaken
			case "users_email_active":
				return User{}, ErrEmailTaken
			}
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func (s *Store) UserByLogin(ctx context.Context, login string) (User, string, error) {
	var user User
	var passwordHash string
	err := s.pool.QueryRow(ctx, `
SELECT id, username, email, password_hash
FROM users
WHERE deleted_at IS NULL AND (lower(username) = lower($1) OR lower(email) = lower($1))`, login).
		Scan(&user.ID, &user.Username, &user.Email, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrUserNotFound
	}
	if err != nil {
		return User{}, "", fmt.Errorf("find user by login: %w", err)
	}
	return user, passwordHash, nil
}

func (s *Store) PasswordHash(ctx context.Context, userID int64) (string, error) {
	var passwordHash string
	err := s.pool.QueryRow(ctx, `
SELECT password_hash
FROM users
WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read password hash for user %d: %w", userID, err)
	}
	return passwordHash, nil
}

func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, userID int64, now, expiresAt time.Time) error {
	if _, err := s.pool.Exec(ctx, `
INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
VALUES ($1, $2, $3, $4)`, tokenHash, userID, now, expiresAt); err != nil {
		return fmt.Errorf("create session for user %d: %w", userID, err)
	}
	return nil
}

func (s *Store) SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	var user User
	err := s.pool.QueryRow(ctx, `
SELECT u.id, u.username, u.email
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > $2 AND u.deleted_at IS NULL`, tokenHash, now).
		Scan(&user.ID, &user.Username, &user.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, fmt.Errorf("read session user: %w", err)
	}
	return user, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Store) DeleteUser(ctx context.Context, userID int64, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin user delete: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	result, err := tx.Exec(ctx, `
UPDATE users SET password_hash = NULL, deleted_at = $2
WHERE id = $1 AND deleted_at IS NULL`, userID, now)
	if err != nil {
		return fmt.Errorf("delete user %d: %w", userID, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("delete user %d: no such user", userID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete sessions for user %d: %w", userID, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM favourites WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete favourites for user %d: %w", userID, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM seen_jobs WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete seen jobs for user %d: %w", userID, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM profiles WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete profile for user %d: %w", userID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit user delete: %w", err)
	}
	return nil
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error) {
	result, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return int(result.RowsAffected()), nil
}

func (s *Store) ReserveLoginAttempt(ctx context.Context, key string, now, since time.Time, limit int) (bool, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `
SELECT count(*)
FROM login_failures
WHERE login = $1 AND failed_at > $2`, key, since).Scan(&count); err != nil {
		return false, fmt.Errorf("count login attempts: %w", err)
	}
	if count >= limit {
		return false, nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin login attempt: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return false, fmt.Errorf("lock login attempts: %w", err)
	}
	if err := tx.QueryRow(ctx, `
SELECT count(*)
FROM login_failures
WHERE login = $1 AND failed_at > $2`, key, since).Scan(&count); err != nil {
		return false, fmt.Errorf("count login attempts: %w", err)
	}
	if count >= limit {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO login_failures (login, failed_at)
VALUES ($1, $2)`, key, now); err != nil {
		return false, fmt.Errorf("record login attempt: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit login attempt: %w", err)
	}
	return true, nil
}

func (s *Store) RecordedLoginAttempts(ctx context.Context, limit int) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM login_failures LIMIT $1) recorded`, limit).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count recorded login attempts: %w", err)
	}
	return count, nil
}

func (s *Store) ClearLoginFailures(ctx context.Context, key string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM login_failures WHERE login = $1`, key); err != nil {
		return fmt.Errorf("clear login failures: %w", err)
	}
	return nil
}

func (s *Store) DeleteOldLoginFailures(ctx context.Context, before time.Time) (int, error) {
	result, err := s.pool.Exec(ctx, `DELETE FROM login_failures WHERE failed_at <= $1`, before)
	if err != nil {
		return 0, fmt.Errorf("delete old login failures: %w", err)
	}
	return int(result.RowsAffected()), nil
}
