package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tesda-dual-training-enterprise-based/internal/ebet"
)

const maxBodyBytes = 1 << 20

// Server wires the local interface and the JSON API over one Store. Every
// figure the interface shows is worked out here, in Go, from the tested
// package; the page only draws it.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time // "today" is taken at the moment of each request
}

func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/allowance", s.handleAllowance)
	s.mux.HandleFunc("GET /api/hours", s.handleHours)
	s.mux.HandleFunc("GET /api/monitoring", s.handleMonitoring)
	s.mux.HandleFunc("GET /api/monitoring.csv", s.handleMonitoringCSV)
	s.mux.HandleFunc("GET /api/claim", s.handleClaim)
	s.mux.HandleFunc("POST /api/enterprise", s.handleEnterprise)
	s.mux.HandleFunc("POST /api/headcount", s.handleHeadcount)
	s.mux.HandleFunc("POST /api/agreement", s.handleAgreement)
	s.mux.HandleFunc("POST /api/attendance", s.handleAttendance)
	s.mux.HandleFunc("POST /api/payment", s.handlePayment)
	s.mux.HandleFunc("POST /api/expense", s.handleExpense)
	s.mux.HandleFunc("POST /api/wage", s.handleWage)
	s.mux.HandleFunc("POST /api/wage/confirm", s.handleConfirm)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type agreementView struct {
	ebet.Agreement
	Revisions int    `json:"revisions"`
	RatesText string `json:"ratesText"`
	PlanText  string `json:"planText"`
}

type wageView struct {
	ebet.WageRow
	SupersededBy int    `json:"supersededBy,omitempty"`
	ConfirmedBy  string `json:"confirmedBy,omitempty"`
}

type stateResponse struct {
	Today       string                 `json:"today"`
	DataFile    string                 `json:"dataFile"`
	Provider    string                 `json:"provider"`
	Regions     []ebet.Region          `json:"regions"`
	Classes     map[string][]string    `json:"classes"`
	Enterprises []ebet.Enterprise      `json:"enterprises"`
	Headcounts  []ebet.Headcount       `json:"headcounts"`
	Agreements  []agreementView        `json:"agreements"`
	History     []ebet.Agreement       `json:"history"`
	Attendance  []ebet.Attendance      `json:"attendance"`
	Payments    []ebet.Payment         `json:"payments"`
	Expenses    []ebet.Expense         `json:"expenses"`
	Wages       []wageView             `json:"wages"`
	Superseded  map[string]map[int]int `json:"superseded"`
	Rules       []ebet.Rule            `json:"rules"`
	Notice      string                 `json:"notice"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.now().Format(ebet.ISO), DataFile: s.store.Path(), Regions: ebet.Regions,
		Classes: map[string][]string{}, Notice: ebet.LayoutNotice,
		Rules: []ebet.Rule{ebet.RuleGeneralMax, ebet.RuleProgramMax, ebet.RuleApprentice18, ebet.RuleFloor75, ebet.RuleOvertime,
			ebet.RuleApprenticeDay, ebet.RuleApprenticeWeek, ebet.RuleGeneralDay, ebet.RuleMinorOvertime, ebet.RuleMinorWeek,
			ebet.RuleYearlyIncrease, ebet.RuleUpskillWage, ebet.RuleGeneralAllowance, ebet.RuleCap, ebet.RuleDeduction, ebet.RuleTransitory},
	}
	s.store.Read(func(ws *ebet.Workspace) {
		table := ebet.NewWageTable(ws.Wages, ws.Confirmations)
		for _, reg := range ebet.Regions {
			if reg.Follows == "" {
				out.Classes[reg.Code] = append([]string{}, table.Classes(reg.Code)...)
			}
		}
		out.Provider = ws.Provider
		out.Enterprises, out.Headcounts = ws.Enterprises, ws.Headcounts
		out.History, out.Attendance, out.Payments, out.Expenses = ws.Agreements, ws.Attendance, ws.Payments, ws.Expenses
		out.Agreements = []agreementView{}
		for _, a := range ws.Current() {
			out.Agreements = append(out.Agreements, agreementView{a, ws.Revisions(a.ID), ebet.FormatRates(a.Rates), ebet.FormatPlan(a.Plan)})
		}
		confirmed := map[int]string{}
		for _, c := range ws.Confirmations {
			confirmed[c.Seq] = c.By
		}
		gone := map[int]int{}
		for _, row := range ws.Wages {
			if row.Supersedes != 0 {
				gone[row.Supersedes] = row.Seq
			}
		}
		out.Wages = []wageView{}
		for _, row := range ws.Wages {
			out.Wages = append(out.Wages, wageView{row, gone[row.Seq], confirmed[row.Seq]})
		}
		out.Superseded = map[string]map[int]int{
			"attendance": ebet.Superseded(ws.Attendance), "payments": ebet.Superseded(ws.Payments),
			"expenses": ebet.Superseded(ws.Expenses), "headcounts": ebet.Superseded(ws.Headcounts),
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAllowance(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var res ebet.AllowanceResult
	var err error
	s.store.Read(func(ws *ebet.Workspace) { res, err = ws.AllowanceCheck(q.Get("agreement"), q.Get("from"), q.Get("to")) })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleHours(w http.ResponseWriter, r *http.Request) {
	var res ebet.HoursMap
	var err error
	s.store.Read(func(ws *ebet.Workspace) { res, err = ws.Hours(r.URL.Query().Get("agreement")) })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) monitoring(r *http.Request) (ebet.Report, error) {
	q := r.URL.Query()
	var res ebet.Report
	var err error
	s.store.Read(func(ws *ebet.Workspace) { res, err = ws.Monitoring(q.Get("from"), q.Get("to")) })
	return res, err
}

func (s *Server) handleMonitoring(w http.ResponseWriter, r *http.Request) {
	res, err := s.monitoring(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMonitoringCSV(w http.ResponseWriter, r *http.Request) {
	res, err := s.monitoring(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	// The filename carries dates only, never a trainee's name.
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ebet-monitoring-%s-to-%s.csv"`, res.From, res.To))
	_ = ebet.WriteMonitoringCSV(w, res)
}

