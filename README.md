# Work Search

A local log of submitted job applications and Texas Workforce Commission (TWC) work search activities. One Go program, one SQLite file.

> **Important:** This app collects no personal information, telemetry, or analytics, and makes no external network requests. Everything stays on your machine in the local SQLite database (`data/worksearch.db`), and your Name and Social Security # entered for PDF export are never saved.

![Work Search](screen-shot.png)

## Features

- **Weekly Work Search Log**: Tracks Sunday–Saturday weeks in `America/Chicago` against a configurable weekly target (default `5`).
- **TWC Claim & Payment Tracking**: Records the claim filing date, whether payment was received, and the payment amount for each week, with a running **Total TWC paid** metric in the toolbar.
- **TWC Form Attributes**: Captures activity type, job type, employer/agency details (name, address/URL, city/state/zip, phone), contact information (person contacted, By Mail, Email, Fax #), results (Application filed, Hired + start date, Not hiring, Other), and personal feedback tracking.
- **TWC PDF Export**: Click **Export TWC PDF** on any week to populate the official TWC Work Search Activity Log (`work-search-log-twc.pdf`, Form BN900E) with that week's entries, automatically paginating every 5 activities across multiple pages.
- **Privacy-First Name & SSN**: Name and Social Security # are prompted on export and printed directly onto the downloaded PDF without being saved to the database.

## Requirements

- Go 1.26 or newer (`go version`)

## Run

From the repository root:

```
./start.sh
```

Or:

```
go run ./cmd/worksearch
```

Open http://127.0.0.1:8081. The database file is created at `data/worksearch.db` if it does not exist. `data/` is gitignored.

Flags:

```
go run ./cmd/worksearch -addr 127.0.0.1:8081 -db data/worksearch.db
```

`./start.sh` listens on `0.0.0.0:8081` and uses `data/worksearch.db`.

Stop it with Ctrl+C. The SQLite file keeps the log.

Templates and CSS are compiled into the process. A restart is required after template or CSS changes because they are compiled into the process.

## Tests

```
go test ./internal/...
```
