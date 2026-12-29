package ebet

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Workspace is one programme's whole record, saved as one JSON file.
//
// Attendance, payments, expenses, headcounts and wage rows are append-only:
// nothing is edited or deleted. A correction is a new entry that names the
// entry it supersedes (or voids it), and both stay in the file and on screen.
// Totals are always worked out again from the entries that nothing supersedes,
// so the order corrections were made in cannot change a total.
type Workspace struct {
	Version       int                `json:"version"`
	Provider      string             `json:"provider"`
	Enterprises   []Enterprise       `json:"enterprises"`
	Headcounts    []Headcount        `json:"headcounts"`
	Agreements    []Agreement        `json:"agreements"` // every revision
	Attendance    []Attendance       `json:"attendance"`
	Payments      []Payment          `json:"payments"`
	Expenses      []Expense          `json:"expenses"`
	Wages         []WageRow          `json:"wages"`
	Confirmations []WageConfirmation `json:"confirmations"`
}

type Enterprise struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	RecordedAt string `json:"recordedAt"`
}

// Headcount is the number of regular employees on a day, for the s.25 cap.
type Headcount struct {
	Seq        int    `json:"seq"`
	Enterprise string `json:"enterprise"`
	AsOf       string `json:"asOf"`
	Regular    int    `json:"regular"`
	Supersedes int    `json:"supersedes,omitempty"`
	RecordedAt string `json:"recordedAt"`
}

// RateStep is the agreed daily allowance (or wage) from a day on.
type RateStep struct {
	From  string   `json:"from"`
	Daily Centavos `json:"daily"`
}

// Competency is one unit of the training plan with its hours at each site.
type Competency struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	SchoolMinutes int    `json:"schoolMinutes"`
	PlantMinutes  int    `json:"plantMinutes"`
}

// Agreement is one revision of a trainee's training agreement. A change is a
// new revision with a reason; earlier revisions stay in the file.
type Agreement struct {
	ID              string       `json:"id"`
	Rev             int          `json:"rev"`
	RecordedAt      string       `json:"recordedAt"`
	Reason          string       `json:"reason,omitempty"`
	Trainee         string       `json:"trainee"`
	BirthDate       string       `json:"birthDate"`
	Enterprise      string       `json:"enterprise"`
	Type            ProgramType  `json:"type"`
	Qualification   string       `json:"qualification"`
	RegistrationRef string       `json:"registrationRef"`
	Start           string       `json:"start"`
	End             string       `json:"end"`
	LegacyRA7686    bool         `json:"legacyRA7686"`
	CertExpiry      string       `json:"certExpiry,omitempty"`
	WageArea        string       `json:"wageArea"`
	WageClass       string       `json:"wageClass"`
	AllowanceDays   string       `json:"allowanceDays"` // "all" or "plant"
	Rates           []RateStep   `json:"rates"`
	Plan            []Competency `json:"plan"`
}

const (
	SiteSchool = "school"
	SitePlant  = "plant"
)

type Attendance struct {
	Seq        int    `json:"seq"`
	Agreement  string `json:"agreement"`
	Date       string `json:"date"` // the day trained, as stated by the person recording
	Site       string `json:"site"`
	Minutes    int    `json:"minutes"`
	Competency string `json:"competency,omitempty"`
	Note       string `json:"note,omitempty"`
	Supersedes int    `json:"supersedes,omitempty"`
	Void       bool   `json:"void,omitempty"`
	RecordedAt string `json:"recordedAt"` // set by the tool, never typed
}

type Payment struct {
	Seq        int      `json:"seq"`
	Agreement  string   `json:"agreement"`
	PeriodFrom string   `json:"periodFrom"`
	PeriodTo   string   `json:"periodTo"`
	Amount     Centavos `json:"amount"`
	PaidOn     string   `json:"paidOn"`
	Reference  string   `json:"reference,omitempty"`
	Supersedes int      `json:"supersedes,omitempty"`
	Void       bool     `json:"void,omitempty"`
	RecordedAt string   `json:"recordedAt"`
}

