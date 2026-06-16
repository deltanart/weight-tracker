# Weight Tracker

A personal body-weight tracking app. Log daily measurements, import historical data via CSV, and view progress charts with BMI / BRI calculations.

Built as a Go + Astro rewrite of an earlier Laravel application. The entire app ships as a single statically-linked binary inside a lean Alpine container (~25 MB vs. ~300 MB previously).

---

## Features

- Manual weight entry with optional height, hip circumference, and gender
- BMI and BRI computed automatically from stored measurements
- Progress chart with 30-day / 6-month / 1-year / all-time filters
- CSV bulk import with per-row error reporting and duplicate skipping
- CSV template download
- SQLite (default, zero-config) or MariaDB backend
- No authentication — designed for private/homelab use

---

## Architecture

```
weight-tracker/
├── backend/              Go module (chi router, database/sql)
│   ├── cmd/server/       Binary entry point; embeds Astro dist at build time
│   ├── internal/
│   │   ├── db/           Connection, auto-migration, embedded SQL files
│   │   ├── handlers/     HTTP handlers (records, CSV import, template)
│   │   └── models/       WeightRecord struct, BMI/BRI formulas, JSON serialisation
│   └── .env.example
├── frontend/             Astro 5 + Tailwind CSS 4 (static output)
│   └── src/pages/
│       ├── index.astro   Add Weight
│       ├── graph.astro   Progress chart (Chart.js via CDN)
│       └── settings.astro CSV import + recent records
├── Dockerfile            3-stage build: Node → Go → Alpine runtime
├── docker-compose.yaml
└── build-and-push.sh
```

The production binary serves the Go API at `/api/*` and the embedded Astro static files for all other routes. No Nginx, no Node.js at runtime.

---

## API

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/records` | Add a weight entry |
| `GET` | `/api/records?filter=` | List records (`30days` / `6months` / `1year` / `all`) with stats |
| `GET` | `/api/records/recent` | Last 5 records |
| `GET` | `/api/settings/records` | Last 20 records |
| `POST` | `/api/import` | Import CSV (`csv_file` multipart field) |
| `GET` | `/api/template` | Download the CSV import template |

---

## Configuration

All configuration is via environment variables (or a `.env` file in the backend directory).

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_CONNECTION` | `sqlite` | `sqlite` or `mariadb` |
| `DB_DATABASE` | `./weight.db` | SQLite file path, or MariaDB database name |
| `DB_HOST` | — | MariaDB host |
| `DB_PORT` | — | MariaDB port |
| `DB_USERNAME` | — | MariaDB user |
| `DB_PASSWORD` | — | MariaDB password |
| `PORT` | `8080` | HTTP listen port |

Database migrations run automatically on startup.

---

## Running locally

### Requirements

- Go 1.23+
- Node.js 20+ (frontend build only)

### Steps

```bash
# 1. Build the frontend
cd frontend
npm install
npm run build

# 2. Copy the dist into the Go embed directory
cp -r dist/ ../backend/cmd/server/frontend/dist/

# 3. Configure and run the backend
cd ../backend
cp .env.example .env   # edit if needed
go run ./cmd/server
```

Open `http://localhost:8080`.

For frontend development with hot-reload, the Vite dev server proxies `/api` to `localhost:8080`, so you can run `npm run dev` in `frontend/` while the Go backend runs in another terminal.

---

## Docker

### Build and run (SQLite)

```bash
docker build -t weight-tracker .
docker run --rm -p 8080:8080 \
  -e DB_CONNECTION=sqlite \
  -e DB_DATABASE=/data/weight.db \
  -v $(pwd)/data:/data \
  weight-tracker
```

### docker-compose (MariaDB)

```bash
# Edit DB_PASSWORD and DB_HOST in docker-compose.yaml first
docker compose up -d
```

### Build and push to registry

```bash
./build-and-push.sh
# Override platform: PLATFORMS=linux/amd64,linux/arm64 ./build-and-push.sh
```

---

## CSV import format

```
Weight Date,Weight Measurement,Weight Unit
2006-01-02T15:04:05Z,75.5,kg
2006-01-03T08:00:00Z,75.2,kg
```

- **Weight Date**: RFC 3339 (`2006-01-02T15:04:05Z`) or with milliseconds (`2006-01-02T15:04:05.000Z`)
- **Weight Measurement**: decimal, 0–999.99
- **Weight Unit**: non-empty string (e.g. `kg`)

Duplicate dates are silently skipped. Per-row errors are reported in the import response.

---

## Tech stack

| Layer | Technology |
|-------|-----------|
| Backend | Go 1.23, [chi](https://github.com/go-chi/chi) router |
| Database | SQLite ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), CGO-free) or MariaDB |
| Frontend | [Astro 5](https://astro.build) (static output), [Tailwind CSS 4](https://tailwindcss.com) |
| Charts | [Chart.js 4](https://www.chartjs.org) (CDN) |
| Container | Alpine 3.21, ~25 MB image |
