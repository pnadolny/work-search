// Package store is the SQLite log of submitted job applications.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"work-search/internal/week"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

// ValidationError is a rejected application or setting.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(msg string) error { return &ValidationError{Message: msg} }

const schema = `
CREATE TABLE IF NOT EXISTS applications (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  applied_on TEXT NOT NULL,
  company TEXT NOT NULL,
  feedback_received INTEGER NOT NULL DEFAULT 0 CHECK (feedback_received IN (0, 1)),
  feedback_on TEXT,
  activity TEXT NOT NULL DEFAULT 'Applied for job',
  job_type TEXT NOT NULL DEFAULT '',
  employer_address TEXT NOT NULL DEFAULT '',
  employer_city_state_zip TEXT NOT NULL DEFAULT '',
  employer_phone TEXT NOT NULL DEFAULT '',
  person_contacted TEXT NOT NULL DEFAULT '',
  contact_by_mail INTEGER NOT NULL DEFAULT 0 CHECK (contact_by_mail IN (0, 1)),
  contact_email INTEGER NOT NULL DEFAULT 0 CHECK (contact_email IN (0, 1)),
  contact_fax INTEGER NOT NULL DEFAULT 0 CHECK (contact_fax IN (0, 1)),
  result_hired INTEGER NOT NULL DEFAULT 0 CHECK (result_hired IN (0, 1)),
  start_date TEXT,
  result_not_hiring INTEGER NOT NULL DEFAULT 0 CHECK (result_not_hiring IN (0, 1)),
  result_application_filed INTEGER NOT NULL DEFAULT 1 CHECK (result_application_filed IN (0, 1)),
  result_other INTEGER NOT NULL DEFAULT 0 CHECK (result_other IN (0, 1)),
  CHECK (
    (feedback_received = 0 AND feedback_on IS NULL) OR
    (feedback_received = 1 AND feedback_on IS NOT NULL)
  )
);

CREATE INDEX IF NOT EXISTS applications_applied_on ON applications(applied_on);

CREATE TABLE IF NOT EXISTS settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  weekly_target INTEGER NOT NULL CHECK (weekly_target >= 1),
  claimant_name TEXT NOT NULL DEFAULT ''
);

INSERT OR IGNORE INTO settings (id, weekly_target) VALUES (1, 5);

CREATE TABLE IF NOT EXISTS week_claims (
  sunday TEXT PRIMARY KEY,
  claim_filed_on TEXT,
  payment_received INTEGER NOT NULL DEFAULT 0 CHECK (payment_received IN (0, 1)),
  payment_amount_cents INTEGER NOT NULL DEFAULT 0 CHECK (payment_amount_cents >= 0)
);
`

// Application is one work-search activity/application. Dates are YYYY-MM-DD civil dates.
type Application struct {
	ID                     int64
	AppliedOn              string
	Company                string
	FeedbackReceived       bool
	FeedbackOn             string
	Activity               string
	JobType                string
	EmployerAddress        string
	EmployerCityStateZip   string
	EmployerPhone          string
	PersonContacted        string
	ContactByMail          bool
	ContactEmail           bool
	ContactFax             bool
	ResultHired            bool
	StartDate              string
	ResultNotHiring        bool
	ResultApplicationFiled bool
	ResultOther            bool
}

// Settings holds global user configuration.
type Settings struct {
	WeeklyTarget int
	ClaimantName string
}

// WeekClaim records TWC claim filing and payment status for a Sunday-Saturday week.
type WeekClaim struct {
	Sunday             string
	ClaimFiledOn       string
	PaymentReceived    bool
	PaymentAmountCents int64
}

// Store is one SQLite file.
type Store struct {
	db *sql.DB
}