type Expense struct {
	Seq        int      `json:"seq"`
	Date       string   `json:"date"`
	Category   string   `json:"category"`
	Amount     Centavos `json:"amount"`
	Note       string   `json:"note,omitempty"`
	Supersedes int      `json:"supersedes,omitempty"`
	Void       bool     `json:"void,omitempty"`
	RecordedAt string   `json:"recordedAt"`
}

// New is an empty workspace holding the seeded wage table.
func New() *Workspace {
	return &Workspace{Version: 1, Wages: SeedWages()}
}

// Normalise puts nil slices back to empty ones after loading.
func (w *Workspace) Normalise() {
	if w.Version == 0 {
		w.Version = 1
	}
	if w.Enterprises == nil {
		w.Enterprises = []Enterprise{}
	}
	if w.Headcounts == nil {
		w.Headcounts = []Headcount{}
	}
	if w.Agreements == nil {
		w.Agreements = []Agreement{}
	}
	if w.Attendance == nil {
		w.Attendance = []Attendance{}
	}
	if w.Payments == nil {
		w.Payments = []Payment{}
	}
	if w.Expenses == nil {
		w.Expenses = []Expense{}
	}
	if w.Wages == nil {
		w.Wages = []WageRow{}
	}
	if w.Confirmations == nil {
		w.Confirmations = []WageConfirmation{}
	}
}

func stamp(now time.Time) string { return now.UTC().Format(time.RFC3339) }
func today(now time.Time) string { return now.Format(ISO) }

// ---------- superseding ----------

type entry interface {
	seq() int
	sup() int
	void() bool
}

func (a Attendance) seq() int   { return a.Seq }
func (a Attendance) sup() int   { return a.Supersedes }
func (a Attendance) void() bool { return a.Void }
func (p Payment) seq() int      { return p.Seq }
func (p Payment) sup() int      { return p.Supersedes }
func (p Payment) void() bool    { return p.Void }
func (e Expense) seq() int      { return e.Seq }
func (e Expense) sup() int      { return e.Supersedes }
func (e Expense) void() bool    { return e.Void }
func (h Headcount) seq() int    { return h.Seq }
func (h Headcount) sup() int    { return h.Supersedes }
func (h Headcount) void() bool  { return false }

// Effective is every entry that no other entry supersedes, voids excluded.
// It depends only on which entries exist, not on the order they were added.
func Effective[T entry](all []T) []T {
	gone := map[int]bool{}
	for _, e := range all {
		if e.sup() != 0 {
			gone[e.sup()] = true
		}
	}
	out := []T{}
	for _, e := range all {
		if !gone[e.seq()] && !e.void() {
			out = append(out, e)
		}
	}
	return out
}

// Superseded maps an entry to the entry that replaced it.
func Superseded[T entry](all []T) map[int]int {
	out := map[int]int{}
	for _, e := range all {
		if e.sup() != 0 {
			out[e.sup()] = e.seq()
		}
	}
	return out
}

func nextSeq[T entry](all []T) int {
	n := 0
	for _, e := range all {
		if e.seq() > n {
			n = e.seq()
		}
	}
	return n + 1
}

// checkSupersede refuses a correction of an entry that does not exist, that
// was already corrected, or that belongs to another agreement.
func checkSupersede[T entry](all []T, target int, sameOwner func(T) bool) error {
	if target == 0 {
		return nil
	}
	for _, e := range all {
		if e.sup() == target {
			return fmt.Errorf("entry %d was already corrected by entry %d: correct that one instead", target, e.seq())
		}
	}
	for _, e := range all {
		if e.seq() == target {
			if e.void() {
				return fmt.Errorf("entry %d is a void and cannot be corrected", target)
			}
			if sameOwner != nil && !sameOwner(e) {
				return fmt.Errorf("entry %d belongs to a different agreement", target)
			}
			return nil
		}
	}
	return fmt.Errorf("there is no entry %d to correct", target)
}

