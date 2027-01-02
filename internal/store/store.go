package store

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thvphuc246/finding-jobs-around/internal/careers"
	"github.com/thvphuc246/finding-jobs-around/internal/geocode"
	"github.com/thvphuc246/finding-jobs-around/internal/jobs"
	"github.com/thvphuc246/finding-jobs-around/internal/members"
	"github.com/thvphuc246/finding-jobs-around/internal/thehub"
)

//go:embed schema.sql
var schema string

type Store struct {
	pool *pgxpool.Pool
}

type PendingLocation struct {
	ID         int64
	Street     string
	PostalCode string
	City       string
}

type PendingCareers struct {
	ID         int64
	WebsiteURL string
}

type PendingFeed struct {
	ID         int64
	CareersURL string
}

type FeedCompany struct {
	ID      int64
	FeedURL string
	Kind    string
}

type HubCompany struct {
	ID  int64
	Key string
}

type JobStats struct {
	Open   int
	Opened int
	Closed int
}

var ErrNotRecheckable = errors.New("company cannot be rechecked")

func IsRejectedData(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "54")
}

type CooldownError struct {
	RetryAt time.Time
}

func (e *CooldownError) Error() string {
	return fmt.Sprintf("company can be rechecked after %s", e.RetryAt.Format(time.RFC3339))
}

func (p PendingLocation) AddressKey() string {
	return p.Street + ", " + p.PostalCode + " " + p.City
}

func Connect(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) InitSchema(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, schema); err != nil {
		return fmt.Errorf("initialise schema: %w", err)
	}
	return nil
}

func (s *Store) SaveMembers(ctx context.Context, companies []members.Company, now time.Time) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin member save: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	companyIDs := make([]int64, 0, len(companies))
	locationIDs := make([]int64, 0, len(companies))

	for _, company := range companies {
		companyIDs = append(companyIDs, company.ID)
		if _, err := tx.Exec(ctx, `
INSERT INTO companies (id, name, website_url, updated_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (id) DO UPDATE
SET name = EXCLUDED.name,
    website_url = EXCLUDED.website_url,
    updated_at = EXCLUDED.updated_at,
    inactive_at = companies.closed_at`,
			company.ID, company.Name, company.WebsiteURL, now); err != nil {
			return 0, fmt.Errorf("save company %d: %w", company.ID, err)
		}

		for _, location := range company.Locations {
			locationIDs = append(locationIDs, location.ID)
			if _, err := tx.Exec(ctx, `
INSERT INTO locations (id, company_id, kind, street, postal_code, city, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE
SET company_id = EXCLUDED.company_id,
    kind = EXCLUDED.kind,
    street = EXCLUDED.street,
    postal_code = EXCLUDED.postal_code,
    city = EXCLUDED.city,
    updated_at = EXCLUDED.updated_at,
    inactive_at = (SELECT closed_at FROM companies WHERE id = EXCLUDED.company_id)`,
				location.ID, company.ID, location.Kind, location.Street, location.PostalCode, location.City, now); err != nil {
				return 0, fmt.Errorf("save location %d: %w", location.ID, err)
			}
		}
	}

	companyResult, err := tx.Exec(ctx, `
UPDATE companies SET inactive_at = $1
WHERE inactive_at IS NULL AND source = 'members' AND id <> ALL($2)`, now, companyIDs)
	if err != nil {
		return 0, fmt.Errorf("deactivate companies: %w", err)
	}
	locationResult, err := tx.Exec(ctx, `
UPDATE locations SET inactive_at = $1
WHERE inactive_at IS NULL
  AND company_id IN (SELECT id FROM companies WHERE source = 'members')
  AND id <> ALL($2)`, now, locationIDs)
	if err != nil {
		return 0, fmt.Errorf("deactivate locations: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit member save: %w", err)
	}
	return int(companyResult.RowsAffected() + locationResult.RowsAffected()), nil
}

