CREATE TABLE IF NOT EXISTS companies (
    id bigint PRIMARY KEY,
    name text NOT NULL,
    website_url text,
    inactive_at timestamptz,
    updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS locations (
    id bigint PRIMARY KEY,
    company_id bigint NOT NULL REFERENCES companies (id),
    kind text NOT NULL CHECK (kind IN ('head_office', 'branch')),
    street text NOT NULL,
    postal_code text NOT NULL,
    city text NOT NULL,
    lat double precision,
    lon double precision,
    approximate boolean NOT NULL DEFAULT false,
    geocoded_address text,
    inactive_at timestamptz,
    updated_at timestamptz NOT NULL,
    CHECK ((lat IS NULL) = (lon IS NULL))
);

ALTER TABLE companies
    ADD COLUMN IF NOT EXISTS careers_url text,
    ADD COLUMN IF NOT EXISTS careers_source text CHECK (careers_source IN ('csv', 'detected')),
    ADD COLUMN IF NOT EXISTS careers_checked_website text,
    ADD COLUMN IF NOT EXISTS careers_checked_at timestamptz;

ALTER TABLE companies ADD COLUMN IF NOT EXISTS closed_at timestamptz;

ALTER TABLE companies
    ADD COLUMN IF NOT EXISTS teamtailor_feed_url text,
    ADD COLUMN IF NOT EXISTS teamtailor_checked_careers_url text,
    ADD COLUMN IF NOT EXISTS teamtailor_checked_at timestamptz,
    ADD COLUMN IF NOT EXISTS recruitee_feed_url text,
    ADD COLUMN IF NOT EXISTS careers_unreachable_at timestamptz,
    ADD COLUMN IF NOT EXISTS job_feed_kind text,
    ADD COLUMN IF NOT EXISTS job_feed_url text;

UPDATE companies
SET job_feed_url = COALESCE(recruitee_feed_url, teamtailor_feed_url),
    job_feed_kind = CASE
        WHEN recruitee_feed_url IS NOT NULL THEN 'recruitee'
        WHEN teamtailor_feed_url IS NOT NULL THEN 'teamtailor'
    END
WHERE job_feed_url IS NULL
  AND COALESCE(recruitee_feed_url, teamtailor_feed_url) IS NOT NULL;

CREATE TABLE IF NOT EXISTS jobs (
    id bigserial PRIMARY KEY,
    company_id bigint NOT NULL REFERENCES companies (id),
    guid text NOT NULL,
    title text NOT NULL,
    url text NOT NULL,
    remote text NOT NULL DEFAULT '',
    open_application boolean NOT NULL,
    published_at timestamptz,
    first_seen_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    closed_at timestamptz,
    UNIQUE (company_id, guid)
);

ALTER TABLE jobs ADD COLUMN IF NOT EXISTS skills text[] NOT NULL DEFAULT '{}';
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS content_hash text
    GENERATED ALWAYS AS (md5(title || E'\n' || description)) STORED;

CREATE TABLE IF NOT EXISTS job_places (
    job_id bigint NOT NULL REFERENCES jobs (id),
    city text NOT NULL,
    country text NOT NULL,
    PRIMARY KEY (job_id, city, country)
);

CREATE TABLE IF NOT EXISTS job_locations (
    job_id bigint NOT NULL REFERENCES jobs (id),
    location_id bigint NOT NULL REFERENCES locations (id),
    PRIMARY KEY (job_id, location_id)
);

CREATE TABLE IF NOT EXISTS job_requirements (
    content_hash text PRIMARY KEY,
    field text NOT NULL,
    level text NOT NULL,
    must_have jsonb NOT NULL,
    nice_to_have text[] NOT NULL,
    read_at timestamptz NOT NULL
);

ALTER TABLE job_requirements
    ADD COLUMN IF NOT EXISTS employment_type text,
    ADD COLUMN IF NOT EXISTS outsourced boolean;

ALTER TABLE companies
    ADD COLUMN IF NOT EXISTS source text NOT NULL DEFAULT 'members' CHECK (source IN ('members', 'thehub')),
    ADD COLUMN IF NOT EXISTS source_key text;
CREATE UNIQUE INDEX IF NOT EXISTS companies_source_key ON companies (source, source_key);
CREATE SEQUENCE IF NOT EXISTS thehub_ids START 1000000000 OWNED BY companies.id;
ALTER TABLE companies DROP CONSTRAINT IF EXISTS companies_careers_source_check;
ALTER TABLE companies ADD CONSTRAINT companies_careers_source_check
    CHECK (careers_source IN ('csv', 'detected', 'website'));
UPDATE companies SET careers_url = website_url, careers_source = 'website'
WHERE careers_source = 'detected' AND careers_url IS NULL AND website_url IS NOT NULL;

UPDATE companies
SET careers_url = 'https://' || regexp_replace(substring(careers_url from '[^\s,]+'), '^(h?t+ps?:/+)+', '', 'i')
WHERE careers_source = 'website'
  AND (careers_url !~* '^https?://' OR careers_url ~ '[\s,]' OR careers_url ~* '^https?://+h?t+ps?:/');

CREATE TABLE IF NOT EXISTS users (
    id bigserial PRIMARY KEY,
    username text NOT NULL,
    email text NOT NULL,
    password_hash text,
    created_at timestamptz NOT NULL,
    deleted_at timestamptz,
    CHECK ((deleted_at IS NULL) = (password_hash IS NOT NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS users_username_active ON users (lower(username)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS users_email_active ON users (lower(email)) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS sessions (
    token_hash bytea PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id);

CREATE TABLE IF NOT EXISTS favourites (
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    company_id bigint NOT NULL REFERENCES companies (id),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, company_id)
);

CREATE TABLE IF NOT EXISTS seen_jobs (
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    job_id bigint NOT NULL REFERENCES jobs (id),
    seen_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, job_id)
);

CREATE TABLE IF NOT EXISTS login_failures (
    login text NOT NULL,
    failed_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS login_failures_login ON login_failures (login, failed_at);

CREATE TABLE IF NOT EXISTS profiles (
    user_id bigint PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    field text NOT NULL,
    level text NOT NULL,
    skills text[] NOT NULL,
    updated_at timestamptz NOT NULL
);
