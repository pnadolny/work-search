package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"work-search/internal/store"
	"work-search/internal/week"
)

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "worksearch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	srv.Now = func() time.Time {
		return time.Date(2026, 3, 18, 9, 0, 0, 0, week.Chicago)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, base, path string, vals url.Values) string {
	t.Helper()
	resp, err := http.PostForm(base+path, vals)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode >= 400 {
		t.Fatalf("POST %s: %d\n%s", path, resp.StatusCode, body)
	}
	return string(body)
}

func get(t *testing.T, raw string) string {
	t.Helper()
	resp, err := http.Get(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode >= 400 {
		t.Fatalf("GET %s: %d\n%s", raw, resp.StatusCode, body)
	}
	return string(body)
}

func TestHomeShowsWeekCount(t *testing.T) {
	ts := newTest(t)
	empty := get(t, ts.URL+"/")
	for _, want := range []string{
		"Work Search",
		"Job applications",
		"This week",
		"0 / 5",
		">short<",
		"No applications yet.",
		`data-sunday="2026-03-15"`,
		`value="2026-03-18"`,
	} {
		if !strings.Contains(empty, want) {
			t.Errorf("empty home missing %q", want)
		}
	}

	added := post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2026-03-16"},
		"company":    {"Current Co"},
	})
	if !strings.Contains(added, "Application added.") || !strings.Contains(added, `data-ms="2500"`) || !strings.Contains(added, "history.replaceState") {
		t.Fatal("missing success banner")
	}
	post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2026-03-10"},
		"company":    {"Older Co"},
	})
	post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2025-12-31"},
		"company":    {"Year Co"},
	})

	home := get(t, ts.URL+"/")
	for _, want := range []string{
		"Current Co",
		"Older Co",
		"Year Co",
		"1 / 5",
		">short<",
		"This week",
		`data-sunday="2026-03-15"`,
		`data-sunday="2026-03-08"`,
		`data-sunday="2025-12-28"`,
	} {
		if !strings.Contains(home, want) {
			t.Errorf("home missing %q", want)
		}
	}
	current := strings.Index(home, `data-sunday="2026-03-15"`)
	older := strings.Index(home, `data-sunday="2026-03-08"`)
	year := strings.Index(home, `data-sunday="2025-12-28"`)
	if current < 0 || older < current || year < older {
		t.Fatalf("week order current=%d older=%d year=%d", current, older, year)
	}
	if strings.Count(home, "This week") != 2 {
		t.Fatalf("This week count = %d, want 2 (toolbar label and week tag)", strings.Count(home, "This week"))
	}
}

func TestEditFeedbackAndDelete(t *testing.T) {
	ts := newTest(t)
	post(t, ts.URL, "/applications", url.Values{
		"applied_on":        {"2026-03-16"},
		"company":           {"Acme"},
		"feedback_received": {"on"},
		"feedback_on":       {"2026-03-20"},
	})
	page := get(t, ts.URL+"/")
	if !strings.Contains(page, "Acme") || !strings.Contains(page, "2026-03-20") {
		t.Fatalf("missing feedback date:\n%s", page)
	}

	cleared := post(t, ts.URL, "/applications/1", url.Values{
		"applied_on": {"2026-03-16"},
		"company":    {"Acme"},
	})
	if strings.Contains(cleared, "2026-03-20") {
		t.Fatal("feedback date was not cleared")
	}
	if !strings.Contains(cleared, "Application updated.") || !strings.Contains(cleared, `data-ms="2500"`) {
		t.Fatal("missing success banner")
	}

	filled := post(t, ts.URL, "/applications/1", url.Values{
		"applied_on":        {"2026-03-16"},
		"company":           {"Acme"},
		"feedback_received": {"on"},
	})
	if !strings.Contains(filled, ">2026-03-18<") {
		t.Fatal("checking feedback with no date did not fill today")
	}

	edit := get(t, ts.URL+"/?edit=1")
	if !strings.Contains(edit, ">Save<") || !strings.Contains(edit, `value="Acme"`) {
		t.Fatal("edit row did not replace the application")
	}
	updated := post(t, ts.URL, "/applications/1", url.Values{
		"applied_on": {"2026-03-17"},
		"company":    {"Updated Co"},
	})
	if !strings.Contains(updated, "Updated Co") || strings.Contains(updated, ">Acme<") {
		t.Fatal("edit did not save")
	}

	confirm := get(t, ts.URL+"/?confirm=1")
	if !strings.Contains(confirm, "Delete this application?") {
		t.Fatal("delete did not ask for confirmation")
	}
	gone := post(t, ts.URL, "/applications/1/delete", nil)
	if strings.Contains(gone, "Updated Co") {
		t.Fatal("application was not deleted")
	}
	if !strings.Contains(gone, "0 / 5") || !strings.Contains(gone, "Application deleted.") {
		t.Fatal("delete did not refresh the week count")
	}
}