func (s *Store) SaveHub(ctx context.Context, companies []thehub.Company, now time.Time) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin thehub save: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	keys := make([]string, 0, len(companies))
	locationIDs := make([]int64, 0, len(companies))

	for _, company := range companies {
		keys = append(keys, company.Key)
		var id int64
		if err := tx.QueryRow(ctx, `
INSERT INTO companies (id, source, source_key, name, website_url, updated_at)
VALUES (nextval('thehub_ids'), 'thehub', $1, $2, NULLIF($3, ''), $4)
ON CONFLICT (source, source_key) DO UPDATE
SET name = EXCLUDED.name,
    website_url = EXCLUDED.website_url,
    updated_at = EXCLUDED.updated_at,
    inactive_at = companies.closed_at
RETURNING id`,
			company.Key, company.Name, company.WebsiteURL, now).Scan(&id); err != nil {
			return 0, fmt.Errorf("save thehub company %s: %w", company.Key, err)
		}
		locationIDs = append(locationIDs, id)

		if _, err := tx.Exec(ctx, `
INSERT INTO locations (id, company_id, kind, street, postal_code, city, lat, lon, approximate, updated_at)
VALUES ($1, $1, 'head_office', '', '', '', $2, $3, false, $4)
ON CONFLICT (id) DO UPDATE
SET lat = EXCLUDED.lat,
    lon = EXCLUDED.lon,
    updated_at = EXCLUDED.updated_at,
    inactive_at = (SELECT closed_at FROM companies WHERE id = EXCLUDED.company_id)`,
			id, company.Lat, company.Lon, now); err != nil {
			return 0, fmt.Errorf("save thehub location %d: %w", id, err)
		}
	}

	companyResult, err := tx.Exec(ctx, `
UPDATE companies SET inactive_at = $1
WHERE inactive_at IS NULL AND source = 'thehub' AND source_key <> ALL($2)`, now, keys)
	if err != nil {
		return 0, fmt.Errorf("deactivate thehub companies: %w", err)
	}
	locationResult, err := tx.Exec(ctx, `
UPDATE locations SET inactive_at = $1
WHERE inactive_at IS NULL
  AND company_id IN (SELECT id FROM companies WHERE source = 'thehub')
  AND id <> ALL($2)`, now, locationIDs)
	if err != nil {
		return 0, fmt.Errorf("deactivate thehub locations: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit thehub save: %w", err)
	}
	return int(companyResult.RowsAffected() + locationResult.RowsAffected()), nil
}

func (s *Store) ApplyClosures(ctx context.Context, closedOn map[string]time.Time, now time.Time) (newlyClosed int, unknownKeys []string, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, nil, fmt.Errorf("begin closure apply: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	keys := make([]string, 0, len(closedOn))
	for key := range closedOn {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	times := make([]time.Time, 0, len(keys))
	for _, key := range keys {
		times = append(times, closedOn[key])
	}

	if _, err := tx.Exec(ctx, `
UPDATE companies
SET closed_at = NULL
WHERE closed_at IS NOT NULL
  AND (CASE WHEN source = 'thehub' THEN 'thehub:' || source_key ELSE id::text END) <> ALL($1::text[])`, keys); err != nil {
		return 0, nil, fmt.Errorf("reopen companies outside closures: %w", err)
	}

	rows, err := tx.Query(ctx, `
WITH matched AS (
    SELECT c.id,
           CASE WHEN c.source = 'thehub' THEN 'thehub:' || c.source_key ELSE c.id::text END AS key,
           c.closed_at IS NULL AS newly_closed,
           v.closed_on
    FROM companies c
    JOIN unnest($1::text[], $2::timestamptz[]) AS v(key, closed_on)
      ON (CASE WHEN c.source = 'thehub' THEN 'thehub:' || c.source_key ELSE c.id::text END) = v.key
),
updated AS (
    UPDATE companies c
    SET closed_at = matched.closed_on,
        inactive_at = COALESCE(c.inactive_at, matched.closed_on)
    FROM matched
    WHERE c.id = matched.id
    RETURNING c.id
)
SELECT matched.key, matched.newly_closed
FROM updated
JOIN matched ON matched.id = updated.id`, keys, times)
	if err != nil {
		return 0, nil, fmt.Errorf("apply closures: %w", err)
	}
	defer rows.Close()

	matched := make(map[string]bool, len(keys))
	for rows.Next() {
		var key string
		var newly bool
		if err := rows.Scan(&key, &newly); err != nil {
			return 0, nil, fmt.Errorf("read applied closure: %w", err)
		}
		matched[key] = true
		if newly {
			newlyClosed++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("apply closures: %w", err)
	}
	rows.Close()

	for _, key := range keys {
		if !matched[key] {
			unknownKeys = append(unknownKeys, key)
		}
	}

	if _, err := tx.Exec(ctx, `
UPDATE locations l
SET inactive_at = COALESCE(l.inactive_at, c.closed_at)
FROM companies c
WHERE l.company_id = c.id AND c.closed_at IS NOT NULL`); err != nil {
		return 0, nil, fmt.Errorf("deactivate locations of closed companies: %w", err)
	}

	if _, err := tx.Exec(ctx, `
UPDATE jobs j
SET closed_at = $1
FROM companies c
WHERE j.company_id = c.id AND c.closed_at IS NOT NULL AND j.closed_at IS NULL`, now); err != nil {
		return 0, nil, fmt.Errorf("close jobs of closed companies: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, nil, fmt.Errorf("commit closure apply: %w", err)
	}
	return newlyClosed, unknownKeys, nil
}

func (s *Store) CompanyKeys(ctx context.Context) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, CASE WHEN source = 'thehub' THEN 'thehub:' || source_key ELSE id::text END
FROM companies
WHERE inactive_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("list company keys: %w", err)
	}
	defer rows.Close()

	keys := make(map[string]int64)
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, fmt.Errorf("read company key: %w", err)
		}
		keys[key] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list company keys: %w", err)
	}
	return keys, nil
}

