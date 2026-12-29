package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrCompanyNotFound = errors.New("company not found")

type FavouriteCompany struct {
	ID                 int64
	Name               string
	Source             string
	Inactive           bool
	CareersURL         *string
	HasFeed            bool
	CareersUnreachable bool
	CareersIsWebsite   bool
}

func (s *Store) AddFavourite(ctx context.Context, userID, companyID int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO favourites (user_id, company_id, created_at)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING`, userID, companyID, now)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrCompanyNotFound
		}
		return fmt.Errorf("add favourite %d for user %d: %w", companyID, userID, err)
	}
	return nil
}

func (s *Store) RemoveFavourite(ctx context.Context, userID, companyID int64) error {
	if _, err := s.pool.Exec(ctx, `
DELETE FROM favourites
WHERE user_id = $1 AND company_id = $2`, userID, companyID); err != nil {
		return fmt.Errorf("remove favourite %d for user %d: %w", companyID, userID, err)
	}
	return nil
}

func (s *Store) Favourites(ctx context.Context, userID int64) ([]FavouriteCompany, []MapJob, error) {
	companies, err := s.favouriteCompanies(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	jobs, err := s.favouriteJobs(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	return companies, jobs, nil
}

func (s *Store) favouriteCompanies(ctx context.Context, userID int64) ([]FavouriteCompany, error) {
	rows, err := s.pool.Query(ctx, `
SELECT c.id, c.name, c.source, c.inactive_at IS NOT NULL, c.careers_url,
       c.job_feed_url IS NOT NULL,
       c.careers_unreachable_at IS NOT NULL, COALESCE(c.careers_source = 'website', false)
FROM favourites f
JOIN companies c ON c.id = f.company_id
WHERE f.user_id = $1
ORDER BY f.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list favourite companies for user %d: %w", userID, err)
	}
	defer rows.Close()

	var companies []FavouriteCompany
	for rows.Next() {
		var company FavouriteCompany
		if err := rows.Scan(
			&company.ID,
			&company.Name,
			&company.Source,
			&company.Inactive,
			&company.CareersURL,
			&company.HasFeed,
			&company.CareersUnreachable,
			&company.CareersIsWebsite,
		); err != nil {
			return nil, fmt.Errorf("read favourite company: %w", err)
		}
		companies = append(companies, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list favourite companies for user %d: %w", userID, err)
	}
	return companies, nil
}

func (s *Store) favouriteJobs(ctx context.Context, userID int64) ([]MapJob, error) {
	rows, err := s.pool.Query(ctx, `
SELECT j.company_id, j.id, j.title, j.url, j.remote, j.open_application, j.first_seen_at,
       r.field, r.level, COALESCE(r.must_have::text, '[]'), COALESCE(r.nice_to_have, '{}')
FROM jobs j
JOIN favourites f ON f.company_id = j.company_id AND f.user_id = $1
JOIN companies c ON c.id = j.company_id
LEFT JOIN job_requirements r ON r.content_hash = j.content_hash AND r.field <> 'unclear' AND NOT j.open_application
WHERE j.closed_at IS NULL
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
ORDER BY j.open_application, j.first_seen_at DESC, j.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list favourite jobs for user %d: %w", userID, err)
	}
	defer rows.Close()

	var jobs []MapJob
	for rows.Next() {
		var job MapJob
		var reqField, reqLevel *string
		var reqMustHave string
		var reqNiceToHave []string
		if err := rows.Scan(
			&job.CompanyID,
			&job.ID,
			&job.Title,
			&job.URL,
			&job.Remote,
			&job.OpenApplication,
			&job.FirstSeenAt,
			&reqField,
			&reqLevel,
			&reqMustHave,
			&reqNiceToHave,
		); err != nil {
			return nil, fmt.Errorf("read favourite job: %w", err)
		}
		found, err := scanJobRequirements(reqField, reqLevel, reqMustHave, reqNiceToHave)
		if err != nil {
			return nil, err
		}
		job.Requirements = found
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list favourite jobs for user %d: %w", userID, err)
	}
	return jobs, nil
}