func findSeq[T entry](all []T, s int) (T, bool) {
	for _, e := range all {
		if e.seq() == s {
			return e, true
		}
	}
	var zero T
	return zero, false
}

// ---------- enterprises and headcount ----------

// AddEnterprise refuses a name that is the same as an existing one once case,
// spaces and punctuation are removed.
func (w *Workspace) AddEnterprise(name string, now time.Time) (Enterprise, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Enterprise{}, errors.New("an enterprise needs a name")
	}
	for _, e := range w.Enterprises {
		if Fold(e.Name) == Fold(name) {
			return Enterprise{}, fmt.Errorf("%q is already on the list as %q", name, e.Name)
		}
	}
	e := Enterprise{ID: fmt.Sprintf("EN-%03d", len(w.Enterprises)+1), Name: name, RecordedAt: stamp(now)}
	w.Enterprises = append(w.Enterprises, e)
	return e, nil
}

func (w *Workspace) Enterprise(id string) (Enterprise, bool) {
	for _, e := range w.Enterprises {
		if e.ID == id {
			return e, true
		}
	}
	return Enterprise{}, false
}

func (w *Workspace) AddHeadcount(h Headcount, now time.Time) (Headcount, error) {
	if _, ok := w.Enterprise(h.Enterprise); !ok {
		return h, fmt.Errorf("no enterprise %q", h.Enterprise)
	}
	if _, err := ParseDay(h.AsOf); err != nil {
		return h, err
	}
	if h.AsOf > today(now) {
		return h, fmt.Errorf("a headcount as of %s is in the future: record it on the day", h.AsOf)
	}
	if h.Regular < 0 || h.Regular > 1_000_000 {
		return h, fmt.Errorf("%d is not a number of regular employees", h.Regular)
	}
	if err := checkSupersede(w.Headcounts, h.Supersedes, func(o Headcount) bool { return o.Enterprise == h.Enterprise }); err != nil {
		return h, err
	}
	h.Seq, h.RecordedAt = nextSeq(w.Headcounts), stamp(now)
	w.Headcounts = append(w.Headcounts, h)
	return h, nil
}

// ---------- agreements ----------

// Current is the latest revision of every agreement, in ID order.
func (w *Workspace) Current() []Agreement {
	latest := map[string]Agreement{}
	for _, a := range w.Agreements {
		if a.Rev > latest[a.ID].Rev {
			latest[a.ID] = a
		}
	}
	out := make([]Agreement, 0, len(latest))
	for _, a := range latest {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *Workspace) Agreement(id string) (Agreement, bool) {
	for _, a := range w.Current() {
		if a.ID == id {
			return a, true
		}
	}
	return Agreement{}, false
}

// Revisions is how many times an agreement has been recorded.
func (w *Workspace) Revisions(id string) int {
	n := 0
	for _, a := range w.Agreements {
		if a.ID == id {
			n++
		}
	}
	return n
}

// MaxDaily is the largest daily rate accepted. No real allowance or minimum
// wage comes near it, and it keeps every day's exact sums inside int64: a
// 13-digit typo overflowed the floor into a wrong figure.
const MaxDaily = Centavos(1_000_000_00)

func checkDaily(c Centavos) error {
	if c > MaxDaily {
		return fmt.Errorf("PHP %s a day is over PHP %s: check the amount for a typo", c, MaxDaily)
	}
	return nil
}

// ParseRates reads one step per line: "YYYY-MM-DD amount".
func ParseRates(text string) ([]RateStep, error) {
	var out []RateStep
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		d, amt, ok := strings.Cut(line, " ")
		if !ok {
			return nil, fmt.Errorf("rate line %d %q: write the start date, a space, then the daily amount", i+1, line)
		}
		if _, err := ParseDay(d); err != nil {
			return nil, fmt.Errorf("rate line %d: %w", i+1, err)
		}
		c, err := ParseCentavos(amt)
		if err == nil {
			err = checkDaily(c)
		}
		if err != nil {
			return nil, fmt.Errorf("rate line %d: %w", i+1, err)
		}
		out = append(out, RateStep{From: d, Daily: c})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].From < out[j].From })
	for i := 1; i < len(out); i++ {
		if out[i].From == out[i-1].From {
			return nil, fmt.Errorf("two rates start on %s", out[i].From)
		}
	}
	return out, nil
}

