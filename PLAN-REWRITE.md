# Rewrite: Laravel → Go + Astro

## Context
The existing weight-tracker is a Laravel 12 / PHP-FPM / Nginx application. The rewrite replaces it with a Go API backend and an Astro static frontend, packaged into a single lean Alpine container (~25 MB vs. ~300+ MB). Feature parity is required: manual weight entry, CSV import, progress graph, BMI/BRI calculation. Auth is not in scope (app has none). Deployment method stays the same: `docker-compose.yaml` + `build-and-push.sh` → Forgejo registry.

---

## Target Architecture

```
weight-tracker/                 ← new repo root
├── backend/                    ← Go module
│   ├── cmd/server/main.go
│   ├── internal/
│   │   ├── db/db.go
│   │   ├── handlers/records.go
│   │   ├── handlers/import.go
│   │   └── models/weight_record.go
│   ├── migrations/
│   │   ├── 001_sqlite.sql
│   │   └── 001_mariadb.sql
│   └── go.mod
├── frontend/                   ← Astro project (output: static)
│   ├── astro.config.mjs
│   ├── package.json
│   ├── src/
│   │   ├── layouts/Layout.astro
│   │   ├── styles/global.css
│   │   └── pages/
│   │       ├── index.astro     ← Add Weight
│   │       ├── graph.astro     ← Progress Chart
│   │       └── settings.astro  ← CSV Import
│   └── public/
├── Dockerfile
├── docker-compose.yaml
├── build-and-push.sh
└── .dockerignore
```

**Runtime:** Single Go binary. Serves Go API at `/api/*` and embeds the Astro `dist/` folder for all other routes. No Nginx, no Node.js in production.

---

## Phase 1 — Go Project Setup

**Step 1.1** Create `backend/go.mod`:
```
module weight-tracker
go 1.23
```

**Step 1.2** Add Go dependencies (`go get`):
| Package | Purpose |
|---|---|
| `github.com/go-chi/chi/v5 v5.2.1` | HTTP router |
| `github.com/go-sql-driver/mysql v1.8.1` | MariaDB/MySQL driver (register as `"mysql"`) |
| `modernc.org/sqlite v1.34.5` | CGO-free SQLite driver |
| `github.com/joho/godotenv v1.5.1` | `.env` file loading |

No ORM. All other packages from the standard library.

---

## Phase 2 — Database Layer

**Step 2.1** Create `backend/migrations/001_sqlite.sql` (auto-increment + UNIQUE index syntax for SQLite):
```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS weight_records (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    weight_date         DATETIME NOT NULL,
    weight_measurement  DECIMAL(8,2) NOT NULL,
    weight_unit         VARCHAR(10) NOT NULL,
    height              DECIMAL(5,2) NULL,
    hip_measurement     DECIMAL(5,2) NULL,
    gender              VARCHAR(10) NULL,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_weight_date ON weight_records(weight_date);
```

**Step 2.2** Create `backend/migrations/001_mariadb.sql` (MariaDB dialect):
```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INT PRIMARY KEY,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS weight_records (
    id                  BIGINT AUTO_INCREMENT PRIMARY KEY,
    weight_date         DATETIME NOT NULL,
    weight_measurement  DECIMAL(8,2) NOT NULL,
    weight_unit         VARCHAR(10) NOT NULL,
    height              DECIMAL(5,2) NULL,
    hip_measurement     DECIMAL(5,2) NULL,
    gender              ENUM('male','female','other') NULL,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uq_weight_date (weight_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

**Step 2.3** Create `backend/internal/db/db.go`:
- Read `DB_CONNECTION` env (default `sqlite`).
- If `sqlite`: DSN = value of `DB_DATABASE` env (e.g. `./weight.db`). `sql.Open("sqlite", dsn)`.
- If `mariadb`: DSN = `{user}:{pass}@tcp({host}:{port})/{db}?parseTime=true&loc=UTC&charset=utf8mb4`. `sql.Open("mysql", dsn)`.
- Run migrations:
  - Use `//go:embed ../../migrations/*.sql` to embed files.
  - `SELECT MAX(version) FROM schema_migrations` — catch "table not found" error (version = 0).
  - Sort embedded files by numeric prefix. Select only files matching the current dialect suffix (`_sqlite.sql` or `_mariadb.sql`).
  - For each file with version > current: execute in a transaction, then `INSERT INTO schema_migrations(version)`.
- Return `*sql.DB`.

---

## Phase 3 — Models

**Step 3.1** Create `backend/internal/models/weight_record.go`:

