Build a local work-search log for Texas unemployment. One Go program, one SQLite file, server-rendered HTML. Same shape as a small Cash Book app: no frontend framework, no login, no cloud.

## Product

Name the app Work Search. Page title and header: Work Search. Subtitle: Job applications.

Purpose: keep a log of submitted job applications for a Texas Workforce Commission benefit year. A week starts Sunday and ends Saturday. The home screen is the current week, with a count of applications submitted that week and a target. The weekly target is a setting stored in the database, default 5 (TWC’s non-rural minimum as of the July 2026 rule). Show the week as short when the count is under the target and met when it reaches the target. Past weeks stay listed so a requested log can be read back for the benefit year.

This log records submitted applications only.

## Record

One application has:

- applied_on: civil date (YYYY-MM-DD), the day the application was submitted. Required. Default the add form to today in America/Chicago.
- company: employer name. Required. Trim whitespace. Keep the user’s capitalization.
- feedback_received: boolean, default false. A checkbox.
- feedback_on: civil date, optional. Set only when feedback was received. Clearing the checkbox clears this date. Checking the box with no date fills feedback_on with today.

Sort each week by applied_on, then company, then id.

## Screens

One page.

- Fixed indigo toolbar (#3f51b5), white text, system font, light page background #fafafa. Title, subtitle, and a metric for this week’s count versus the target (for example 3 / 5).
- Under the toolbar, the add form: date, company, feedback checkbox, feedback date, and an Add button.
- Current Sunday–Saturday week first, labeled with the Sunday date and “This week”. Each row shows applied date, company, feedback checkbox, feedback date, Edit, and Delete.
- Older weeks below, newest first, each with its own count versus the target. Include a week only when it has at least one application.
- Edit replaces that row with the same fields and Save / Cancel.
- Delete asks for confirmation in the form (a confirm step on the page, or the button posts only after a second click). Then remove the row.
- A small Settings control sets the weekly target, a positive integer.
- Empty state: the current week is shown with zero applications and the add form.

Flash success and error text through query params notice and err. Render them as banners. Success hides after 2.5s, errors after 8s. A click dismisses a banner. history.replaceState removes those params so refresh does not bring the banner back.

Dates are civil dates in America/Chicago. Store them as YYYY-MM-DD text. Do not store timestamps for these fields.

## Stack

- Go 1.26. Module path work-search.
- SQLite through modernc.org/sqlite only. No CGO and no separate database server.
- Layout:
  - cmd/worksearch/main.go
  - internal/store (schema, queries, tests)
  - internal/web (handlers, embedded templates, embedded CSS, tests)
  - internal/week (Sunday–Saturday bucketing and tests)
  - README.md
  - start.sh
  - .gitignore with data/ and *.db
- Templates and CSS are embedded with go:embed. Static files are served at /static/.
- Forms post to the server. No client framework.
- Default flags: -addr 127.0.0.1:8081 and -db data/worksearch.db. Create the database file if it is missing.
- start.sh cds to its own directory and runs: go run ./cmd/worksearch -addr 0.0.0.0:8081 -db data/worksearch.db
- README says how to run it, that the database is created at data/worksearch.db, that data/ is gitignored, and that a restart is required after template or CSS changes because they are compiled into the process.
- Money is not part of this app. Do not add accounts, payees, or transactions.

## Behavior details

- Validate company non-empty and applied_on as a real civil date. Reject a feedback_on that is set while feedback_received is false, and a feedback_on earlier than applied_on.
- Week bounds: given a date, Sunday is the start and Saturday is the end, in America/Chicago.
- The weekly target applies to every week. Changing it does not rewrite old rows. It only changes the count shown on each week.
- Idempotent schema migration on open: applications table and a settings row for the target.

## Tests

go test ./internal/... must pass.

Cover Sunday week bounds across a year boundary, add and list, feedback checkbox clearing feedback_on, target update, and the home page HTML for a week that shows the count.

## Done when

The server starts with ./start.sh, http://127.0.0.1:8081 shows the current week, an application can be added, edited, and deleted, the feedback checkbox stores and clears its date, and the week count updates against the target.

TWC’s own log also asks for employer address, who you spoke with, the job, and the result, and the required number of contacts depends on the county. This prompt keeps the four fields you named and makes the weekly goal a setting that starts at 5.:wq