// FormatRates writes the lines ParseRates reads.
func FormatRates(rs []RateStep) string {
	var b strings.Builder
	for _, r := range rs {
		fmt.Fprintf(&b, "%s %s\n", r.From, r.Daily)
	}
	return b.String()
}

// ParsePlan reads one competency per line: "CODE | title | school hours | plant hours".
func ParsePlan(text string) ([]Competency, error) {
	out := []Competency{}
	seen := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) != 4 {
			return nil, fmt.Errorf("plan line %d %q: write code | title | school hours | plant hours", i+1, line)
		}
		c := Competency{Code: strings.TrimSpace(parts[0]), Title: strings.TrimSpace(parts[1])}
		if c.Code == "" {
			return nil, fmt.Errorf("plan line %d has no code", i+1)
		}
		if seen[Fold(c.Code)] {
			return nil, fmt.Errorf("plan line %d: code %q is already in the plan", i+1, c.Code)
		}
		seen[Fold(c.Code)] = true
		var err error
		if c.SchoolMinutes, err = ParseMinutes(parts[2]); err != nil {
			return nil, fmt.Errorf("plan line %d, school hours: %w", i+1, err)
		}
		if c.PlantMinutes, err = ParseMinutes(parts[3]); err != nil {
			return nil, fmt.Errorf("plan line %d, plant hours: %w", i+1, err)
		}
		out = append(out, c)
	}
	return out, nil
}

// FormatPlan writes the lines ParsePlan reads.
func FormatPlan(ps []Competency) string {
	var b strings.Builder
	for _, c := range ps {
		fmt.Fprintf(&b, "%s | %s | %s | %s\n", c.Code, c.Title, FormatMinutes(c.SchoolMinutes), FormatMinutes(c.PlantMinutes))
	}
	return b.String()
}

// lastDay is the last day of a period of n months from start.
func lastDay(start time.Time, months int) time.Time {
	return AddMonths(start, months).AddDate(0, 0, -1)
}

// validateAgreement applies the RA 12063 limits a programme can be refused on.
func (w *Workspace) validateAgreement(a *Agreement) error {
	a.Trainee = strings.TrimSpace(a.Trainee)
	a.Qualification = strings.TrimSpace(a.Qualification)
	if a.Trainee == "" {
		return errors.New("the agreement needs the trainee's name")
	}
	birth, err := ParseDay(a.BirthDate)
	if err != nil {
		return fmt.Errorf("birth date: %w", err)
	}
	if _, ok := w.Enterprise(a.Enterprise); !ok {
		return errors.New("choose the partner enterprise")
	}
	if a.Qualification == "" {
		return errors.New("the agreement needs the qualification trained for")
	}
	start, err := ParseDay(a.Start)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	end, err := ParseDay(a.End)
	if err != nil {
		return fmt.Errorf("end: %w", err)
	}
	if end.Before(start) {
		return fmt.Errorf("the agreement ends on %s, before it starts on %s", a.End, a.Start)
	}
	if limit := lastDay(start, ProgramMaxMonths); end.After(limit) {
		return fmt.Errorf("%s: a programme starting %s can run to %s at the latest (%s)", RuleProgramMax.Text, a.Start, day(limit), RuleProgramMax.Source)
	}
	switch a.Type {
	case General:
		if limit := lastDay(start, GeneralMaxMonths); end.After(limit) {
			return fmt.Errorf("%s: starting %s it can run to %s at the latest (%s)", RuleGeneralMax.Text, a.Start, day(limit), RuleGeneralMax.Source)
		}
	case Apprenticeship:
		if age := AgeOn(birth, start); age < ApprenticeMinAge {
			return fmt.Errorf("%s: this trainee is %d on %s (%s)", RuleApprentice18.Text, age, a.Start, RuleApprentice18.Source)
		}
	case Upskilling:
	default:
		return errors.New("choose the programme type: General EBET, Apprenticeship or Upskilling")
	}
	if a.LegacyRA7686 {
		if _, err := ParseDay(a.CertExpiry); err != nil {
			return fmt.Errorf("a programme registered under RA 7686 needs its registration certificate expiry: %w", err)
		}
	} else {
		a.CertExpiry = ""
	}
	region, err := WageRegion(a.WageArea)
	if err != nil {
		return err
	}
	table := NewWageTable(w.Wages, w.Confirmations)
	a.WageClass = strings.TrimSpace(a.WageClass)
	if a.Type != General || a.WageClass != "" {
		canon, ok := table.CanonicalClass(region, a.WageClass)
		if !ok {
			return fmt.Errorf("the wage table has no class %q for %s: choose one of its classes, or add the class's rate under Wage table first", a.WageClass, region)
		}
		a.WageClass = canon
	}
	if a.AllowanceDays == "" {
		a.AllowanceDays = "all"
	}
	if a.AllowanceDays != "all" && a.AllowanceDays != "plant" {
		return fmt.Errorf("%q is not a choice of allowance days", a.AllowanceDays)
	}
	if len(a.Rates) == 0 || a.Rates[0].From > a.Start {
		return fmt.Errorf("give the agreed daily allowance in force on the start day, %s", a.Start)
	}
	if a.Plan == nil {
		a.Plan = []Competency{}
	}
	return nil
}

