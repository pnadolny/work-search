# Work Search

A local log of job applications and Texas Workforce Commission (TWC) work-search activity. This app was vibe coded.

- Logs each activity with a date, activity type, job type, employer details, how you contacted them, and the result.
- Groups entries into Sunday–Saturday weeks and shows whether you hit a weekly target (default 5).
- Lets you add, edit, and delete activities, and mark feedback received.
- Records each week's claim filing date, whether payment arrived, and the amount, plus a running total of TWC paid.
- Exports a week to the official TWC Work Search Activity Log PDF, five activities per page.
- Asks for name and Social Security number only at export time and prints them on the PDF without saving them.
- Stores everything in a local SQLite file and makes no network requests.

> **Important:** This app collects no personal information, telemetry, or analytics, and makes no external network requests. Everything stays on your machine in the local SQLite database (`data/worksearch.db`), and your Name and Social Security # entered for PDF export are never saved.

> **Disclaimer:** Use this app at your own risk. It is not an official TWC tool. TWC can audit your work search log at any time, and you are responsible for the accuracy of what you record and submit. A filled PDF does not guarantee that a week will be accepted.

![Work Search](screen-shot.png)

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
