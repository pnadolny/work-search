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
  CHECK (
    (feedback_received = 0 AND feedback_on IS NULL) OR
    (feedback_received = 1 AND feedback_on IS NOT NULL)
  )
);

CREATE INDEX IF NOT EXISTS applications_applied_on ON applications(applied_on);

CREATE TABLE IF NOT EXISTS settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  weekly_target INTEGER NOT NULL CHECK (weekly_target >= 1)
);

INSERT OR IGNORE INTO settings (id, weekly_target) VALUES (1, 5);
`

// Application is one submitted application. Dates are YYYY-MM-DD civil dates.
type Application struct {
	ID               int64
	AppliedOn        string
	Company          string
	FeedbackReceived bool
	FeedbackOn       string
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
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Add inserts an application. today fills feedback_on when feedback was received and no date was given.
func (s *Store) Add(a Application, today string) (int64, error) {
	if err := validate(&a, today); err != nil {
		return 0, err
	}
	res, err := s.db.Exec(
		`INSERT INTO applications (applied_on, company, feedback_received, feedback_on) VALUES (?, ?, ?, ?)`,
		a.AppliedOn, a.Company, boolInt(a.FeedbackReceived), nullDate(a.FeedbackOn),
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
		`UPDATE applications SET applied_on = ?, company = ?, feedback_received = ?, feedback_on = ? WHERE id = ?`,
		a.AppliedOn, a.Company, boolInt(a.FeedbackReceived), nullDate(a.FeedbackOn), a.ID,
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

// Get loads one application.
func (s *Store) Get(id int64) (Application, error) {
	row := s.db.QueryRow(
		`SELECT id, applied_on, company, feedback_received, feedback_on FROM applications WHERE id = ?`, id,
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
		`SELECT id, applied_on, company, feedback_received, feedback_on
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

// Target is the weekly application goal. The default row is 5.
func (s *Store) Target() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT weekly_target FROM settings WHERE id = 1`).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("settings missing")
	}
	return n, err
}

// SetTarget stores a positive weekly goal. It does not change application rows.
func (s *Store) SetTarget(n int) error {
	if n < 1 {
		return invalid("Weekly target must be a positive integer.")
	}
	_, err := s.db.Exec(
		`INSERT INTO settings (id, weekly_target) VALUES (1, ?)
		 ON CONFLICT(id) DO UPDATE SET weekly_target = excluded.weekly_target`, n,
	)
	return err
}

func validate(a *Application, today string) error {
	a.Company = strings.TrimSpace(a.Company)
	a.AppliedOn = strings.TrimSpace(a.AppliedOn)
	a.FeedbackOn = strings.TrimSpace(a.FeedbackOn)
	if a.Company == "" {
		return invalid("Company is required.")
	}
	if _, err := week.Parse(a.AppliedOn); err != nil {
		return invalid("Enter a real application date (YYYY-MM-DD).")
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
	err := row.Scan(&a.ID, &a.AppliedOn, &a.Company, &received, &feedback)
	if err != nil {
		return Application{}, err
	}
	a.FeedbackReceived = received == 1
	if feedback.Valid {
		a.FeedbackOn = feedback.String
	}
	return a, nil
}