func TestTargetChangesCountLabel(t *testing.T) {
	ts := newTest(t)
	post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2026-03-16"},
		"company":    {"Acme"},
	})
	page := post(t, ts.URL, "/settings", url.Values{"weekly_target": {"1"}})
	if !strings.Contains(page, "1 / 1") || !strings.Contains(page, ">met<") {
		t.Fatalf("target did not change the count:\n%s", page)
	}
	if !strings.Contains(page, "Acme") || !strings.Contains(page, "2026-03-16") {
		t.Fatal("target update rewrote the application")
	}
	bad := post(t, ts.URL, "/settings", url.Values{"weekly_target": {"0"}})
	if !strings.Contains(bad, "Weekly target must be a positive integer.") || !strings.Contains(bad, `data-ms="8000"`) {
		t.Fatal("missing target error banner")
	}
	if !strings.Contains(bad, "1 / 1") {
		t.Fatal("rejected target was stored")
	}
}

func TestRejectsInvalidApplication(t *testing.T) {
	ts := newTest(t)
	badDate := post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2026-02-31"},
		"company":    {"Acme"},
	})
	if !strings.Contains(badDate, "Enter a real application date") || !strings.Contains(badDate, `data-ms="8000"`) {
		t.Fatal("missing date error")
	}
	empty := post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2026-03-16"},
		"company":    {"   "},
	})
	if !strings.Contains(empty, "Company is required.") {
		t.Fatal("missing company error")
	}
	if strings.Contains(empty, "Acme") {
		t.Fatal("invalid application was stored")
	}
}

func TestStaticCSS(t *testing.T) {
	ts := newTest(t)
	body := get(t, ts.URL+"/static/app.css")
	if !strings.Contains(body, "#3f51b5") || !strings.Contains(body, "#fafafa") {
		t.Fatal("css missing the page colors")
	}
}

