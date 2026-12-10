package week

import (
	"testing"
	"time"
)

func TestSundayBoundsAcrossYearBoundary(t *testing.T) {
	// 2026-01-01 is a Thursday, so that week starts in 2025.
	cases := []struct {
		date, sunday, saturday string
	}{
		{"2025-12-28", "2025-12-28", "2026-01-03"},
		{"2025-12-31", "2025-12-28", "2026-01-03"},
		{"2026-01-01", "2025-12-28", "2026-01-03"},
		{"2026-01-03", "2025-12-28", "2026-01-03"},
		{"2026-01-04", "2026-01-04", "2026-01-10"},
	}
	for _, tc := range cases {
		sunday, saturday, err := Bounds(tc.date)
		if err != nil {
			t.Fatalf("Bounds(%s): %v", tc.date, err)
		}
		if sunday != tc.sunday || saturday != tc.saturday {
			t.Fatalf("Bounds(%s) = %s .. %s, want %s .. %s", tc.date, sunday, saturday, tc.sunday, tc.saturday)
		}
	}
}

func TestBoundsAcrossDaylightSaving(t *testing.T) {
	// US clocks spring forward on 2026-03-08, which is a Sunday.
	sunday, saturday, err := Bounds("2026-03-09")
	if err != nil {
		t.Fatal(err)
	}
	if sunday != "2026-03-08" || saturday != "2026-03-14" {
		t.Fatalf("got %s .. %s", sunday, saturday)
	}
}

func TestCivilDateUsesChicago(t *testing.T) {
	// 05:30 UTC on 1 January is still 31 December in Chicago (CST, UTC−6).
	late := time.Date(2026, 1, 1, 5, 30, 0, 0, time.UTC)
	if got := CivilDate(late); got != "2025-12-31" {
		t.Fatalf("CivilDate = %s, want 2025-12-31", got)
	}
	midnight := time.Date(2026, 1, 1, 6, 0, 0, 0, time.UTC)
	if got := CivilDate(midnight); got != "2026-01-01" {
		t.Fatalf("CivilDate = %s, want 2026-01-01", got)
	}
}

func TestParseRejectsImpossibleDates(t *testing.T) {
	for _, s := range []string{"", "2026-02-29", "2026-13-01", "2026-00-10", "01-02-2026", "2026-1-01", "2026-03-18T00:00:00Z"} {
		if _, err := Parse(s); err == nil {
			t.Fatalf("Parse(%q) succeeded", s)
		}
	}
	if _, err := Parse("2028-02-29"); err != nil {
		t.Fatal(err)
	}
}