```go
type WeightRecord struct {
    ID                int64
    WeightDate        time.Time
    WeightMeasurement float64
    WeightUnit        string
    Height            sql.NullFloat64
    HipMeasurement    sql.NullFloat64
    Gender            sql.NullString
    CreatedAt         time.Time
    BMI               *float64   // computed, not stored
    BRI               *float64   // computed, not stored
}
```

BMI formula (same as PHP original):
```
h := Height.Float64 / 100
bmi := WeightMeasurement / (h * h)
BMI = round(bmi, 1 decimal)
```

BRI formula (same as PHP original):
```
waistM := HipMeasurement.Float64 / 100
heightM := Height.Float64 / 100
waistRadius := waistM / (2 * math.Pi)
halfHeight := 0.5 * heightM
ratio := (waistRadius * waistRadius) / (halfHeight * halfHeight)
BRI = round(364.2 - 365.5 * math.Sqrt(1 - ratio), 1 decimal)
```

Add a `ToJSON()` method returning `WeightRecordJSON` (struct with `json` tags), using `*float64` for nullable fields and RFC3339 for dates.

Add a helper `isDuplicateError(err error, dialect string) bool`:
- MariaDB: `mysqlErr.Number == 1062`
- SQLite: `strings.Contains(err.Error(), "UNIQUE constraint failed")`

---

## Phase 4 — Go API Handlers

**Step 4.1** API Contract (must be defined before frontend):

| Method | Path | Request | Response |
|---|---|---|---|
| `POST` | `/api/records` | JSON body | `201` WeightRecordJSON |
| `GET` | `/api/records?filter=` | query param | `200 {records, stats}` |
| `GET` | `/api/records/recent` | — | `200 {records}` (last 5) |
| `GET` | `/api/settings/records` | — | `200 {records}` (last 20) |
| `POST` | `/api/import` | multipart `csv_file` field | `200 {imported, duplicates, errors, error_details}` |
| `GET` | `/api/template` | — | `200 text/csv` attachment |

Stats object included with `GET /api/records`:
```json
{ "current_weight": 75.5, "start_weight": 80.0, "change": -4.5, "count": 42 }
```

**Step 4.2** Create `backend/internal/handlers/records.go`:

`HandleAddRecord` (POST /api/records):
- Decode JSON. Validate: `weight_measurement` required 0–999.99; `height` optional 0–300; `hip_measurement` optional 0–300; `gender` optional in `{male,female,other}`.
- `weight_date` = `time.Now().UTC()`. `weight_unit` = `"kg"` (hardcoded).
- INSERT. On duplicate: `409 {"error": "..."}`. On success: `201` + new record JSON.

`HandleGetRecords` (GET /api/records?filter):
- Filter to date cutoff: 30days, 6months, 1year, all.
- `ORDER BY weight_date ASC`. Compute BMI/BRI after scan.
- Compute stats from first/last of result slice.
- Return `{"records": [...], "stats": {...}}`.

`HandleGetRecentRecords` / `HandleGetSettingsRecords`:
- `ORDER BY weight_date DESC LIMIT 5` / `LIMIT 20`.

**Step 4.3** Create `backend/internal/handlers/import.go`:

`HandleImport` (POST /api/import):
- `r.ParseMultipartForm(5 << 20)`.
- Get `csv_file` via `r.FormFile`. Pass to `processCSV(io.Reader, *sql.DB, dialect string) ImportResult`.
- `processCSV`: read header, validate exact match to `["Weight Date","Weight Measurement","Weight Unit"]`. Per row: parse date (try `time.RFC3339`, fallback to `"2006-01-02T15:04:05.000Z"` for millisecond format), parse float, validate unit. INSERT; on duplicate → `duplicates++`; on other error → `errors++` + append `"Line N: ..."` to `error_details`.

`HandleDownloadTemplate` (GET /api/template):
- Set `Content-Disposition: attachment; filename="weight_import_template.csv"`.
- Write the same two-row example CSV as the original.

**Step 4.4** Create `backend/cmd/server/main.go`:
```go
//go:embed frontend/dist
var staticFS embed.FS
```
- `godotenv.Load()` (ignore error).
- `db.Open()` → run migrations → `*sql.DB`.
- Build chi router:
  - Mount `/api/records` → records handlers.
  - Mount `/api/import` → import handler.
  - Mount `/api/template` → template handler.
  - Catch-all: `http.FileServer(http.FS(sub))` where `sub` = `fs.Sub(staticFS, "frontend/dist")`. Chi's `Handle("/*", fileServer)` serves Astro pages.
- `http.ListenAndServe(":"+port, r)`.

