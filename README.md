# Finland's IT Employers Seeking Engine

A map of IT employers in Finland. The sync loads the Teknologiateollisuus Member list into Postgres as Companies and Locations and geocodes each Location with Digitransit. It also reads each Company's job feed, and The Hub's ads for a TheHub Company without one, so every Location shows its Hiring status and open Jobs.

## Run

Start Postgres:

```sh
docker compose up -d --wait
```

Copy `.env.example` to `.env`, fill in `DIGITRANSIT_API_KEY`, then run the sync once:

```sh
set -a; . ./.env; set +a; go run ./cmd/sync
```

A second run with an unchanged Member list geocodes nothing.

Start the API:

```sh
set -a; . ./.env; set +a; go run ./cmd/api
```

Then start the map:

```sh
cd web
bun install
bun dev
```

Open http://localhost:5173.

## Checks

```sh
golangci-lint run
TEST_DATABASE_URL=postgresql://postgres:postgres@localhost:5432/jobs_test go test -race ./...
```

In `web/`:

```sh
bun run lint
bun run typecheck
bun test
bun run build
```


## Deployment

Two Vercel projects are used from this repo:

| Project | Root directory | Purpose |
|---|---|---|
| `finding-jobs-around-api` | `/` | serves `cmd/api` |
| `finding-jobs-around` | `web/` | serves the map site and forwards `/api/*` |

### Environment values

| Value | Vercel API project | Vercel site project | GitHub Actions | Local `.env` |
|---|---|---|---|---|
| `DATABASE_URL` | pooled (from Neon integration) | none | secret, unpooled | local Docker DB |
| `DIGITRANSIT_API_KEY` | none | none | secret | yes |
| `OPENROUTER_API_KEY` | none | none | secret (optional) | yes (optional) |
| `OPENROUTER_MODEL` | none | none | variable (optional) | yes (optional) |
| `SYNC_ENABLED` | none | none | variable `true` | none |
| `VERCEL_TOKEN` | none | none | secret (purges both projects' CDN caches after Sync) | none |

### Firewall

The site project `finding-jobs-around` rate-limits requests whose path starts with `/api/auth/` to 10 requests per 60 seconds per IP, then denies with `429`.

### Run Sync by hand

```sh
gh workflow run sync.yml
gh workflow run sync.yml -f recheck_feeds=true
```

### Rollback

- Vercel: open the project deployment history and run an instant rollback to the previous good deployment.
- Sync data: disable scheduled runs with `gh variable set SYNC_ENABLED --body false`, fix the issue, then re-enable and run Sync again.
