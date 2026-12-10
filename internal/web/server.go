// Package web serves the work-search log.
package web

import (
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"work-search/internal/pdf"
	"work-search/internal/store"
	"work-search/internal/week"
)

//go:embed templates static
var assets embed.FS

// Server renders the log from a Store.
type Server struct {
	Store *store.Store
	// Now overrides the clock in tests. Nil means time.Now.
	Now  func() time.Time
	tmpl *template.Template
}

// New parses the page template.
func New(st *store.Store) (*Server, error) {
	tmpl, err := template.ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Server{Store: st, tmpl: tmpl}, nil
}

// Handler is the HTTP routes.
func (s *Server) Handler() http.Handler {
	static, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("POST /applications", s.create)
	mux.HandleFunc("POST /applications/{id}", s.update)
	mux.HandleFunc("POST /applications/{id}/feedback", s.updateFeedback)
	mux.HandleFunc("POST /applications/{id}/delete", s.remove)
	mux.HandleFunc("POST /settings", s.settings)
	mux.HandleFunc("/weeks/{sunday}/pdf", s.exportPDF)
	return mux
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) today() string { return week.CivilDate(s.now()) }

type appRow struct {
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
	Editing                bool
	Confirming             bool
}

type weekGroup struct {
	Sunday   string
	Saturday string
	Current  bool
	Count    int
	Target   int
	Status   string
	Rows     []appRow
}

type viewData struct {
	Today   string
	Count   int
	Target  int
	Status  string
	Notice  string
	Problem string
	Weeks   []weekGroup
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	data, err := s.view(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, data)
}

func (s *Server) view(r *http.Request) (viewData, error) {
	today := s.today()
	apps, err := s.Store.List()
	if err != nil {
		return viewData{}, err
	}
	st, err := s.Store.Settings()
	if err != nil {
		return viewData{}, err
	}
	weeks, err := groupWeeks(apps, today, st.WeeklyTarget)
	if err != nil {
		return viewData{}, err
	}
	editID := queryID(r, "edit")
	confirmID := queryID(r, "confirm")
	for i := range weeks {
		for j := range weeks[i].Rows {
			id := weeks[i].Rows[j].ID
			if id == editID {
				weeks[i].Rows[j].Editing = true
			} else if id == confirmID {
				weeks[i].Rows[j].Confirming = true
			}
		}
	}
	return viewData{
		Today:   today,
		Count:   weeks[0].Count,
		Target:  st.WeeklyTarget,
		Status:  weeks[0].Status,
		Notice:  r.URL.Query().Get("notice"),
		Problem: r.URL.Query().Get("err"),
		Weeks:   weeks,
	}, nil
}

type bucket struct {
	saturday string
	rows     []appRow
}

func groupWeeks(apps []store.Application, today string, target int) ([]weekGroup, error) {
	sunToday, satToday, err := week.Bounds(today)
	if err != nil {
		return nil, err
	}
	buckets := map[string]*bucket{}
	for _, a := range apps {
		sun, sat, err := week.Bounds(a.AppliedOn)
		if err != nil {
			return nil, err
		}
		b := buckets[sun]
		if b == nil {
			b = &bucket{saturday: sat}
			buckets[sun] = b
		}
		b.rows = append(b.rows, appRow{
			ID:                     a.ID,
			AppliedOn:              a.AppliedOn,
			Company:                a.Company,
			FeedbackReceived:       a.FeedbackReceived,
			FeedbackOn:             a.FeedbackOn,
			Activity:               a.Activity,
			JobType:                a.JobType,
			EmployerAddress:        a.EmployerAddress,
			EmployerCityStateZip:   a.EmployerCityStateZip,
			EmployerPhone:          a.EmployerPhone,
			PersonContacted:        a.PersonContacted,
			ContactByMail:          a.ContactByMail,
			ContactEmail:           a.ContactEmail,
			ContactFax:             a.ContactFax,
			ResultHired:            a.ResultHired,
			StartDate:              a.StartDate,
			ResultNotHiring:        a.ResultNotHiring,
			ResultApplicationFiled: a.ResultApplicationFiled,
			ResultOther:            a.ResultOther,
		})
	}
	// The current week is always shown, including when it has no applications.
	var others []string
	for sun := range buckets {
		if sun != sunToday {
			others = append(others, sun)
		}
	}
	sort.Slice(others, func(i, j int) bool { return others[i] > others[j] })
	out := []weekGroup{makeWeek(sunToday, satToday, buckets[sunToday], target, true)}
	for _, sun := range others {
		b := buckets[sun]
		out = append(out, makeWeek(sun, b.saturday, b, target, false))
	}
	return out, nil
}

func makeWeek(sunday, saturday string, b *bucket, target int, current bool) weekGroup {
	var rows []appRow
	if b != nil {
		rows = b.rows
	}
	count := len(rows)
	return weekGroup{
		Sunday:   sunday,
		Saturday: saturday,
		Current:  current,
		Count:    count,
		Target:   target,
		Status:   weekStatus(count, target),
		Rows:     rows,
	}
}