func (s *Store) PendingGeocode(ctx context.Context) ([]PendingLocation, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, street, postal_code, city
FROM locations
WHERE inactive_at IS NULL
  AND company_id IN (SELECT id FROM companies WHERE source = 'members')
  AND geocoded_address IS DISTINCT FROM street || ', ' || postal_code || ' ' || city
ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list pending locations: %w", err)
	}
	defer rows.Close()

	var pending []PendingLocation
	for rows.Next() {
		var location PendingLocation
		if err := rows.Scan(&location.ID, &location.Street, &location.PostalCode, &location.City); err != nil {
			return nil, fmt.Errorf("read pending location: %w", err)
		}
		pending = append(pending, location)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending locations: %w", err)
	}
	return pending, nil
}

func (s *Store) SaveGeocode(ctx context.Context, id int64, point *geocode.Point, approximate bool, addressKey string) error {
	var lat, lon *float64
	if point != nil {
		lat = &point.Lat
		lon = &point.Lon
	}
	result, err := s.pool.Exec(ctx, `
UPDATE locations
SET lat = $2, lon = $3, approximate = $4, geocoded_address = $5, updated_at = now()
WHERE id = $1`, id, lat, lon, approximate, addressKey)
	if err != nil {
		return fmt.Errorf("save geocode for location %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("save geocode for location %d: no such location", id)
	}
	return nil
}

func (s *Store) ApplyCareersOverrides(ctx context.Context, overrides map[int64]careers.Override, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin careers override: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ids := make([]int64, 0, len(overrides))
	for id, override := range overrides {
		ids = append(ids, id)
		var careersURL *string
		if override.URL != "" {
			careersURL = &override.URL
		}
		if _, err := tx.Exec(ctx, `
UPDATE companies
SET careers_url = $2, careers_source = 'csv'
WHERE id = $1`, id, careersURL); err != nil {
			return fmt.Errorf("apply careers override for company %d: %w", id, err)
		}
	}

	if _, err := tx.Exec(ctx, `
UPDATE companies
SET careers_url = NULL, careers_source = NULL, careers_checked_website = NULL
WHERE careers_source = 'csv' AND id <> ALL($1)`, ids); err != nil {
		return fmt.Errorf("clear removed careers overrides: %w", err)
	}

	if _, err := tx.Exec(ctx, `
UPDATE companies
SET job_feed_kind = NULL,
    job_feed_url = NULL,
    teamtailor_feed_url = NULL,
    recruitee_feed_url = NULL,
    teamtailor_checked_careers_url = NULL
WHERE careers_source = 'csv' AND careers_url IS NULL`); err != nil {
		return fmt.Errorf("clear feeds for empty careers overrides: %w", err)
	}

	if _, err := tx.Exec(ctx, `
UPDATE jobs
SET closed_at = $1
WHERE closed_at IS NULL
  AND company_id IN (SELECT id FROM companies WHERE careers_source = 'csv' AND careers_url IS NULL)`, now); err != nil {
		return fmt.Errorf("close jobs for empty careers overrides: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit careers override: %w", err)
	}
	return nil
}

func (s *Store) PendingCareers(ctx context.Context, recheckBefore time.Time) ([]PendingCareers, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, website_url
FROM companies
WHERE inactive_at IS NULL
  AND careers_source IS DISTINCT FROM 'csv'
  AND website_url IS NOT NULL
  AND (careers_checked_website IS DISTINCT FROM website_url OR (careers_source IS DISTINCT FROM 'detected' AND (careers_checked_at IS NULL OR careers_checked_at <= $1)))
ORDER BY id`, recheckBefore)
	if err != nil {
		return nil, fmt.Errorf("list pending careers: %w", err)
	}
	defer rows.Close()

	var pending []PendingCareers
	for rows.Next() {
		var company PendingCareers
		if err := rows.Scan(&company.ID, &company.WebsiteURL); err != nil {
			return nil, fmt.Errorf("read pending careers: %w", err)
		}
		pending = append(pending, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending careers: %w", err)
	}
	return pending, nil
}

func (s *Store) SaveDetectedCareers(ctx context.Context, id int64, careersURL *string, checkedWebsite string, checkedAt time.Time) error {
	website, err := siteURL(checkedWebsite)
	if err != nil {
		return fmt.Errorf("save careers for company %d: %w", id, err)
	}
	result, err := s.pool.Exec(ctx, `
UPDATE companies
SET careers_url = COALESCE($2::text, $5),
    careers_source = CASE WHEN $2::text IS NULL THEN 'website' ELSE 'detected' END,
    careers_checked_website = $3,
    careers_checked_at = $4
WHERE id = $1`, id, careersURL, checkedWebsite, checkedAt, website.String())
	if err != nil {
		return fmt.Errorf("save careers for company %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("save careers for company %d: no such company", id)
	}
	return nil
}

func (s *Store) SaveCareersFailure(ctx context.Context, id int64, checkedWebsite string, at time.Time) error {
	result, err := s.pool.Exec(ctx, `
UPDATE companies
SET careers_url = NULL,
    careers_source = NULL,
    careers_checked_website = $2,
    careers_checked_at = $3
WHERE id = $1`, id, checkedWebsite, at)
	if err != nil {
		return fmt.Errorf("save careers failure for company %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("save careers failure for company %d: no such company", id)
	}
	return nil
}

func (s *Store) PendingFeedDiscovery(ctx context.Context, recheck bool) ([]PendingFeed, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, careers_url
FROM companies
WHERE inactive_at IS NULL
  AND careers_url IS NOT NULL
  AND (teamtailor_checked_careers_url IS DISTINCT FROM careers_url OR careers_unreachable_at IS NOT NULL OR ($1 AND job_feed_url IS NULL))
ORDER BY id`, recheck)
	if err != nil {
		return nil, fmt.Errorf("list pending feed discovery: %w", err)
	}
	defer rows.Close()

	var pending []PendingFeed
	for rows.Next() {
		var company PendingFeed
		if err := rows.Scan(&company.ID, &company.CareersURL); err != nil {
			return nil, fmt.Errorf("read pending feed discovery: %w", err)
		}
		pending = append(pending, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending feed discovery: %w", err)
	}
	return pending, nil
}

func (s *Store) SaveFeedDiscovery(ctx context.Context, id int64, kind string, feedURL *string, careersURL string, checkedAt time.Time) error {
	result, err := s.pool.Exec(ctx, `
UPDATE companies
SET job_feed_kind = NULLIF($2, ''),
    job_feed_url = $3,
    teamtailor_feed_url = CASE WHEN $2 = 'teamtailor' THEN $3 ELSE NULL END,
    recruitee_feed_url = CASE WHEN $2 = 'recruitee' THEN $3 ELSE NULL END,
    teamtailor_checked_careers_url = $4,
    teamtailor_checked_at = $5,
    careers_unreachable_at = NULL
WHERE id = $1`, id, kind, feedURL, careersURL, checkedAt)
	if err != nil {
		return fmt.Errorf("save feed discovery for company %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("save feed discovery for company %d: no such company", id)
	}
	return nil
}

func (s *Store) MarkCareersUnreachable(ctx context.Context, id int64, at time.Time) error {
	result, err := s.pool.Exec(ctx, `
UPDATE companies SET careers_unreachable_at = COALESCE(careers_unreachable_at, $2)
WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("mark careers unreachable for company %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("mark careers unreachable for company %d: no such company", id)
	}
	return nil
}

func (s *Store) ClaimFeedRecheck(ctx context.Context, id int64, now time.Time, cooldown time.Duration, globalLimit int, window time.Duration) (string, string, error) {
	var careersURL, feedSource string
	err := s.pool.QueryRow(ctx, `
UPDATE companies SET teamtailor_checked_at = $2
WHERE id = $1 AND inactive_at IS NULL AND careers_url IS NOT NULL
  AND job_feed_url IS NULL
  AND (teamtailor_checked_at IS NULL OR teamtailor_checked_at <= $3)
  AND (SELECT count(*) FROM companies WHERE teamtailor_checked_at > $4) < $5
RETURNING careers_url, source`, id, now, now.Add(-cooldown), now.Add(-window), globalLimit).Scan(&careersURL, &feedSource)
	if err == nil {
		return careersURL, feedSource, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", fmt.Errorf("claim feed recheck for company %d: %w", id, err)
	}

	var checkedAt *time.Time
	err = s.pool.QueryRow(ctx, `
SELECT teamtailor_checked_at
FROM companies
WHERE id = $1 AND inactive_at IS NULL AND careers_url IS NOT NULL
  AND job_feed_url IS NULL`, id).Scan(&checkedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotRecheckable
	}
	if err != nil {
		return "", "", fmt.Errorf("read feed recheck for company %d: %w", id, err)
	}
	if checkedAt == nil || !checkedAt.After(now.Add(-cooldown)) {
		return "", "", &CooldownError{RetryAt: now.Add(window)}
	}
	return "", "", &CooldownError{RetryAt: checkedAt.Add(cooldown)}
}

func (s *Store) FeedCompanies(ctx context.Context) ([]FeedCompany, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, job_feed_url, job_feed_kind
FROM companies
WHERE inactive_at IS NULL
  AND job_feed_url IS NOT NULL
ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list feed companies: %w", err)
	}
	defer rows.Close()

	var companies []FeedCompany
	for rows.Next() {
		var company FeedCompany
		if err := rows.Scan(&company.ID, &company.FeedURL, &company.Kind); err != nil {
			return nil, fmt.Errorf("read feed company: %w", err)
		}
		companies = append(companies, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list feed companies: %w", err)
	}
	return companies, nil
}

func (s *Store) HubAdCompanies(ctx context.Context, advertising []string) ([]HubCompany, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, source_key
FROM companies c
WHERE inactive_at IS NULL
  AND source = 'thehub'
  AND job_feed_url IS NULL
  AND (careers_url IS NOT NULL OR careers_source IS DISTINCT FROM 'csv')
  AND (source_key = ANY($1)
       OR EXISTS (SELECT 1 FROM jobs j WHERE j.company_id = c.id AND j.closed_at IS NULL))
ORDER BY id`, advertising)
	if err != nil {
		return nil, fmt.Errorf("list thehub ad companies: %w", err)
	}
	defer rows.Close()

	var companies []HubCompany
	for rows.Next() {
		var company HubCompany
		if err := rows.Scan(&company.ID, &company.Key); err != nil {
			return nil, fmt.Errorf("read thehub ad company: %w", err)
		}
		companies = append(companies, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list thehub ad companies: %w", err)
	}
	return companies, nil
}

func (s *Store) SaveJobs(ctx context.Context, companyID int64, entries []jobs.Job, now time.Time) (JobStats, error) {
	stats := JobStats{Open: len(entries)}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return stats, fmt.Errorf("begin job save: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	locations, err := activeLocations(ctx, tx, companyID)
	if err != nil {
		return stats, err
	}

	jobIDs := make([]int64, 0, len(entries))
	guids := make([]string, 0, len(entries))
	for _, job := range entries {
		guids = append(guids, job.GUID)
		var publishedAt any
		if job.PublishedAt != nil {
			publishedAt = *job.PublishedAt
		}

		var jobID int64
		var opened bool
		if err := tx.QueryRow(ctx, `
INSERT INTO jobs (company_id, guid, title, url, remote, open_application, published_at, first_seen_at, last_seen_at, skills, description)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, COALESCE($9::text[], '{}'), $10)
ON CONFLICT (company_id, guid) DO UPDATE
SET title = EXCLUDED.title,
    url = EXCLUDED.url,
    remote = EXCLUDED.remote,
    open_application = EXCLUDED.open_application,
    published_at = EXCLUDED.published_at,
    last_seen_at = EXCLUDED.last_seen_at,
    closed_at = NULL,
    skills = EXCLUDED.skills,
    description = CASE WHEN EXCLUDED.description = '' THEN jobs.description ELSE EXCLUDED.description END
RETURNING id, (first_seen_at = last_seen_at)`,
			companyID, job.GUID, job.Title, job.URL, job.Remote, job.OpenApplication, publishedAt, now, job.Skills, job.Description).Scan(&jobID, &opened); err != nil {
			return stats, fmt.Errorf("save job %s: %w", job.GUID, err)
		}
		if opened {
			stats.Opened++
		}
		jobIDs = append(jobIDs, jobID)
	}

	closed, err := tx.Exec(ctx, `
UPDATE jobs
SET closed_at = $2
WHERE company_id = $1 AND closed_at IS NULL AND guid <> ALL($3)`, companyID, now, guids)
	if err != nil {
		return stats, fmt.Errorf("close vanished jobs: %w", err)
	}
	stats.Closed = int(closed.RowsAffected())

	if _, err := tx.Exec(ctx, `DELETE FROM job_places WHERE job_id = ANY($1)`, jobIDs); err != nil {
		return stats, fmt.Errorf("clear job places: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM job_locations WHERE job_id = ANY($1)`, jobIDs); err != nil {
		return stats, fmt.Errorf("clear job locations: %w", err)
	}

	placeJobIDs := make([]int64, 0, len(entries))
	placeCities := make([]string, 0, len(entries))
	placeCountries := make([]string, 0, len(entries))
	for i, job := range entries {
		jobID := jobIDs[i]
		for _, place := range job.Places {
			placeJobIDs = append(placeJobIDs, jobID)
			placeCities = append(placeCities, place.City)
			placeCountries = append(placeCountries, place.Country)
		}
		for _, locationID := range jobs.Assign(job, locations) {
			if _, err := tx.Exec(ctx, `
INSERT INTO job_locations (job_id, location_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING`, jobID, locationID); err != nil {
				return stats, fmt.Errorf("assign job %s to location %d: %w", job.GUID, locationID, err)
			}
		}
	}
	if len(placeJobIDs) > 0 {
		if _, err := tx.Exec(ctx, `
INSERT INTO job_places (job_id, city, country)
SELECT * FROM unnest($1::bigint[], $2::text[], $3::text[])
ON CONFLICT DO NOTHING`, placeJobIDs, placeCities, placeCountries); err != nil {
			return stats, fmt.Errorf("save job places: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return stats, fmt.Errorf("commit job save: %w", err)
	}
	return stats, nil
}

var schemePrefixPattern = regexp.MustCompile(`(?i)^(?:h?t+ps?:/+)+`)

func siteURL(raw string) (*url.URL, error) {
	tokens := strings.FieldsFunc(strings.TrimSpace(raw), func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
	if len(tokens) == 0 {
		return nil, fmt.Errorf("website URL %q is empty", raw)
	}

	value := tokens[0]
	scheme := "https://"
	if prefix := schemePrefixPattern.FindString(value); prefix != "" {
		if strings.EqualFold(prefix, "http://") {
			scheme = "http://"
		}
		value = value[len(prefix):]
	}
	if strings.Contains(value, "://") {
		return nil, fmt.Errorf("website URL %q is not http(s)", raw)
	}

	normalized := scheme + value
	site, err := url.Parse(normalized)
	if err != nil {
		return nil, fmt.Errorf("parse website URL %q: %w", normalized, err)
	}
	if site.Host == "" {
		return nil, fmt.Errorf("website URL %q has no host", raw)
	}
	return site, nil
}

func activeLocations(ctx context.Context, tx pgx.Tx, companyID int64) ([]jobs.Location, error) {
	rows, err := tx.Query(ctx, `
SELECT id, kind, city
FROM locations
WHERE company_id = $1 AND inactive_at IS NULL
ORDER BY id`, companyID)
	if err != nil {
		return nil, fmt.Errorf("list locations for company %d: %w", companyID, err)
	}
	defer rows.Close()

	var locations []jobs.Location
	for rows.Next() {
		var location jobs.Location
		if err := rows.Scan(&location.ID, &location.Kind, &location.City); err != nil {
			return nil, fmt.Errorf("read location for company %d: %w", companyID, err)
		}
		locations = append(locations, location)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list locations for company %d: %w", companyID, err)
	}
	return locations, nil
}
