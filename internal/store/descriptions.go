package store

import (
	"context"
	"fmt"
)

type UndescribedJob struct {
	ID  int64
	URL string
}

func (s *Store) UndescribedJobs(ctx context.Context, feedKind string) ([]UndescribedJob, error) {
	rows, err := s.pool.Query(ctx, `
SELECT j.id, j.url
FROM jobs j
JOIN companies c ON c.id = j.company_id
WHERE j.closed_at IS NULL
  AND NOT j.open_application
  AND j.description = ''
  AND c.inactive_at IS NULL
  AND c.job_feed_kind = $1
  AND EXISTS (
      SELECT 1
      FROM job_locations jl
      JOIN locations l ON l.id = jl.location_id
      WHERE jl.job_id = j.id
        AND l.inactive_at IS NULL
        AND l.lat IS NOT NULL
        AND l.lon IS NOT NULL
  )
ORDER BY j.id`, feedKind)
	if err != nil {
		return nil, fmt.Errorf("list undescribed jobs: %w", err)
	}
	defer rows.Close()

	var jobs []UndescribedJob
	for rows.Next() {
		var job UndescribedJob
		if err := rows.Scan(&job.ID, &job.URL); err != nil {
			return nil, fmt.Errorf("read undescribed job: %w", err)
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list undescribed jobs: %w", err)
	}
	return jobs, nil
}

func (s *Store) SaveDescription(ctx context.Context, jobID int64, description string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE jobs SET description = $2 WHERE id = $1`, jobID, description); err != nil {
		return fmt.Errorf("save description for job %d: %w", jobID, err)
	}
	return nil
}