**Note on embed path:** During Docker build, stage 2 copies Astro dist into `backend/frontend/dist` so the embed path `frontend/dist` resolves from the module root. For local dev: run `npm run build` in `frontend/`, then `cp -r ../frontend/dist ./frontend/dist` before `go run ./cmd/server`.

---

## Phase 5 — Astro Frontend

**Step 5.1** Create `frontend/package.json`:
```json
{
  "type": "module",
  "scripts": { "dev": "astro dev", "build": "astro build" },
  "dependencies": { "astro": "^5.8.0" },
  "devDependencies": { "@tailwindcss/vite": "^4.1.6", "tailwindcss": "^4.1.6" }
}
```
Chart.js loaded from CDN (`https://cdn.jsdelivr.net/npm/chart.js@4.4.0/dist/chart.umd.min.js`), not installed.

**Step 5.2** Create `frontend/astro.config.mjs`:
```js
import { defineConfig } from 'astro/config';
import tailwindcss from '@tailwindcss/vite';
export default defineConfig({
  output: 'static',
  vite: {
    plugins: [tailwindcss()],
    server: { proxy: { '/api': 'http://localhost:8080' } }, // dev only
  },
});
```

**Step 5.3** Create `frontend/src/styles/global.css`:
```css
@import "tailwindcss";
```

**Step 5.4** Create `frontend/src/layouts/Layout.astro` (props: `title`, `activePage: 'add'|'graph'|'settings'`, `needsChart: boolean`):
- Blue header `bg-blue-600` with "Weight Tracker" white text.
- Sticky nav bar with 3 tabs: "Add Weight" → `/`, "Progress" → `/graph`, "Settings" → `/settings`.
- Active tab: `border-b-2 border-blue-600 text-blue-600`. Inactive: `text-gray-600 hover:text-gray-900`.
- Conditionally include Chart.js CDN `<script>` if `needsChart`.
- `<slot />` inside `<main class="max-w-7xl mx-auto px-4 py-6">`.
- Import `global.css` via `<link>` or `import '../styles/global.css'` in frontmatter.

**Step 5.5** Create `frontend/src/pages/index.astro` (Add Weight page):
- Static HTML form, `<script>` handles all interactions.
- On `DOMContentLoaded`: fetch `GET /api/records/recent`, render 5 most recent entries below the form.
- On form `submit`: POST JSON to `/api/records`. On `201`: green success banner + re-fetch recent. On `409`: red error "A record for this date/time already exists." On other: red error from `response.error`.
- Form fields: large centered weight input (step=0.01, min=0, max=999.99), two-col grid for height + hip circumference, gender select, info box "Auto-filled: current date/time".

**Step 5.6** Create `frontend/src/pages/graph.astro` (Progress page):
- On `DOMContentLoaded`: read `?filter=` from URL (default `30days`). Fetch `GET /api/records?filter=...`.
- If no records: show empty state with links to Add Weight and Import CSV.
- If records: populate 4 stat cards (current, start, change — green/red, count). Init Chart.js line chart. Render data table newest-first with change badges and BMI/BRI columns.
- Filter buttons are plain `<a>` tags (no JS needed, page re-runs on navigation).
- Chart.js config mirrors existing: blue line, fill, tension 0.4, tooltip shows `N.N kg`, Y-axis not zero-based, X-axis 45° labels.
- Change badge: `bg-green-100 text-green-800` if negative, `bg-red-100 text-red-800` if positive.

**Step 5.7** Create `frontend/src/pages/settings.astro` (CSV Import page):
- On `DOMContentLoaded`: fetch `GET /api/settings/records`, render 20-row recent records table (Date, Weight, Unit columns).
- On form `submit`: `POST /api/import` with `FormData` (no manual `Content-Type` — browser sets multipart boundary). Render import result banner: imported/duplicates/errors counts. If `error_details.length > 0`: show error list.
- "Download Template" = plain `<a href="/api/template" download>`.
- CSV format info box with `<pre>` showing the 3-column format.

---

## Phase 6 — Dockerfile (3-stage)

**Step 6.1** Create `Dockerfile`:
```dockerfile
# Stage 1: Build Astro
FROM node:20-alpine AS frontend-build
WORKDIR /app/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Stage 2: Build Go binary (with embedded frontend dist)
FROM golang:1.23-alpine AS backend-build
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend-build /app/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /weight-tracker ./cmd/server

# Stage 3: Runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=backend-build /weight-tracker .
EXPOSE 8080
ENV PORT=8080
CMD ["/app/weight-tracker"]
```

Key: `CGO_ENABLED=0` is required because `modernc.org/sqlite` is pure Go. No libc dependency, binary runs on bare Alpine.

**Step 6.2** Create `.dockerignore`:
```
backend/vendor/
frontend/node_modules/
frontend/.astro/
frontend/dist/
.git/
.env
```