// SaveAgreement records a new agreement (empty ID) or a new revision of one.
// The warnings name things the change leaves behind: a look-alike trainee
// name, or attendance logged against a competency the plan no longer has.
func (w *Workspace) SaveAgreement(a Agreement, now time.Time) (Agreement, []string, error) {
	var warnings []string
	if err := w.validateAgreement(&a); err != nil {
		return a, nil, err
	}
	if a.ID == "" {
		for _, o := range w.Current() {
			if Fold(o.Trainee) == Fold(a.Trainee) {
				if o.BirthDate == a.BirthDate {
					return a, nil, fmt.Errorf("%s already has agreement %s (as %q, same birth date): amend that one, or check this is a different person", a.Trainee, o.ID, o.Trainee)
				}
				warnings = append(warnings, fmt.Sprintf("%q looks like %q on %s, with a different birth date: check they are two people", a.Trainee, o.Trainee, o.ID))
			}
		}
		a.ID = fmt.Sprintf("AG-%03d", len(w.Current())+1)
		a.Rev = 1
		a.Reason = strings.TrimSpace(a.Reason)
	} else {
		old, ok := w.Agreement(a.ID)
		if !ok {
			return a, nil, fmt.Errorf("no agreement %s", a.ID)
		}
		a.Reason = strings.TrimSpace(a.Reason)
		if a.Reason == "" {
			return a, nil, errors.New("say why the agreement is being changed: the earlier version is kept beside it")
		}
		a.Rev = old.Rev + 1
		codes := map[string]bool{}
		for _, c := range a.Plan {
			codes[c.Code] = true
		}
		lost := map[string]int{}
		for _, e := range Effective(w.Attendance) {
			if e.Agreement == a.ID && e.Competency != "" && !codes[e.Competency] {
				lost[e.Competency]++
			}
		}
		for code, n := range lost {
			warnings = append(warnings, fmt.Sprintf("%d attendance entries are logged against %s, which the new plan does not have: they now count as not assigned", n, code))
		}
		sort.Strings(warnings)
	}
	a.RecordedAt = stamp(now)
	w.Agreements = append(w.Agreements, a)
	return a, warnings, nil
}

// ---------- attendance ----------

