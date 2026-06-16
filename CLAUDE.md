# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A personal body-weight tracker: a Go + Astro rewrite of an earlier Laravel app. The whole app ships as a single statically-linked Go binary that embeds the built Astro frontend (`//go:embed`) and serves both the `/api/*` JSON API and the static pages. No Nginx, no Node at runtime. No authentication (designed for private/homelab use).

## Critical build coupling

The Go binary embeds `backend/cmd/server/frontend/dist/` at compile time (`//go:embed all:frontend/dist` in [backend/cmd/server/main.go](backend/cmd/server/main.go)). **The Astro frontend builds into `frontend/dist/`, which is a different directory** — it must be copied into the embed staging dir before building/running the backend. That staging dir is gitignored and starts out holding only `.placeholder`. If you change frontend code and don't re-copy, the binary serves a stale (or empty) UI.

```bash
# Local dev — full rebuild
cd frontend && npm install && npm run build
cp -r dist/ ../backend/cmd/server/frontend/dist/   # populate the embed staging dir
cd ../backend && cp .env.example .env              # first time only
go run ./cmd/server                                # serves on :8080
```

For frontend-only iteration, run `npm run dev` in `frontend/` (Vite proxies `/api` → `localhost:8080`, see [frontend/astro.config.mjs](frontend/astro.config.mjs)) with the Go backend running separately — no copy needed in this mode.

The Dockerfile is a 3-stage build (Node → Go → Alpine) that handles the copy automatically; `./build-and-push.sh` builds and pushes to the Codeberg container registry at `codeberg.org` (override arch with `PLATFORMS=linux/amd64,linux/arm64`).

## Commands

```bash
# Backend (run from backend/)
go run ./cmd/server          # run
go build ./cmd/server        # build binary
go test ./...                # all tests
go test ./internal/handlers  # single package
go test -run TestName ./...  # single test
go vet ./...

# Frontend (run from frontend/)
npm run build   # → frontend/dist/  (must be copied into the embed dir, see above)
npm run dev     # Vite dev server with /api proxy
```

## Architecture

**Dual-database design.** Everything is dialect-aware: `db.Open()` ([backend/internal/db/db.go](backend/internal/db/db.go)) returns `(*sql.DB, dialect string)` where dialect is `"sqlite"` (default, CGO-free `modernc.org/sqlite`) or `"mariadb"`. The dialect string is threaded into the handlers (`RecordHandler.Dialect`, `ImportHandler.Dialect`) so SQL can branch per-backend. When adding queries, account for both dialects.

**Migrations** are embedded SQL files in `backend/internal/db/migrations/` (kept inside the `db` package because Go embed forbids `..` paths). Files are named `NNN_<dialect>.sql` (e.g. `001_sqlite.sql`, `001_mariadb.sql`); the runner picks files matching the active dialect's suffix, applies any with `version > MAX(schema_migrations.version)` in order, each in its own transaction, splitting statements on `;`. To add a schema change, add a new `00N_sqlite.sql` **and** `00N_mariadb.sql` pair. Migrations run automatically on startup.

**Time handling.** Timestamps are truncated to second precision (`time.Now().UTC().Truncate(time.Second)`) so duplicate-date detection behaves consistently — modernc/SQLite stores nanoseconds while MariaDB `DATETIME` is second-precision. Preserve this when touching record creation or import.

**Models.** [backend/internal/models/weight_record.go](backend/internal/models/weight_record.go) holds the `WeightRecord` struct plus the BMI/BRI formulas and JSON serialisation; [backend/internal/models/blood_pressure_record.go](backend/internal/models/blood_pressure_record.go) holds the `BloodPressureRecord` struct (systolic/diastolic/pulse). Domain math lives here, not in handlers.

**Blood pressure** ([backend/internal/handlers/bloodpressure.go](backend/internal/handlers/bloodpressure.go)) is a separate feature from weight: its own `blood_pressure_records` table (migration 003) with **no unique index on the date**, so multiple readings per day are allowed — unlike `weight_records`, which has a unique `weight_date`.

**Frontend** is Astro 5 (`output: 'static'`) with Tailwind CSS 4 (via Vite plugin, not a config file). Four pages in `frontend/src/pages/`: `index.astro` (add weight), `graph.astro` (Chart.js progress chart), `bloodpressure.astro` (add reading + filtered list + Chart.js chart with translucent normal-range bands drawn by an inline plugin), `settings.astro` (CSV import + recent records). Chart.js is bundled via `import Chart from 'chart.js/auto'`. Astro emits `graph/index.html`, `bloodpressure/index.html` and `settings/index.html`; the Go router redirects bare `/graph`, `/bloodpressure` and `/settings` to the trailing-slash paths.

## API

| Method | Path | Notes |
|--------|------|-------|
| `POST` | `/api/records` | Add entry (`weight_measurement` required, 0–999.99; optional `height`, `hip_measurement`, `gender`) |
| `GET`  | `/api/records?filter=` | List + stats; filter ∈ `30days` / `3months` / `6months` / `1year` / `all` |
| `GET`  | `/api/records/recent` | Last 5 |
| `GET`  | `/api/settings/records` | Last 20 |
| `GET`  | `/api/profile` | Returns stored `height` + `gender` (single-row `profile` table) |
| `PUT`  | `/api/profile` | Update `height` (0–300) / `gender`; either may be `null` |
| `POST` | `/api/bloodpressure` | Add reading (`systolic`, `diastolic`, `pulse` all required, 1–400); multiple per day allowed |
| `GET`  | `/api/bloodpressure?filter=` | List + stats (latest reading + count); same filter values as `/api/records` |
| `POST` | `/api/bloodpressure/import` | CSV upload, multipart field `csv_file`; every valid row inserted (no duplicate detection), per-row errors reported |
| `GET`  | `/api/bloodpressure/template` | Blood pressure CSV import template |
| `POST` | `/api/import` | CSV upload, multipart field `csv_file`; duplicate dates silently skipped, per-row errors reported |
| `GET`  | `/api/template` | CSV import template |

Weight CSV format: header `Weight Date,Weight Measurement,Weight Unit`; date is RFC 3339 (optionally with milliseconds).

Blood pressure CSV format: header `Datum,Uhrzeit,systolisch,diastolisch,Puls` (German; leading spaces tolerated). `Datum` + `Uhrzeit` are combined into one `measured_at` timestamp, parsed in `time.Local` (accepts `DD.MM.YYYY` / `D.M.YYYY` / `YYYY-MM-DD` dates and `HH:MM` / `HH:MM:SS` times). Since `blood_pressure_records` has no unique date index, every valid row is inserted.

## Configuration

Env vars (or a `.env` in `backend/`): `DB_CONNECTION` (`sqlite`|`mariadb`, default `sqlite`), `DB_DATABASE` (SQLite path `./weight.db` or MariaDB db name), `DB_HOST`/`DB_PORT`/`DB_USERNAME`/`DB_PASSWORD` (MariaDB only), `PORT` (default `8080`).