func TestTWCFieldsAndPDFExport(t *testing.T) {
	ts := newTest(t)
	page := post(t, ts.URL, "/applications", url.Values{
		"applied_on":               {"2026-03-16"},
		"company":                  {"Acme Corp"},
		"activity":                 {"Interviewed"},
		"job_type":                 {"Software Engineer"},
		"employer_address":         {"123 Main St"},
		"employer_city_state_zip":  {"Frisco, TX 75034"},
		"employer_phone":           {"972-555-0100"},
		"person_contacted":         {"Alex Smith"},
		"contact_email":            {"on"},
		"result_application_filed": {"on"},
	})
	for _, want := range []string{
		"Interviewed",
		"Software Engineer",
		"123 Main St",
		"Frisco, TX 75034",
		"972-555-0100",
		"Alex Smith",
		`data-export-week="2026-03-15"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page missing %q", want)
		}
	}

	// Toggle feedback via dedicated endpoint without clearing TWC fields.
	afterFB := post(t, ts.URL, "/applications/1/feedback", url.Values{
		"feedback_received": {"on"},
	})
	if !strings.Contains(afterFB, ">2026-03-18<") || !strings.Contains(afterFB, "Interviewed") {
		t.Fatal("feedback endpoint did not preserve TWC fields or set feedback date")
	}

	resp, err := http.PostForm(ts.URL+"/weeks/2026-03-15/pdf", url.Values{
		"claimant_name": {"Jane Doe"},
		"ssn":           {"123-45-6789"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PDF status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type = %q", ct)
	}
	pdfBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pdfBytes), "%PDF-1.7") {
		t.Fatalf("invalid PDF response")
	}

	// Name and SSN must not be persisted.
	afterExport := get(t, ts.URL+"/")
	if strings.Contains(afterExport, "Jane Doe") || strings.Contains(afterExport, "123-45-6789") {
		t.Fatal("name or SSN was persisted after PDF export")
	}
}

func TestWeekClaimAndTotalPaid(t *testing.T) {
	ts := newTest(t)

	saved := post(t, ts.URL, "/weeks/2026-03-15/claim", url.Values{
		"claim_filed_on":   {"2026-03-22"},
		"payment_received": {"on"},
		"payment_amount":   {"564.50"},
	})
	for _, want := range []string{
		"TWC claim saved.",
		"Filed 2026-03-22",
		"Paid $564.50",
		"$564.50<small>Total TWC paid</small>",
	} {
		if !strings.Contains(saved, want) {
			t.Errorf("saved page missing %q", want)
		}
	}

	// Saving a claim for an older week with 0 applications still displays that week and sums Total TWC paid.
	older := post(t, ts.URL, "/weeks/2026-03-08/claim", url.Values{
		"claim_filed_on":   {"2026-03-15"},
		"payment_received": {"on"},
		"payment_amount":   {"500"},
	})
	for _, want := range []string{
		`data-sunday="2026-03-08"`,
		"Filed 2026-03-15",
		"Paid $500.00",
		"$1064.50<small>Total TWC paid</small>",
	} {
		if !strings.Contains(older, want) {
			t.Errorf("older page missing %q", want)
		}
	}

	// Unchecking payment clears the amount for that week and updates the total.
	unchecked := post(t, ts.URL, "/weeks/2026-03-15/claim", url.Values{
		"claim_filed_on": {"2026-03-22"},
		"payment_amount": {"564.50"},
	})
	if !strings.Contains(unchecked, "Filed 2026-03-22") {
		t.Fatal("claim_filed_on was lost when unchecking payment")
	}
	if strings.Contains(unchecked, "Paid $564.50") {
		t.Fatal("Paid $564.50 badge was not cleared")
	}
	if !strings.Contains(unchecked, "$500.00<small>Total TWC paid</small>") {
		t.Fatal("Total TWC paid did not update to $500.00")
	}

	// Validation errors render an error banner.
	badDate := post(t, ts.URL, "/weeks/2026-03-15/claim", url.Values{
		"claim_filed_on": {"2026-02-31"},
	})
	if !strings.Contains(badDate, `data-ms="8000"`) {
		t.Fatal("expected error banner for invalid claim date")
	}

	badAmount := post(t, ts.URL, "/weeks/2026-03-15/claim", url.Values{
		"payment_received": {"on"},
		"payment_amount":   {"-10"},
	})
	if !strings.Contains(badAmount, `data-ms="8000"`) {
		t.Fatal("expected error banner for negative payment amount")
	}
}

func TestPaidWeekCollapsesByDefault(t *testing.T) {
	ts := newTest(t)

	post(t, ts.URL, "/applications", url.Values{
		"applied_on": {"2026-03-16"},
		"company":    {"Paid Week Co"},
	})
	before := get(t, ts.URL+"/")
	if strings.Contains(before, `class="week current collapsed"`) {
		t.Fatal("unpaid week should not be collapsed")
	}
	if !strings.Contains(before, `data-toggle-week="2026-03-15" aria-expanded="true"`) {
		t.Fatal("unpaid week toggle should be aria-expanded=true")
	}

	paid := post(t, ts.URL, "/weeks/2026-03-15/claim", url.Values{
		"claim_filed_on":   {"2026-03-22"},
		"payment_received": {"on"},
		"payment_amount":   {"577.00"},
	})
	for _, want := range []string{
		`class="week current collapsed"`,
		`data-toggle-week="2026-03-15" aria-expanded="false"`,
		`class="week-claim"`,
		`Paid $577.00`,
		`1 / 5`,
	} {
		if !strings.Contains(paid, want) {
			t.Errorf("paid week missing %q", want)
		}
	}

	// Editing a row inside a paid week keeps that week expanded.
	editing := get(t, ts.URL+"/?edit=1")
	if strings.Contains(editing, `class="week current collapsed"`) {
		t.Fatal("paid week should expand when editing a row inside it")
	}
}