// Open creates the file and schema if needed. Migration is idempotent.
func Open(path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := (&url.URL{
		Scheme:   "file",
		Path:     abs,
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
	}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	for _, stmt := range strings.Split(schema, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("schema: %w", err)
		}
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &Store{db: db}, nil
}

func migrate(db *sql.DB) error {
	appCols, err := tableColumns(db, "applications")
	if err != nil {
		return err
	}
	appMigrations := []struct {
		col string
		ddl string
	}{
		{"activity", "ALTER TABLE applications ADD COLUMN activity TEXT NOT NULL DEFAULT 'Applied for job'"},
		{"job_type", "ALTER TABLE applications ADD COLUMN job_type TEXT NOT NULL DEFAULT ''"},
		{"employer_address", "ALTER TABLE applications ADD COLUMN employer_address TEXT NOT NULL DEFAULT ''"},
		{"employer_city_state_zip", "ALTER TABLE applications ADD COLUMN employer_city_state_zip TEXT NOT NULL DEFAULT ''"},
		{"employer_phone", "ALTER TABLE applications ADD COLUMN employer_phone TEXT NOT NULL DEFAULT ''"},
		{"person_contacted", "ALTER TABLE applications ADD COLUMN person_contacted TEXT NOT NULL DEFAULT ''"},
		{"contact_by_mail", "ALTER TABLE applications ADD COLUMN contact_by_mail INTEGER NOT NULL DEFAULT 0"},
		{"contact_email", "ALTER TABLE applications ADD COLUMN contact_email INTEGER NOT NULL DEFAULT 0"},
		{"contact_fax", "ALTER TABLE applications ADD COLUMN contact_fax INTEGER NOT NULL DEFAULT 0"},
		{"result_hired", "ALTER TABLE applications ADD COLUMN result_hired INTEGER NOT NULL DEFAULT 0"},
		{"start_date", "ALTER TABLE applications ADD COLUMN start_date TEXT"},
		{"result_not_hiring", "ALTER TABLE applications ADD COLUMN result_not_hiring INTEGER NOT NULL DEFAULT 0"},
		{"result_application_filed", "ALTER TABLE applications ADD COLUMN result_application_filed INTEGER NOT NULL DEFAULT 1"},
		{"result_other", "ALTER TABLE applications ADD COLUMN result_other INTEGER NOT NULL DEFAULT 0"},
	}
	for _, m := range appMigrations {
		if !appCols[m.col] {
			if _, err := db.Exec(m.ddl); err != nil {
				return err
			}
		}
	}

	setCols, err := tableColumns(db, "settings")
	if err != nil {
		return err
	}
	if !setCols["claimant_name"] {
		if _, err := db.Exec("ALTER TABLE settings ADD COLUMN claimant_name TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	return nil
}

func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

func (s *Store) Close() error { return s.db.Close() }

// Add inserts an application. today fills feedback_on when feedback was received and no date was given.
func (s *Store) Add(a Application, today string) (int64, error) {
	if err := validate(&a, today); err != nil {
		return 0, err
	}
	res, err := s.db.Exec(
		`INSERT INTO applications (
			applied_on, company, feedback_received, feedback_on,
			activity, job_type, employer_address, employer_city_state_zip, employer_phone,
			person_contacted, contact_by_mail, contact_email, contact_fax,
			result_hired, start_date, result_not_hiring, result_application_filed, result_other
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.AppliedOn, a.Company, boolInt(a.FeedbackReceived), nullDate(a.FeedbackOn),
		a.Activity, a.JobType, a.EmployerAddress, a.EmployerCityStateZip, a.EmployerPhone,
		a.PersonContacted, boolInt(a.ContactByMail), boolInt(a.ContactEmail), boolInt(a.ContactFax),
		boolInt(a.ResultHired), nullDate(a.StartDate), boolInt(a.ResultNotHiring), boolInt(a.ResultApplicationFiled), boolInt(a.ResultOther),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Update replaces an application. today fills feedback_on when feedback was received and no date was given.
func (s *Store) Update(a Application, today string) error {
	if a.ID <= 0 {
		return ErrNotFound
	}
	if err := validate(&a, today); err != nil {
		return err
	}
	res, err := s.db.Exec(
		`UPDATE applications SET
			applied_on = ?, company = ?, feedback_received = ?, feedback_on = ?,
			activity = ?, job_type = ?, employer_address = ?, employer_city_state_zip = ?, employer_phone = ?,
			person_contacted = ?, contact_by_mail = ?, contact_email = ?, contact_fax = ?,
			result_hired = ?, start_date = ?, result_not_hiring = ?, result_application_filed = ?, result_other = ?
		WHERE id = ?`,
		a.AppliedOn, a.Company, boolInt(a.FeedbackReceived), nullDate(a.FeedbackOn),
		a.Activity, a.JobType, a.EmployerAddress, a.EmployerCityStateZip, a.EmployerPhone,
		a.PersonContacted, boolInt(a.ContactByMail), boolInt(a.ContactEmail), boolInt(a.ContactFax),
		boolInt(a.ResultHired), nullDate(a.StartDate), boolInt(a.ResultNotHiring), boolInt(a.ResultApplicationFiled), boolInt(a.ResultOther),
		a.ID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes one application.
func (s *Store) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM applications WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

const selectCols = `id, applied_on, company, feedback_received, feedback_on,
	activity, job_type, employer_address, employer_city_state_zip, employer_phone,
	person_contacted, contact_by_mail, contact_email, contact_fax,
	result_hired, start_date, result_not_hiring, result_application_filed, result_other`

// Get loads one application.
func (s *Store) Get(id int64) (Application, error) {
	row := s.db.QueryRow(
		`SELECT `+selectCols+` FROM applications WHERE id = ?`, id,
	)
	a, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	return a, err
}

// List returns every application ordered by applied_on, company, then id.
func (s *Store) List() ([]Application, error) {
	rows, err := s.db.Query(
		`SELECT ` + selectCols + `
		 FROM applications
		 ORDER BY applied_on, company, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Settings loads the global settings row.
func (s *Store) Settings() (Settings, error) {
	var st Settings
	err := s.db.QueryRow(`SELECT weekly_target, claimant_name FROM settings WHERE id = 1`).Scan(&st.WeeklyTarget, &st.ClaimantName)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, fmt.Errorf("settings missing")
	}
	return st, err
}

// SetSettings stores the weekly goal and claimant name.
func (s *Store) SetSettings(target int, claimantName string) error {
	if target < 1 {
		return invalid("Weekly target must be a positive integer.")
	}
	claimantName = strings.TrimSpace(claimantName)
	_, err := s.db.Exec(
		`INSERT INTO settings (id, weekly_target, claimant_name) VALUES (1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET weekly_target = excluded.weekly_target, claimant_name = excluded.claimant_name`,
		target, claimantName,
	)
	return err
}

// Target is the weekly application goal. The default row is 5.
func (s *Store) Target() (int, error) {
	st, err := s.Settings()
	if err != nil {
		return 0, err
	}
	return st.WeeklyTarget, nil
}

// SetTarget stores a positive weekly goal while preserving claimant_name.
func (s *Store) SetTarget(n int) error {
	st, err := s.Settings()
	if err != nil {
		return err
	}
	return s.SetSettings(n, st.ClaimantName)
}

// ListWeekClaims returns saved TWC claim/payment records keyed by week Sunday.
func (s *Store) ListWeekClaims() (map[string]WeekClaim, error) {
	rows, err := s.db.Query(
		`SELECT sunday, claim_filed_on, payment_received, payment_amount_cents FROM week_claims`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]WeekClaim{}
	for rows.Next() {
		var c WeekClaim
		var filed sql.NullString
		var received int
		if err := rows.Scan(&c.Sunday, &filed, &received, &c.PaymentAmountCents); err != nil {
			return nil, err
		}
		if filed.Valid {
			c.ClaimFiledOn = filed.String
		}
		c.PaymentReceived = received == 1
		out[c.Sunday] = c
	}
	return out, rows.Err()
}

// UpsertWeekClaim saves or clears TWC claim filing and payment info for a week.
func (s *Store) UpsertWeekClaim(c WeekClaim) error {
	sun, _, err := week.Bounds(strings.TrimSpace(c.Sunday))
	if err != nil {
		return invalid("Invalid week date.")
	}
	c.Sunday = sun
	c.ClaimFiledOn = strings.TrimSpace(c.ClaimFiledOn)
	if c.ClaimFiledOn != "" {
		if _, err := week.Parse(c.ClaimFiledOn); err != nil {
			return invalid("Enter a real claim filed date (YYYY-MM-DD).")
		}
	}
	if !c.PaymentReceived {
		c.PaymentAmountCents = 0
	} else if c.PaymentAmountCents < 0 {
		return invalid("Payment amount cannot be negative.")
	}
	if c.ClaimFiledOn == "" && !c.PaymentReceived {
		_, err := s.db.Exec(`DELETE FROM week_claims WHERE sunday = ?`, c.Sunday)
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO week_claims (sunday, claim_filed_on, payment_received, payment_amount_cents)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(sunday) DO UPDATE SET
			claim_filed_on = excluded.claim_filed_on,
			payment_received = excluded.payment_received,
			payment_amount_cents = excluded.payment_amount_cents`,
		c.Sunday, nullDate(c.ClaimFiledOn), boolInt(c.PaymentReceived), c.PaymentAmountCents,
	)
	return err
}

func validate(a *Application, today string) error {
	a.Company = strings.TrimSpace(a.Company)
	a.AppliedOn = strings.TrimSpace(a.AppliedOn)
	a.FeedbackOn = strings.TrimSpace(a.FeedbackOn)
	a.Activity = strings.TrimSpace(a.Activity)
	if a.Activity == "" {
		a.Activity = "Applied for job"
	}
	a.JobType = strings.TrimSpace(a.JobType)
	a.EmployerAddress = strings.TrimSpace(a.EmployerAddress)
	a.EmployerCityStateZip = strings.TrimSpace(a.EmployerCityStateZip)
	a.EmployerPhone = strings.TrimSpace(a.EmployerPhone)
	a.PersonContacted = strings.TrimSpace(a.PersonContacted)
	a.StartDate = strings.TrimSpace(a.StartDate)

	if a.Company == "" {
		return invalid("Company is required.")
	}
	if _, err := week.Parse(a.AppliedOn); err != nil {
		return invalid("Enter a real application date (YYYY-MM-DD).")
	}
	if !a.ResultHired {
		if a.StartDate != "" {
			return invalid("Start date is set but Hired is not checked.")
		}
	} else if a.StartDate != "" {
		if _, err := week.Parse(a.StartDate); err != nil {
			return invalid("Enter a real start date (YYYY-MM-DD).")
		}
		if a.StartDate < a.AppliedOn {
			return invalid("Start date is before the application date.")
		}
	}
	if !a.FeedbackReceived {
		if a.FeedbackOn != "" {
			return invalid("Feedback date is set but feedback was not received.")
		}
		return nil
	}
	if a.FeedbackOn == "" {
		a.FeedbackOn = strings.TrimSpace(today)
	}
	if _, err := week.Parse(a.FeedbackOn); err != nil {
		return invalid("Enter a real feedback date (YYYY-MM-DD).")
	}
	if a.FeedbackOn < a.AppliedOn {
		return invalid("Feedback date is before the application date.")
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullDate(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type scanner interface {
	Scan(dest ...any) error
}

func scan(row scanner) (Application, error) {
	var a Application
	var received int
	var feedback sql.NullString
	var byMail, byEmail, byFax int
	var hired, notHiring, appFiled, other int
	var startDate sql.NullString
	err := row.Scan(
		&a.ID, &a.AppliedOn, &a.Company, &received, &feedback,
		&a.Activity, &a.JobType, &a.EmployerAddress, &a.EmployerCityStateZip, &a.EmployerPhone,
		&a.PersonContacted, &byMail, &byEmail, &byFax,
		&hired, &startDate, &notHiring, &appFiled, &other,
	)
	if err != nil {
		return Application{}, err
	}
	a.FeedbackReceived = received == 1
	if feedback.Valid {
		a.FeedbackOn = feedback.String
	}
	a.ContactByMail = byMail == 1
	a.ContactEmail = byEmail == 1
	a.ContactFax = byFax == 1
	a.ResultHired = hired == 1
	if startDate.Valid {
		a.StartDate = startDate.String
	}
	a.ResultNotHiring = notHiring == 1
	a.ResultApplicationFiled = appFiled == 1
	a.ResultOther = other == 1
	return a, nil
}
