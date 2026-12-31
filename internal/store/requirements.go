package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/requirements"
)

type UnreadAd struct {
	ContentHash string
	Company     string
	Title       string
	Description string
}

func (s *Store) UnreadAds(ctx context.Context, perCompany int) ([]UnreadAd, error) {
	rows, err := s.pool.Query(ctx, `
SELECT content_hash, company, title, description
FROM (
    SELECT unread.*, row_number() OVER (PARTITION BY company_id ORDER BY id) AS position
    FROM (
        SELECT DISTINCT ON (j.content_hash)
               j.content_hash, j.id, j.company_id, c.name AS company, j.title, j.description
        FROM jobs j
        JOIN companies c ON c.id = j.company_id
        WHERE j.closed_at IS NULL
          AND NOT j.open_application
          AND j.description <> ''
          AND c.inactive_at IS NULL
          AND EXISTS (
              SELECT 1
              FROM job_locations jl
              JOIN locations l ON l.id = jl.location_id
              WHERE jl.job_id = j.id
                AND l.inactive_at IS NULL
                AND l.lat IS NOT NULL
                AND l.lon IS NOT NULL
          )
          AND NOT EXISTS (
              SELECT 1
              FROM job_requirements r
              WHERE r.content_hash = j.content_hash
                AND r.employment_type IS NOT NULL
          )
        ORDER BY j.content_hash, j.id
    ) unread
) ranked
WHERE position <= $1
ORDER BY content_hash`, perCompany)
	if err != nil {
		return nil, fmt.Errorf("list unread ads: %w", err)
	}
	defer rows.Close()

	var ads []UnreadAd
	for rows.Next() {
		var ad UnreadAd
		if err := rows.Scan(&ad.ContentHash, &ad.Company, &ad.Title, &ad.Description); err != nil {
			return nil, fmt.Errorf("read unread ad: %w", err)
		}
		ads = append(ads, ad)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list unread ads: %w", err)
	}
	return ads, nil
}

func scanJobRequirements(field, level *string, mustHaveJSON string, niceToHave []string) (*requirements.Requirements, error) {
	if field == nil || level == nil {
		return nil, nil
	}
	var mustHave [][]string
	if mustHaveJSON != "" {
		if err := json.Unmarshal([]byte(mustHaveJSON), &mustHave); err != nil {
			return nil, fmt.Errorf("decode must-have skills for job field %s: %w", *field, err)
		}
	}
	if mustHave == nil {
		mustHave = [][]string{}
	}
	if niceToHave == nil {
		niceToHave = []string{}
	}
	return &requirements.Requirements{
		Field:      *field,
		Level:      *level,
		MustHave:   mustHave,
		NiceToHave: niceToHave,
	}, nil
}

func (s *Store) SaveRequirements(ctx context.Context, contentHash string, found requirements.Requirements, at time.Time) error {
	if _, err := s.pool.Exec(ctx, `
INSERT INTO job_requirements (content_hash, field, level, must_have, nice_to_have, employment_type, outsourced, read_at)
VALUES ($1, $2, $3, COALESCE($4::jsonb, '[]'), COALESCE($5::text[], '{}'), $6, $7, $8)
ON CONFLICT (content_hash) DO UPDATE
SET field = EXCLUDED.field,
    level = EXCLUDED.level,
    must_have = EXCLUDED.must_have,
    nice_to_have = EXCLUDED.nice_to_have,
    employment_type = EXCLUDED.employment_type,
    outsourced = EXCLUDED.outsourced,
    read_at = EXCLUDED.read_at`, contentHash, found.Field, found.Level, found.MustHave, found.NiceToHave, found.EmploymentType, found.Outsourced, at); err != nil {
		return fmt.Errorf("save requirements for %s: %w", contentHash, err)
	}
	return nil
}