---

## Phase 7 — docker-compose and Deployment Scripts

**Step 7.1** Create `docker-compose.yaml` (remove all Laravel-specific vars):
```yaml
services:
  app:
    image: git.home.deltanart.de/cn/weight-tracker:latest
    container_name: weight-tracker
    pull_policy: always
    ports:
      - "8080:8080"
    environment:
      - DB_CONNECTION=mariadb
      - DB_HOST=192.168.1.10
      - DB_PORT=3310
      - DB_DATABASE=weight_importer
      - DB_USERNAME=weight_user
      - DB_PASSWORD=kCp6D)OWJKIKckk/
      - PORT=8080
    volumes:
      - ./data:/data      # only needed for SQLite
    restart: unless-stopped
```

**Step 7.2** Create `build-and-push.sh` (identical logic to existing, no changes needed to registry/image-name vars):
```bash
REGISTRY_URL="git.home.deltanart.de"
USER_NAME="cn"
IMAGE_NAME="weight-tracker"
TAG="latest"
PLATFORMS="${PLATFORMS:-linux/amd64}"
# ... same buildx logic as original
```

**Step 7.3** Create `backend/.env.example`:
```ini
DB_CONNECTION=sqlite
DB_DATABASE=./weight.db
PORT=8080
```

---

## Phase 8 — Known Pitfalls to Handle During Implementation

1. **CSV date milliseconds**: `time.RFC3339` does not parse `"2026-03-21T08:00:00.000Z"`. Try RFC3339 first, then fallback format `"2006-01-02T15:04:05.000Z"`. If both fail, log error on that row.

2. **SQLite time scan**: `modernc.org/sqlite` returns datetime columns as strings. Use `parseTime` equivalents — scan into `string` and parse with `time.Parse("2006-01-02T15:04:05Z", s)` or use `*time.Time` with the `_loc=UTC` DSN param. Test this explicitly.

3. **Duplicate error detection**: abstract into `isDuplicateError(err, dialect)`. MariaDB: `mysqlErr.Number == 1062`. SQLite: `strings.Contains(err.Error(), "UNIQUE constraint failed")`.

4. **Embed path restriction**: `//go:embed` disallows `..` in paths. The Astro `dist/` must be physically inside the Go module directory at build time. The Dockerfile handles this by copying the Astro dist into `backend/frontend/dist` in stage 2. For local dev, symlink or copy: `ln -s ../../frontend/dist backend/frontend/dist`.

5. **Astro `/graph` route**: `http.FileServer` serves `dist/graph/index.html` when the URL is `/graph/`. The trailing slash matters. Add a redirect in chi: `r.Get("/graph", func(w, r) { http.Redirect(w, r, "/graph/", 301) })`. Same for `/settings`.

---

## Phase 9 — Verification Checklist

**Build:**
- `cd backend && go vet ./... && go build ./...` — zero errors.
- `cd frontend && npm run build` — `dist/` generated with `index.html`, `graph/index.html`, `settings/index.html`.
- `docker build -t weight-tracker:test .` — image builds, under 35 MB.

**API smoke test (curl):**
```bash
# Start
docker run --rm -p 8080:8080 -e DB_CONNECTION=sqlite -e DB_DATABASE=/tmp/w.db weight-tracker:test &

# Add record → expect 201
curl -s -X POST http://localhost:8080/api/records \
  -H 'Content-Type: application/json' \
  -d '{"weight_measurement":75.5,"height":175,"hip_measurement":95,"gender":"male"}' | jq .bmi
# expect: 24.5

# Duplicate → expect 409
curl -s -X POST http://localhost:8080/api/records \
  -H 'Content-Type: application/json' \
  -d '{"weight_measurement":76.0}' | jq .error

# Get records → expect count=1
curl -s "http://localhost:8080/api/records?filter=all" | jq '.stats.count'

# Static file serving
curl -s http://localhost:8080/ | grep -i "Weight Tracker"
curl -s http://localhost:8080/graph/ | grep -i "Progress"
```

**Functional parity:**
- [ ] Manual add: timestamp auto-set to now UTC, unit = kg
- [ ] Duplicate add within same second: 409 / red banner shown in UI
- [ ] Graph page: all 4 filters work, stats correct, Chart.js renders, table shows BMI/BRI
- [ ] Settings: last 20 records displayed
- [ ] CSV import: valid rows imported, duplicates silently skipped, per-row errors reported with line numbers
- [ ] Template download: correct headers, `Content-Disposition` attachment
- [ ] MariaDB: connect with existing `docker-compose.yaml` env vars, existing data visible
