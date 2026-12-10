package pdf

import (
	"bytes"
	"testing"

	"work-search/internal/store"
)

func sampleApp(i int) store.Application {
	return store.Application{
		ID:                   int64(i),
		AppliedOn:            "2026-03-16",
		Company:              "Acme Software Corp",
		Activity:             "Applied for job",
		JobType:              "Senior Go Engineer",
		EmployerAddress:      "123 Main Street Suite 400",
		EmployerCityStateZip: "Frisco, TX 75034",
		EmployerPhone:        "972-555-0199",
		PersonContacted:      "Alex Smith",
		ContactByMail:        i%2 == 0,
		ContactEmail:         true,
		ContactFax:           i%3 == 0,
		ResultHired:          i == 1,
		StartDate: func() string {
			if i == 1 {
				return "2026-04-01"
			}
			return ""
		}(),
		ResultNotHiring:        i == 2,
		ResultApplicationFiled: true,
		ResultOther:            i == 4,
	}
}

func TestPopulateSingleAndMultiPage(t *testing.T) {
	// 0 applications -> 1 page with header
	out0, err := Populate("Jane Doe", "123-45-6789", "2026-03-15", "2026-03-21", 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out0, []byte("%PDF-1.7")) {
		t.Fatalf("missing PDF header")
	}

	// 5 applications -> 1 page
	apps5 := make([]store.Application, 5)
	for i := range apps5 {
		apps5[i] = sampleApp(i + 1)
	}
	out5, err := Populate("Jane Doe", "123-45-6789", "2026-03-15", "2026-03-21", 5, apps5)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out5, []byte("startxref")) {
		t.Fatalf("missing startxref")
	}

	// 7 applications -> 2 pages
	apps7 := make([]store.Application, 7)
	for i := range apps7 {
		apps7[i] = sampleApp(i + 1)
	}
	out7, err := Populate("Jane Doe", "123-45-6789", "2026-03-15", "2026-03-21", 5, apps7)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out7, []byte("/Count 2 ")) {
		t.Fatalf("expected 2 pages in /Pages object")
	}
}