func weekStatus(count, target int) string {
	if count >= target {
		return "met"
	}
	return "short"
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirect(w, r, "/", "", "The form could not be read.")
		return
	}
	if _, err := s.Store.Add(applicationFromForm(r), s.today()); err != nil {
		s.writeErr(w, r, "/", err)
		return
	}
	redirect(w, r, "/", "Application added.", "")
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		redirect(w, r, "/", "", "Application not found.")
		return
	}
	if err := r.ParseForm(); err != nil {
		redirect(w, r, "/", "", "The form could not be read.")
		return
	}
	a := applicationFromForm(r)
	a.ID = id
	if err := s.Store.Update(a, s.today()); err != nil {
		s.writeErr(w, r, "/?edit="+strconv.FormatInt(id, 10), err)
		return
	}
	redirect(w, r, "/", "Application updated.", "")
}

func (s *Server) updateFeedback(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		redirect(w, r, "/", "", "Application not found.")
		return
	}
	if err := r.ParseForm(); err != nil {
		redirect(w, r, "/", "", "The form could not be read.")
		return
	}
	a, err := s.Store.Get(id)
	if err != nil {
		s.writeErr(w, r, "/", err)
		return
	}
	received := formBool(r.Form.Get("feedback_received"))
	feedbackOn := strings.TrimSpace(r.Form.Get("feedback_on"))
	if !received {
		feedbackOn = ""
	}
	a.FeedbackReceived = received
	a.FeedbackOn = feedbackOn
	if err := s.Store.Update(a, s.today()); err != nil {
		s.writeErr(w, r, "/", err)
		return
	}
	redirect(w, r, "/", "Application updated.", "")
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		redirect(w, r, "/", "", "Application not found.")
		return
	}
	if err := s.Store.Delete(id); err != nil {
		s.writeErr(w, r, "/", err)
		return
	}
	redirect(w, r, "/", "Application deleted.", "")
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirect(w, r, "/", "", "The form could not be read.")
		return
	}
	raw := strings.TrimSpace(r.Form.Get("weekly_target"))
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		redirect(w, r, "/", "", "Weekly target must be a positive integer.")
		return
	}
	if err := s.Store.SetTarget(n); err != nil {
		s.writeErr(w, r, "/", err)
		return
	}
	redirect(w, r, "/", "Weekly target updated.", "")
}

func (s *Server) exportPDF(w http.ResponseWriter, r *http.Request) {
	sundayParam := r.PathValue("sunday")
	sun, sat, err := week.Bounds(sundayParam)
	if err != nil {
		redirect(w, r, "/", "", "Invalid week date.")
		return
	}
	target, err := s.Store.Target()
	if err != nil {
		s.fail(w, err)
		return
	}
	apps, err := s.Store.List()
	if err != nil {
		s.fail(w, err)
		return
	}
	var weekApps []store.Application
	for _, a := range apps {
		aSun, _, err := week.Bounds(a.AppliedOn)
		if err == nil && aSun == sun {
			weekApps = append(weekApps, a)
		}
	}
	claimantName := strings.TrimSpace(r.FormValue("claimant_name"))
	ssn := strings.TrimSpace(r.FormValue("ssn"))
	data, err := pdf.Populate(claimantName, ssn, sun, sat, target, weekApps)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="twc-work-search-log-`+sun+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func applicationFromForm(r *http.Request) store.Application {
	received := formBool(r.Form.Get("feedback_received"))
	feedbackOn := strings.TrimSpace(r.Form.Get("feedback_on"))
	// Unchecking the box clears the date, even if the form still posted the old one.
	if !received {
		feedbackOn = ""
	}
	hired := formBool(r.Form.Get("result_hired"))
	startDate := strings.TrimSpace(r.Form.Get("start_date"))
	if !hired {
		startDate = ""
	}
	return store.Application{
		AppliedOn:              strings.TrimSpace(r.Form.Get("applied_on")),
		Company:                r.Form.Get("company"),
		FeedbackReceived:       received,
		FeedbackOn:             feedbackOn,
		Activity:               r.Form.Get("activity"),
		JobType:                r.Form.Get("job_type"),
		EmployerAddress:        r.Form.Get("employer_address"),
		EmployerCityStateZip:   r.Form.Get("employer_city_state_zip"),
		EmployerPhone:          r.Form.Get("employer_phone"),
		PersonContacted:        r.Form.Get("person_contacted"),
		ContactByMail:          formBool(r.Form.Get("contact_by_mail")),
		ContactEmail:           formBool(r.Form.Get("contact_email")),
		ContactFax:             formBool(r.Form.Get("contact_fax")),
		ResultHired:            hired,
		StartDate:              startDate,
		ResultNotHiring:        formBool(r.Form.Get("result_not_hiring")),
		ResultApplicationFiled: formBool(r.Form.Get("result_application_filed")),
		ResultOther:            formBool(r.Form.Get("result_other")),
	}
}

func formBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "true", "1", "yes":
		return true
	default:
		return false
	}
}

func (s *Server) render(w http.ResponseWriter, data viewData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, "page", data); err != nil {
		log.Printf("render: %v", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	log.Printf("request: %v", err)
	http.Error(w, "Something went wrong.", http.StatusInternalServerError)
}

func (s *Server) writeErr(w http.ResponseWriter, r *http.Request, path string, err error) {
	var v *store.ValidationError
	if errors.As(err, &v) {
		redirect(w, r, path, "", v.Error())
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		redirect(w, r, path, "", "Application not found.")
		return
	}
	s.fail(w, err)
}

func redirect(w http.ResponseWriter, r *http.Request, path, notice, problem string) {
	u, err := url.Parse(path)
	if err != nil {
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	q := u.Query()
	if notice != "" {
		q.Set("notice", notice)
	}
	if problem != "" {
		q.Set("err", problem)
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func queryID(r *http.Request, name string) int64 {
	id, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}