func (w *Workspace) AddAttendance(e Attendance, now time.Time) (Attendance, error) {
	ag, ok := w.Agreement(e.Agreement)
	if !ok {
		return e, fmt.Errorf("no agreement %q", e.Agreement)
	}
	if err := checkSupersede(w.Attendance, e.Supersedes, func(o Attendance) bool { return o.Agreement == e.Agreement }); err != nil {
		return e, err
	}
	if e.Void {
		if e.Supersedes == 0 {
			return e, errors.New("a void names the entry it cancels")
		}
		old, _ := findSeq(w.Attendance, e.Supersedes)
		e.Date, e.Site, e.Minutes, e.Competency = old.Date, old.Site, 0, ""
		if strings.TrimSpace(e.Note) == "" {
			return e, errors.New("say why the entry is cancelled")
		}
	} else {
		if _, err := ParseDay(e.Date); err != nil {
			return e, err
		}
		if e.Date > today(now) {
			return e, fmt.Errorf("%s is after today (%s): attendance is logged for days already trained", e.Date, today(now))
		}
		if e.Site != SiteSchool && e.Site != SitePlant {
			return e, errors.New("choose where the training happened: school or plant")
		}
		if e.Minutes <= 0 {
			return e, errors.New("hours must be more than zero: to cancel an entry, void it")
		}
		if e.Competency != "" {
			found := ""
			for _, c := range ag.Plan {
				if Fold(c.Code) == Fold(e.Competency) {
					found = c.Code
				}
			}
			if found == "" {
				return e, fmt.Errorf("%q is not a competency in %s's plan", e.Competency, ag.ID)
			}
			e.Competency = found
		}
		total := e.Minutes
		for _, o := range Effective(w.Attendance) {
			if o.Agreement == e.Agreement && o.Date == e.Date && o.Seq != e.Supersedes {
				total += o.Minutes
			}
		}
		if total > 24*60 {
			return e, fmt.Errorf("that makes %s on %s: more than a day", FormatMinutes(total), e.Date)
		}
	}
	e.Seq, e.RecordedAt = nextSeq(w.Attendance), stamp(now)
	w.Attendance = append(w.Attendance, e)
	return e, nil
}

// ---------- payments and expenses ----------

func (w *Workspace) AddPayment(p Payment, now time.Time) (Payment, error) {
	if _, ok := w.Agreement(p.Agreement); !ok {
		return p, fmt.Errorf("no agreement %q", p.Agreement)
	}
	if err := checkSupersede(w.Payments, p.Supersedes, func(o Payment) bool { return o.Agreement == p.Agreement }); err != nil {
		return p, err
	}
	if p.Void {
		if p.Supersedes == 0 || strings.TrimSpace(p.Reference) == "" {
			return p, errors.New("a void names the payment it cancels and says why in the reference")
		}
		old, _ := findSeq(w.Payments, p.Supersedes)
		p.PeriodFrom, p.PeriodTo, p.PaidOn, p.Amount = old.PeriodFrom, old.PeriodTo, old.PaidOn, 0
	} else {
		for _, d := range []string{p.PeriodFrom, p.PeriodTo, p.PaidOn} {
			if _, err := ParseDay(d); err != nil {
				return p, err
			}
		}
		if p.PeriodTo < p.PeriodFrom {
			return p, errors.New("the pay period ends before it starts")
		}
		if p.PaidOn > today(now) {
			return p, fmt.Errorf("paid on %s is after today: record a payment once it is made", p.PaidOn)
		}
		if p.Amount <= 0 {
			return p, errors.New("a payment is more than zero: to cancel one, void it")
		}
	}
	p.Seq, p.RecordedAt = nextSeq(w.Payments), stamp(now)
	w.Payments = append(w.Payments, p)
	return p, nil
}

