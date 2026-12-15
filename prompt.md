Build a local work-search log for Texas unemployment. One Go program, one SQLite file, server-rendered HTML. No frontend framework, no login, no cloud, and no personal data collection or external network requests.

## Product

Name the app **Work Search**. Page title: `Work Search`. Header title: `Work Search`, subtitle: `Job applications & TWC log`.

Purpose: keep a log of submitted job applications and Texas Workforce Commission (TWC) work-search activities for a benefit year, track per-week TWC claim filings and payments, and export the official TWC Work Search Activity Log PDF (Form BN900E). A week starts Sunday and ends Saturday in `America/Chicago`. The home screen shows the current week first, with a count of applications submitted that week against a configurable weekly target stored in SQLite (default `5`, TWC’s non-rural minimum as of the July 2026 rule), plus a running **Total TWC paid** metric in the toolbar. Show each week as `short` when under the target and `met` when it reaches the target. Past weeks stay listed (newest first) whenever they have at least one application or a saved TWC claim record.

## Record

### Application (`applications`)

- `applied_on`: civil date (`YYYY-MM-DD`), the day the activity/application was submitted. Required. Default the add form to today in `America/Chicago`.
- `company`: employer/service/agency name. Required. Trim whitespace. Keep the user’s capitalization.
- `activity`: string, default `'Applied for job'` (with datalist suggestions such as `Applied for job`, `Submitted resume`, `Attended job fair`, `Interviewed`, `Used Workforce Center`, `Searched online`).
- `job_type`: role / position, optional.
- `employer_address`: street address or URL, optional.
- `employer_city_state_zip`: city, state, zip, optional.
- `employer_phone`: area code + phone #, optional.
- `person_contacted`: name or `Online`, optional.
- `contact_by_mail`, `contact_email`, `contact_fax`: booleans, default false.
- `result_application_filed`: boolean, default true on add form.
- `result_hired`: boolean, default false.
- `start_date`: civil date (`YYYY-MM-DD`), optional. Valid only when `result_hired` is true, and must not be earlier than `applied_on`. Unchecking Hired clears `start_date`.
- `result_not_hiring`, `result_other`: booleans, default false.
- `feedback_received`: boolean, default false.
- `feedback_on`: civil date (`YYYY-MM-DD`), optional. Set only when `feedback_received` is true, and must not be earlier than `applied_on`. Unchecking clears this date; checking with no date fills `feedback_on` with today.

Sort each week by `applied_on`, then `company`, then `id`.

### Weekly TWC Claim (`week_claims`)

- `sunday`: civil date (`YYYY-MM-DD`), primary key, canonicalized to the Sunday of that week.
- `claim_filed_on`: civil date (`YYYY-MM-DD`), optional. The date the TWC claim for that week was filed.
- `payment_received`: boolean, default false.
- `payment_amount_cents`: integer (`>= 0`), stored in cents, formatted as dollars (`0.00`) in the UI. Unchecking `payment_received` clears `payment_amount_cents` to `0`.
- If both `claim_filed_on` is empty and `payment_received` is false, delete the `week_claims` row.

## Screens

One page.

- Fixed indigo toolbar (`#3f51b5`), white text, system font, light page background `#fafafa`. Title, subtitle, **Total TWC paid** (`$<TotalPaid>`), and **This week** metric (`<count> / <target>`).
- Under the toolbar, the add form grouped into TWC sections (Work Search Activity, Employer / Service / Agency, Contact Information, Results & Feedback) and an **Add** button, followed by a compact **Settings** bar for `weekly_target` (positive integer).
- Current Sunday–Saturday week first, labeled with the Sunday–Saturday range, `This week` tag, `<count> / <target>`, `short`/`met` status, optional `Filed <date>` and `Paid $<amount>` badges, and an **Export TWC PDF** button.
- Below each week header, a compact **TWC Claim** bar (`claim_filed_on`, `payment_received` checkbox, `payment_amount` input, **Save** button) posting to `POST /weeks/{sunday}/claim`.
- Each application row shows date/activity/job type, employer details, contact info/badges, result badges, an inline feedback checkbox/date toggle (`POST /applications/{id}/feedback`), **Edit**, and **Delete**.
- Older weeks below, newest first, each with its own claim bar, count vs. target, and **Export TWC PDF** button.
- **Edit** (`/?edit=<id>`) replaces that row with an inline edit form and **Save** / **Cancel**.
- **Delete** (`/?confirm=<id>`) asks for confirmation inline before posting to `POST /applications/{id}/delete`.
- **Export TWC PDF** opens a modal dialog prompting for **Name** and **Social Security #** (with a note that they are printed on the PDF only and never saved) and posts to `POST /weeks/{sunday}/pdf` to download `twc-work-search-log-<sunday>.pdf`.
- Empty state: the current week is shown with zero applications (`No applications yet.`) and the add form.

Flash success and error text through query params `notice` and `err`. Render them as banners. Success hides after 2.5s, errors after 8s. A click dismisses a banner. `history.replaceState` removes those params so refresh does not bring the banner back.

Dates are civil dates in `America/Chicago`. Store them as `YYYY-MM-DD` text. Do not store timestamps for these fields.

## Stack

- Go 1.26. Module path `work-search`.
- SQLite through `modernc.org/sqlite` only. No CGO and no separate database server.
- Layout:
  - `cmd/worksearch/main.go`
  - `internal/store` (schema, idempotent migrations, queries, tests)
  - `internal/web` (handlers, embedded templates, embedded CSS, tests)
  - `internal/week` (Sunday–Saturday bucketing and tests)
  - `internal/pdf` (embeds `work-search-log-twc.pdf` Form BN900E, populates header + 5-row-per-page overlays with automatic multi-page pagination, tests)
  - `README.md`
  - `start.sh`
  - `.gitignore` with `data/` and `*.db`
- Templates, CSS, and the PDF template are embedded with `go:embed`. Static files are served at `/static/`.
- Forms post to the server. No client framework.
- Default flags: `-addr 127.0.0.1:8081` and `-db data/worksearch.db`. Create the database file if it is missing.
- `start.sh` cds to its own directory and runs: `go run ./cmd/worksearch -addr 0.0.0.0:8081 -db data/worksearch.db`
- `README.md` explains how to run it, that it collects no personal info, that the database is created at `data/worksearch.db`, that `data/` is gitignored, and that a restart is required after template or CSS changes because they are compiled into the process.

## Tests

`go test ./internal/...` must pass.

Cover Sunday week bounds across a year boundary and DST, add/list/feedback/target updates, `week_claims` upsert/clear/validation, TWC PDF single- and multi-page generation, and HTTP tests for the home page, TWC fields, PDF export (verifying Name/SSN are not persisted), and week claim + `Total TWC paid` updates.
