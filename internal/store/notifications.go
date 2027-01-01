package store

import (
	"context"
	"fmt"
	"time"
)

type Notification struct {
	JobID       int64
	Title       string
	URL         string
	CompanyName string
	Source      string
	LocationID  int64
	FirstSeenAt time.Time
	Seen        bool
}

func (s *Store) Notifications(ctx context.Context, userID int64, since time.Time) ([]Notification, error) {
	rows, err := s.pool.Query(ctx, `
WITH shown AS (
    SELECT j.id, j.title, j.url, c.name, c.source, l.id AS location_id, l.kind,
           min(j.first_seen_at) OVER copies AS first_seen_at,
           bool_or(s.job_id IS NOT NULL) OVER copies AS seen
    FROM jobs j
    JOIN companies c ON c.id = j.company_id
    JOIN job_locations jl ON jl.job_id = j.id
    JOIN locations l ON l.id = jl.location_id
    LEFT JOIN seen_jobs s ON s.job_id = j.id AND s.user_id = $1
    WHERE j.closed_at IS NULL
      AND NOT j.open_application
      AND c.inactive_at IS NULL
      AND l.inactive_at IS NULL
      AND l.lat IS NOT NULL
      AND l.lon IS NOT NULL
    WINDOW copies AS (PARTITION BY j.url)
)
SELECT DISTINCT ON (url) id, title, url, name, source, location_id, first_seen_at, seen
FROM shown
WHERE first_seen_at > $2
ORDER BY url, source = 'members' DESC, id, kind = 'head_office' DESC, location_id`, userID, since)
	if err != nil {
		return nil, fmt.Errorf("list notifications for user %d: %w", userID, err)
	}
	defer rows.Close()

	var notifications []Notification
	for rows.Next() {
		var notification Notification
		if err := rows.Scan(
			&notification.JobID,
			&notification.Title,
			&notification.URL,
			&notification.CompanyName,
			&notification.Source,
			&notification.LocationID,
			&notification.FirstSeenAt,
			&notification.Seen,
		); err != nil {
			return nil, fmt.Errorf("read notification: %w", err)
		}
		notifications = append(notifications, notification)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notifications for user %d: %w", userID, err)
	}
	return notifications, nil
}

func (s *Store) MarkJobsSeen(ctx context.Context, userID int64, jobIDs []int64, now time.Time) error {
	if _, err := s.pool.Exec(ctx, `
INSERT INTO seen_jobs (user_id, job_id, seen_at)
SELECT $1, id, $3 FROM jobs WHERE id = ANY($2)
ON CONFLICT DO NOTHING`, userID, jobIDs, now); err != nil {
		return fmt.Errorf("mark jobs seen for user %d: %w", userID, err)
	}
	return nil
}