func (s *Server) handleClaim(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	year, err := strconv.Atoi(strings.TrimSpace(q.Get("year")))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a year", q.Get("year")))
		return
	}
	var dle ebet.Centavos
	if strings.TrimSpace(q.Get("directLabor")) != "" {
		if dle, err = ebet.ParseCentavos(q.Get("directLabor")); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("direct labour expenses: %w", err))
			return
		}
	}
	var res ebet.Claim
	s.store.Read(func(ws *ebet.Workspace) { res, err = ws.IncentiveClaim(year, dle, q.Get("allowances") == "1") })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---------- writes ----------

// write decodes the body into in, runs fn under the store's write, and
// answers with whatever fn returned. Nothing is saved if fn fails.
func write[T any](s *Server, w http.ResponseWriter, r *http.Request, fn func(ws *ebet.Workspace, in T, now time.Time) (any, error)) {
	var in T
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out any
	now := s.now()
	if err := s.store.Write(func(ws *ebet.Workspace) error {
		var err error
		out, err = fn(ws, in, now)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func money(field, raw string) (ebet.Centavos, error) {
	c, err := ebet.ParseCentavos(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", field, err)
	}
	return c, nil
}

func (s *Server) handleEnterprise(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Name string `json:"name"`
	}, now time.Time) (any, error) {
		return ws.AddEnterprise(in.Name, now)
	})
}

func (s *Server) handleHeadcount(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Enterprise string `json:"enterprise"`
		AsOf       string `json:"asOf"`
		Regular    string `json:"regular"`
		Supersedes int    `json:"supersedes"`
	}, now time.Time) (any, error) {
		n, err := strconv.Atoi(strings.TrimSpace(in.Regular))
		if err != nil {
			return nil, fmt.Errorf("%q is not a whole number of regular employees", in.Regular)
		}
		return ws.AddHeadcount(ebet.Headcount{Enterprise: in.Enterprise, AsOf: in.AsOf, Regular: n, Supersedes: in.Supersedes}, now)
	})
}

type agreementRequest struct {
	ID              string           `json:"id"`
	Reason          string           `json:"reason"`
	Trainee         string           `json:"trainee"`
	BirthDate       string           `json:"birthDate"`
	Enterprise      string           `json:"enterprise"`
	Type            ebet.ProgramType `json:"type"`
	Qualification   string           `json:"qualification"`
	RegistrationRef string           `json:"registrationRef"`
	Start           string           `json:"start"`
	End             string           `json:"end"`
	LegacyRA7686    bool             `json:"legacyRA7686"`
	CertExpiry      string           `json:"certExpiry"`
	WageArea        string           `json:"wageArea"`
	WageClass       string           `json:"wageClass"`
	AllowanceDays   string           `json:"allowanceDays"`
	RatesText       string           `json:"ratesText"`
	PlanText        string           `json:"planText"`
}

