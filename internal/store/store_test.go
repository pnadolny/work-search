package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "worksearch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAddAndList(t *testing.T) {
	s := openTest(t)
	target, err := s.Target()
	if err != nil {
		t.Fatal(err)
	}
	if target != 5 {
		t.Fatalf("default target = %d, want 5", target)
	}
	if _, err := s.Add(Application{AppliedOn: "2026-03-10", Company: "  Beta  "}, "2026-03-18"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(Application{AppliedOn: "2026-03-10", Company: "Alpha"}, "2026-03-18"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(Application{AppliedOn: "2026-03-09", Company: "Acme"}, "2026-03-18"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(Application{Company: "   ", AppliedOn: "2026-03-09"}, "2026-03-18"); err == nil {
		t.Fatal("expected empty company to fail")
	}
	if _, err := s.Add(Application{Company: "Nope", AppliedOn: "2026-02-31"}, "2026-03-18"); err == nil {
		t.Fatal("expected invalid date to fail")
	}
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d", len(got))
	}
	want := []string{"Acme", "Alpha", "Beta"}
	for i, name := range want {
		if got[i].Company != name {
			t.Fatalf("row %d company = %q, want %q", i, got[i].Company, name)
		}
	}
	if got[2].Company != "Beta" {
		t.Fatalf("capitalization was changed: %q", got[2].Company)
	}
}

func TestFeedbackCheckboxClearsFeedbackOn(t *testing.T) {
	s := openTest(t)
	id, err := s.Add(Application{
		AppliedOn:        "2026-03-16",
		Company:          "Acme",
		FeedbackReceived: true,
		FeedbackOn:       "2026-03-20",
	}, "2026-03-18")
	if err != nil {
		t.Fatal(err)
	}
	// Unchecking feedback clears the date. An empty feedback_on is the cleared value.
	if err := s.Update(Application{
		ID:        id,
		AppliedOn: "2026-03-16",
		Company:   "Acme",
	}, "2026-03-18"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.FeedbackReceived || got.FeedbackOn != "" {
		t.Fatalf("feedback not cleared: %+v", got)
	}
}

func TestFeedbackOnFillsTodayWhenChecked(t *testing.T) {
	s := openTest(t)
	id, err := s.Add(Application{
		AppliedOn:        "2026-03-16",
		Company:          "Acme",
		FeedbackReceived: true,
	}, "2026-03-18")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.FeedbackReceived || got.FeedbackOn != "2026-03-18" {
		t.Fatalf("got %+v", got)
	}
}

func TestRejectFeedbackOnWithoutReceived(t *testing.T) {
	s := openTest(t)
	_, err := s.Add(Application{
		AppliedOn:  "2026-03-16",
		Company:    "Acme",
		FeedbackOn: "2026-03-18",
	}, "2026-03-18")
	var v *ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("err = %v", err)
	}
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("stored invalid row: %+v", list)
	}
}

func TestRejectFeedbackBeforeApplied(t *testing.T) {
	s := openTest(t)
	_, err := s.Add(Application{
		AppliedOn:        "2026-03-16",
		Company:          "Acme",
		FeedbackReceived: true,
		FeedbackOn:       "2026-03-15",
	}, "2026-03-18")
	var v *ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("err = %v", err)
	}
}

func TestTargetUpdate(t *testing.T) {
	s := openTest(t)
	id, err := s.Add(Application{AppliedOn: "2026-03-16", Company: "Acme"}, "2026-03-18")
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTarget(0); err == nil {
		t.Fatal("expected target 0 to fail")
	}
	if err := s.SetTarget(3); err != nil {
		t.Fatal(err)
	}
	got, err := s.Target()
	if err != nil {
		t.Fatal(err)
	}
	if got != 3 {
		t.Fatalf("target = %d", got)
	}
	after, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("target update rewrote the row: %+v", after)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("settings rows = %d", n)
	}

	path := filepath.Join(t.TempDir(), "reopen.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.SetTarget(4); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	got, err = second.Target()
	if err != nil {
		t.Fatal(err)
	}
	if got != 4 {
		t.Fatalf("reopened target = %d, want 4", got)
	}
	if err := second.db.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("settings rows after reopen = %d", n)
	}
}

func TestWeekClaims(t *testing.T) {
	s := openTest(t)

	claims, err := s.ListWeekClaims()
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) != 0 {
		t.Fatalf("initial claims = %+v, want empty", claims)
	}

	// Passing a mid-week date canonicalizes to that week's Sunday (2026-03-15).
	if err := s.UpsertWeekClaim(WeekClaim{
		Sunday:             "2026-03-18",
		ClaimFiledOn:       "2026-03-22",
		PaymentReceived:    true,
		PaymentAmountCents: 56400,
	}); err != nil {
		t.Fatal(err)
	}
	claims, err = s.ListWeekClaims()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := claims["2026-03-15"]
	if !ok {
		t.Fatalf("missing canonicalized Sunday 2026-03-15 in %+v", claims)
	}
	if got.ClaimFiledOn != "2026-03-22" || !got.PaymentReceived || got.PaymentAmountCents != 56400 {
		t.Fatalf("got claim = %+v", got)
	}

	// Unchecking payment clears PaymentAmountCents while keeping ClaimFiledOn.
	if err := s.UpsertWeekClaim(WeekClaim{
		Sunday:             "2026-03-15",
		ClaimFiledOn:       "2026-03-22",
		PaymentReceived:    false,
		PaymentAmountCents: 56400,
	}); err != nil {
		t.Fatal(err)
	}
	claims, err = s.ListWeekClaims()
	if err != nil {
		t.Fatal(err)
	}
	got = claims["2026-03-15"]
	if got.PaymentReceived || got.PaymentAmountCents != 0 || got.ClaimFiledOn != "2026-03-22" {
		t.Fatalf("after uncheck = %+v", got)
	}

	// Clearing both ClaimFiledOn and PaymentReceived deletes the row.
	if err := s.UpsertWeekClaim(WeekClaim{Sunday: "2026-03-15"}); err != nil {
		t.Fatal(err)
	}
	claims, err = s.ListWeekClaims()
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) != 0 {
		t.Fatalf("expected row to be deleted, got %+v", claims)
	}

	if err := s.UpsertWeekClaim(WeekClaim{Sunday: "bad-date"}); err == nil {
		t.Fatal("expected invalid sunday to fail")
	}
	if err := s.UpsertWeekClaim(WeekClaim{Sunday: "2026-03-15", ClaimFiledOn: "2026-02-31"}); err == nil {
		t.Fatal("expected invalid claim_filed_on to fail")
	}
	if err := s.UpsertWeekClaim(WeekClaim{Sunday: "2026-03-15", PaymentReceived: true, PaymentAmountCents: -100}); err == nil {
		t.Fatal("expected negative payment amount to fail")
	}
}
