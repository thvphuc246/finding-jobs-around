package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type Profile struct {
	Field  string
	Level  string
	Skills []string
}

func (s *Store) Profile(ctx context.Context, userID int64) (*Profile, error) {
	var profile Profile
	err := s.pool.QueryRow(ctx, `
SELECT field, level, skills
FROM profiles
WHERE user_id = $1`, userID).Scan(&profile.Field, &profile.Level, &profile.Skills)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read profile for user %d: %w", userID, err)
	}
	if profile.Skills == nil {
		profile.Skills = []string{}
	}
	return &profile, nil
}

func (s *Store) SaveProfile(ctx context.Context, userID int64, profile Profile, at time.Time) error {
	if _, err := s.pool.Exec(ctx, `
INSERT INTO profiles (user_id, field, level, skills, updated_at)
VALUES ($1, $2, $3, COALESCE($4::text[], '{}'), $5)
ON CONFLICT (user_id) DO UPDATE
SET field = EXCLUDED.field,
    level = EXCLUDED.level,
    skills = EXCLUDED.skills,
    updated_at = EXCLUDED.updated_at`, userID, profile.Field, profile.Level, profile.Skills, at); err != nil {
		return fmt.Errorf("save profile for user %d: %w", userID, err)
	}
	return nil
}

func (s *Store) DeleteProfile(ctx context.Context, userID int64) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM profiles WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete profile for user %d: %w", userID, err)
	}
	return nil
}