func (s *Server) handleAgreement(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in agreementRequest, now time.Time) (any, error) {
		rates, err := ebet.ParseRates(in.RatesText)
		if err != nil {
			return nil, err
		}
		plan, err := ebet.ParsePlan(in.PlanText)
		if err != nil {
			return nil, err
		}
		a := ebet.Agreement{ID: strings.TrimSpace(in.ID), Reason: in.Reason, Trainee: in.Trainee, BirthDate: in.BirthDate,
			Enterprise: in.Enterprise, Type: in.Type, Qualification: in.Qualification, RegistrationRef: strings.TrimSpace(in.RegistrationRef),
			Start: in.Start, End: in.End, LegacyRA7686: in.LegacyRA7686, CertExpiry: in.CertExpiry, WageArea: in.WageArea,
			WageClass: in.WageClass, AllowanceDays: in.AllowanceDays, Rates: rates, Plan: plan}
		saved, warnings, err := ws.SaveAgreement(a, now)
		if err != nil {
			return nil, err
		}
		if warnings == nil {
			warnings = []string{}
		}
		return map[string]any{"agreement": saved, "warnings": warnings}, nil
	})
}

func (s *Server) handleAttendance(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Agreement  string `json:"agreement"`
		Date       string `json:"date"`
		Site       string `json:"site"`
		Hours      string `json:"hours"`
		Competency string `json:"competency"`
		Note       string `json:"note"`
		Supersedes int    `json:"supersedes"`
		Void       bool   `json:"void"`
	}, now time.Time) (any, error) {
		e := ebet.Attendance{Agreement: in.Agreement, Date: in.Date, Site: in.Site, Competency: strings.TrimSpace(in.Competency),
			Note: strings.TrimSpace(in.Note), Supersedes: in.Supersedes, Void: in.Void}
		if !in.Void {
			m, err := ebet.ParseMinutes(in.Hours)
			if err != nil {
				return nil, err
			}
			e.Minutes = m
		}
		return ws.AddAttendance(e, now)
	})
}

func (s *Server) handlePayment(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Agreement  string `json:"agreement"`
		PeriodFrom string `json:"periodFrom"`
		PeriodTo   string `json:"periodTo"`
		Amount     string `json:"amount"`
		PaidOn     string `json:"paidOn"`
		Reference  string `json:"reference"`
		Supersedes int    `json:"supersedes"`
		Void       bool   `json:"void"`
	}, now time.Time) (any, error) {
		p := ebet.Payment{Agreement: in.Agreement, PeriodFrom: in.PeriodFrom, PeriodTo: in.PeriodTo, PaidOn: in.PaidOn,
			Reference: strings.TrimSpace(in.Reference), Supersedes: in.Supersedes, Void: in.Void}
		if !in.Void {
			c, err := money("amount", in.Amount)
			if err != nil {
				return nil, err
			}
			p.Amount = c
		}
		return ws.AddPayment(p, now)
	})
}

func (s *Server) handleExpense(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Date       string `json:"date"`
		Category   string `json:"category"`
		Amount     string `json:"amount"`
		Note       string `json:"note"`
		Supersedes int    `json:"supersedes"`
		Void       bool   `json:"void"`
	}, now time.Time) (any, error) {
		x := ebet.Expense{Date: in.Date, Category: strings.TrimSpace(in.Category), Note: strings.TrimSpace(in.Note), Supersedes: in.Supersedes, Void: in.Void}
		if !in.Void {
			c, err := money("amount", in.Amount)
			if err != nil {
				return nil, err
			}
			x.Amount = c
		}
		return ws.AddExpense(x, now)
	})
}

func (s *Server) handleWage(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Region     string `json:"region"`
		Class      string `json:"class"`
		From       string `json:"from"`
		Daily      string `json:"daily"`
		WageOrder  string `json:"wageOrder"`
		Source     string `json:"source"`
		Note       string `json:"note"`
		Supersedes int    `json:"supersedes"`
		By         string `json:"by"`
	}, now time.Time) (any, error) {
		c, err := money("daily minimum wage", in.Daily)
		if err != nil {
			return nil, err
		}
		return ws.AddWage(ebet.WageRow{Region: in.Region, Class: in.Class, From: in.From, Daily: c, WageOrder: in.WageOrder,
			Source: strings.TrimSpace(in.Source), Note: strings.TrimSpace(in.Note), Supersedes: in.Supersedes, RecordedBy: in.By}, now)
	})
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Seq int    `json:"seq"`
		By  string `json:"by"`
	}, now time.Time) (any, error) {
		if err := ws.ConfirmWage(in.Seq, in.By, now); err != nil {
			return nil, err
		}
		return map[string]int{"confirmed": in.Seq}, nil
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(ws *ebet.Workspace, in struct {
		Provider string `json:"provider"`
	}, now time.Time) (any, error) {
		ws.Provider = strings.TrimSpace(in.Provider)
		return map[string]string{"provider": ws.Provider}, nil
	})
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("the request was empty")
		}
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