func (w *Workspace) AddExpense(x Expense, now time.Time) (Expense, error) {
	if err := checkSupersede(w.Expenses, x.Supersedes, nil); err != nil {
		return x, err
	}
	if x.Void {
		if x.Supersedes == 0 || strings.TrimSpace(x.Note) == "" {
			return x, errors.New("a void names the expense it cancels and says why")
		}
		old, _ := findSeq(w.Expenses, x.Supersedes)
		x.Date, x.Category, x.Amount = old.Date, old.Category, 0
	} else {
		if _, err := ParseDay(x.Date); err != nil {
			return x, err
		}
		if x.Date > today(now) {
			return x, errors.New("an expense is recorded once incurred, not ahead of time")
		}
		if strings.TrimSpace(x.Category) == "" {
			return x, errors.New("say what the expense was for")
		}
		if x.Amount <= 0 {
			return x, errors.New("an expense is more than zero")
		}
	}
	x.Seq, x.RecordedAt = nextSeq(w.Expenses), stamp(now)
	w.Expenses = append(w.Expenses, x)
	return x, nil
}

// ---------- wage table ----------

func wageSeqs(rows []WageRow) (next int, gone map[int]bool) {
	gone = map[int]bool{}
	for _, r := range rows {
		if r.Seq >= next {
			next = r.Seq + 1
		}
		if r.Supersedes != 0 {
			gone[r.Supersedes] = true
		}
	}
	return next, gone
}

// AddWage records a rate (or corrects one, with Supersedes). A class typed a
// different way from an existing one takes the existing spelling.
func (w *Workspace) AddWage(r WageRow, now time.Time) (WageRow, error) {
	next, gone := wageSeqs(w.Wages)
	if r.Supersedes != 0 {
		if gone[r.Supersedes] {
			return r, fmt.Errorf("wage row %d was already corrected", r.Supersedes)
		}
		found := false
		for _, o := range w.Wages {
			found = found || o.Seq == r.Supersedes
		}
		if !found {
			return r, fmt.Errorf("there is no wage row %d", r.Supersedes)
		}
	}
	if own, err := WageRegion(r.Region); err != nil || own != r.Region {
		return r, fmt.Errorf("%q is not a region with its own wage orders", r.Region)
	}
	r.Class = strings.TrimSpace(r.Class)
	if r.Class == "" || r.Class == MarkerClass {
		return r, errors.New("name the class of employer the rate is for")
	}
	r.Class, _ = NewWageTable(w.Wages, w.Confirmations).CanonicalClass(r.Region, r.Class)
	if _, err := ParseDay(r.From); err != nil {
		return r, err
	}
	if r.Daily <= 0 {
		return r, errors.New("give the daily minimum wage")
	}
	if err := checkDaily(r.Daily); err != nil {
		return r, err
	}
	r.WageOrder = strings.TrimSpace(r.WageOrder)
	if r.WageOrder == "" {
		return r, errors.New("name the wage order the rate comes from, so it can be checked")
	}
	r.Range = ""
	r.Seq, r.RecordedAt = next, stamp(now)
	if strings.TrimSpace(r.RecordedBy) == "" {
		r.RecordedBy = "operator"
	}
	w.Wages = append(w.Wages, r)
	return r, nil
}

// ConfirmWage records that a named person read a row against its wage order.
// A marker, a superseded row, or a row with no wage order named cannot be confirmed.
func (w *Workspace) ConfirmWage(seq int, by string, now time.Time) error {
	by = strings.TrimSpace(by)
	if by == "" {
		return errors.New("type the name of the person confirming the rate")
	}
	_, gone := wageSeqs(w.Wages)
	for _, r := range w.Wages {
		if r.Seq != seq {
			continue
		}
		switch {
		case gone[seq]:
			return fmt.Errorf("wage row %d was corrected: confirm the row that replaced it", seq)
		case r.Class == MarkerClass:
			return errors.New("a marker holds no rate to confirm: add your class's rate from the wage order")
		case r.WageOrder == "":
			return errors.New("this row names no wage order: correct it with the wage order's name, then confirm the new row")
		}
		for _, c := range w.Confirmations {
			if c.Seq == seq {
				return fmt.Errorf("wage row %d was already confirmed by %s", seq, c.By)
			}
		}
		w.Confirmations = append(w.Confirmations, WageConfirmation{Seq: seq, By: by, RecordedAt: stamp(now)})
		return nil
	}
	return fmt.Errorf("there is no wage row %s", strconv.Itoa(seq))
}
