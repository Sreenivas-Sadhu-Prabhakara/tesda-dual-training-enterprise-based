package ebet

import (
	"fmt"
	"sort"
)

// ---------- allowance ----------

// AllowanceDay is one day trained inside the checked period.
type AllowanceDay struct {
	Date            string   `json:"date"`
	SchoolMinutes   int      `json:"schoolMinutes"`
	PlantMinutes    int      `json:"plantMinutes"`
	CountedMinutes  int      `json:"countedMinutes"`
	OvertimeMinutes int      `json:"overtimeMinutes"`
	MinWage         Centavos `json:"minWage"`
	WageRow         int      `json:"wageRow,omitempty"`
	WageOrder       string   `json:"wageOrder,omitempty"`
	Confirmed       bool     `json:"confirmed"`
	Floor           Centavos `json:"floor"`
	AgreedRate      Centavos `json:"agreedRate"`
	Agreed          Centavos `json:"agreed"`
	Problem         string   `json:"problem,omitempty"`
}

// AllowanceResult answers "was this trainee paid what the law and the
// agreement require for these days?" — and says plainly when it cannot.
type AllowanceResult struct {
	Agreement    string         `json:"agreement"`
	Type         ProgramType    `json:"type"`
	From         string         `json:"from"`
	To           string         `json:"to"`
	Status       string         `json:"status"` // no-attendance, cannot-check, short, paid, no-floor-short, no-floor-paid
	Headline     string         `json:"headline"`
	Rule         Rule           `json:"rule"`
	FloorPct     int            `json:"floorPct"`
	Draft        bool           `json:"draft"`
	DraftReasons []string       `json:"draftReasons"`
	Days         []AllowanceDay `json:"days"`
	Required     Centavos       `json:"required"`
	Agreed       Centavos       `json:"agreed"`
	Paid         Centavos       `json:"paid"`
	ShortOfFloor Centavos       `json:"shortOfFloor"`
	ShortOfAgree Centavos       `json:"shortOfAgreed"`
	Counted      []Payment      `json:"counted"`
	Straddling   []Payment      `json:"straddling"`
	BelowFloor   []string       `json:"belowFloor"`
	Warnings     []string       `json:"warnings"`
	Method       []string       `json:"method"`
}

func rateOn(a Agreement, on string) Centavos {
	var r Centavos
	for _, s := range a.Rates {
		if s.From <= on {
			r = s.Daily
		}
	}
	return r
}

func ceilDiv(n, d int64) int64 { return (n + d - 1) / d }

// floorDen is the denominator every day's floor is held over: percent ×
// percent premium × minutes in a standard day. Sums stay exact integers and
// are rounded once, up to the centavo, at the end.
const floorDen = int64(100 * 100 * 480)

// AllowanceCheck works out the floor and the agreed amount for each day
// trained from from to to, and sets them against the payments recorded for
// pay periods lying wholly inside the same dates.
func (w *Workspace) AllowanceCheck(id, from, to string) (AllowanceResult, error) {
	a, ok := w.Agreement(id)
	if !ok {
		return AllowanceResult{}, fmt.Errorf("no agreement %q", id)
	}
	if _, err := ParseDay(from); err != nil {
		return AllowanceResult{}, err
	}
	if _, err := ParseDay(to); err != nil {
		return AllowanceResult{}, err
	}
	if to < from {
		return AllowanceResult{}, fmt.Errorf("the period ends on %s, before it starts on %s", to, from)
	}
	res := AllowanceResult{Agreement: id, Type: a.Type, From: from, To: to,
		DraftReasons: []string{}, Days: []AllowanceDay{}, Counted: []Payment{}, Straddling: []Payment{},
		BelowFloor: []string{}, Warnings: []string{}}
	premium := 0
	switch a.Type {
	case Apprenticeship:
		res.FloorPct, res.Rule, premium = ApprenticeFloorPct, RuleFloor75, OvertimePremiumPct
	case Upskilling:
		res.FloorPct, res.Rule = 100, RuleUpskillWage
	default:
		res.Rule = RuleGeneralAllowance
	}

	byDay := map[string]*AllowanceDay{}
	for _, e := range Effective(w.Attendance) {
		if e.Agreement != id || e.Date < from || e.Date > to {
			continue
		}
		d := byDay[e.Date]
		if d == nil {
			d = &AllowanceDay{Date: e.Date}
			byDay[e.Date] = d
		}
		if e.Site == SiteSchool {
			d.SchoolMinutes += e.Minutes
		} else {
			d.PlantMinutes += e.Minutes
		}
	}
	dates := make([]string, 0, len(byDay))
	for k := range byDay {
		dates = append(dates, k)
	}
	sort.Strings(dates)

	region, _ := WageRegion(a.WageArea)
	table := NewWageTable(w.Wages, w.Confirmations)
	var floorNum, agreedNum int64
	unknown, unconfirmed := 0, map[int]bool{}
	unpricedOT := 0
	for _, k := range dates {
		d := byDay[k]
		d.CountedMinutes = d.PlantMinutes
		if a.AllowanceDays == "all" {
			d.CountedMinutes += d.SchoolMinutes
		}
		if d.CountedMinutes == 0 {
			continue
		}
		base := min(d.CountedMinutes, DayMinutes)
		d.OvertimeMinutes = d.CountedMinutes - base
		weighted := int64(100*base + (100+premium)*d.OvertimeMinutes) // percent-weighted minutes
		if a.Type == Upskilling {
			weighted = int64(100 * base)
			unpricedOT += d.OvertimeMinutes
		}
		d.AgreedRate = rateOn(a, k)
		var dayAgreed int64
		if a.Type == General {
			dayAgreed = int64(d.AgreedRate) * floorDen // a General EBET allowance is per day attended
		} else {
			dayAgreed = int64(d.AgreedRate) * weighted * 100
		}
		agreedNum += dayAgreed
		d.Agreed = Centavos(ceilDiv(dayAgreed, floorDen))
		if a.Type != General {
			look := table.Find(region, a.WageClass, k)
			if look.Problem != "" {
				d.Problem = look.Problem
				unknown++
			} else {
				d.MinWage, d.WageRow, d.WageOrder, d.Confirmed = look.Row.Daily, look.Row.Seq, look.Row.WageOrder, look.Confirmed
				if !look.Confirmed {
					unconfirmed[look.Row.Seq] = true
				}
				n := int64(d.MinWage) * int64(res.FloorPct) * weighted
				floorNum += n
				d.Floor = Centavos(ceilDiv(n, floorDen))
				// The agreed daily rate itself must be at least the daily floor.
				if int64(d.AgreedRate)*100 < int64(d.MinWage)*int64(res.FloorPct) {
					res.BelowFloor = append(res.BelowFloor, k)
				}
			}
		}
		res.Days = append(res.Days, *d)
	}
	res.Required = Centavos(ceilDiv(floorNum, floorDen))
	res.Agreed = Centavos(ceilDiv(agreedNum, floorDen))

	for _, p := range Effective(w.Payments) {
		if p.Agreement != id || p.PeriodTo < from || p.PeriodFrom > to {
			continue
		}
		if p.PeriodFrom >= from && p.PeriodTo <= to {
			res.Counted = append(res.Counted, p)
			res.Paid += p.Amount
		} else {
			res.Straddling = append(res.Straddling, p)
		}
	}
	if len(res.Straddling) > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d payment(s) cover pay periods that run past these dates and are NOT counted: check a period that holds each pay period whole", len(res.Straddling)))
	}
	for s := range unconfirmed {
		res.DraftReasons = append(res.DraftReasons, fmt.Sprintf("wage row %d has not been confirmed against its wage order", s))
	}
	sort.Strings(res.DraftReasons)
	res.Draft = len(res.DraftReasons) > 0
	if unpricedOT > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s of overtime is not priced: an upskilling trainee's overtime follows your regular payroll, check it there", FormatMinutes(unpricedOT)))
	}
	if len(res.BelowFloor) > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("the agreed daily rate is below the floor on %d day(s), from %s", len(res.BelowFloor), res.BelowFloor[0]))
	}
	res.Warnings = append(res.Warnings, yearlyIncrease(a, to)...)
	res.Warnings = append(res.Warnings, revisedTerms(w.Agreements, a)...)
	if res.Paid < res.Agreed {
		res.ShortOfAgree = res.Agreed - res.Paid
	}
	if res.Paid < res.Required {
		res.ShortOfFloor = res.Required - res.Paid
	}

	res.Method = []string{
		"A day counts the hours logged at " + map[string]string{"all": "both school and plant", "plant": "the plant only"}[a.AllowanceDays] + ", as this agreement says.",
		"Each day uses the minimum wage in force on that day for the agreement's wage area and class.",
		"A day under 8 hours counts its share of the daily rate (hours ÷ 8).",
		"The total is rounded once, up to the centavo, so it can be up to a centavo per day above the sum of the rounded daily figures.",
	}
	if a.Type == Apprenticeship {
		res.Method = append(res.Method, fmt.Sprintf("Hours over 8 in a day are priced at the hourly rate plus %d%%.", OvertimePremiumPct))
	}
	if a.Type == General {
		res.Method = []string{"General EBET has no minimum-wage floor: the agreed allowance per day attended is the measure.", "Payments count only when their whole pay period lies inside these dates."}
	}

	switch {
	case len(res.Days) == 0:
		res.Status, res.Headline = "no-attendance", fmt.Sprintf("Nothing was checked: no allowance-bearing attendance is logged for %s between %s and %s.", id, from, to)
	case unknown > 0:
		res.Status, res.Headline = "cannot-check", fmt.Sprintf("Cannot check: %d day(s) have no minimum wage in the table. The figures below leave those days out and are NOT a total.", unknown)
	case a.Type == General && res.ShortOfAgree > 0:
		res.Status, res.Headline = "no-floor-short", fmt.Sprintf("PHP %s less than the agreed allowance was paid.", res.ShortOfAgree)
	case a.Type == General:
		res.Status, res.Headline = "no-floor-paid", "Payments recorded cover the agreed allowance for these days."
	case res.ShortOfFloor > 0:
		res.Status, res.Headline = "short", fmt.Sprintf("Underpaid: PHP %s less than the legal floor was paid.", res.ShortOfFloor)
	case res.ShortOfAgree > 0:
		res.Status, res.Headline = "short", fmt.Sprintf("The legal floor is met, but PHP %s less than the agreed amount was paid.", res.ShortOfAgree)
	default:
		res.Status, res.Headline = "paid", "Payments recorded cover the legal floor and the agreed amount for these days."
	}
	if res.Draft {
		res.Headline = "DRAFT — " + res.Headline
	}
	return res, nil
}

// revisedTerms names the latest revision that changed the terms the floor is
// read from. The latest revision is applied to every day, including days
// before it was recorded, so a class lowered later can turn a past shortfall
// into "floor met" without a word.
func revisedTerms(all []Agreement, a Agreement) []string {
	days := map[string]string{"all": "school and plant days", "plant": "plant days only"}
	terms := func(x Agreement) string {
		return fmt.Sprintf("%s · %s · %s · %s", x.Type, x.WageArea, x.WageClass, days[x.AllowanceDays])
	}
	var prev, changed *Agreement
	for i := range all {
		x := &all[i]
		if x.ID != a.ID || x.Rev > a.Rev {
			continue
		}
		if prev != nil && terms(*prev) != terms(*x) {
			changed = x
		}
		prev = x
	}
	if changed == nil {
		return nil
	}
	return []string{fmt.Sprintf("revision %d (recorded %s) changed the terms the floor is read from to %s, and they are applied to every day here, including days before that revision: if the change took effect from a date, check the earlier days under the earlier terms (revision %d)",
		changed.Rev, changed.RecordedAt, terms(a), changed.Rev-1)}
}

// yearlyIncrease warns when an apprenticeship over a year shows no rise in
// the agreed rate at an anniversary already reached.
func yearlyIncrease(a Agreement, upTo string) []string {
	if a.Type != Apprenticeship {
		return nil
	}
	start, end := mustDay(a.Start), mustDay(a.End)
	if !end.After(AddMonths(start, 12).AddDate(0, 0, -1)) {
		return nil
	}
	var out []string
	for k := 1; ; k++ {
		ann := AddMonths(start, 12*k)
		if ann.After(end) || day(ann) > upTo {
			break
		}
		if rateOn(a, day(ann)) <= rateOn(a, day(ann.AddDate(0, 0, -1))) {
			out = append(out, fmt.Sprintf("year %d starts %s with no increase in the agreed rate: %s (%s)", k+1, day(ann), RuleYearlyIncrease.Text, RuleYearlyIncrease.Source))
		}
	}
	return out
}

// ---------- hours limits ----------

type Violation struct {
	Agreement string `json:"agreement"`
	Date      string `json:"date"`
	Kind      string `json:"kind"` // breach or check
	Detail    string `json:"detail"`
	Rule      Rule   `json:"rule"`
}

// Violations reads the agreement's attendance against the hour limits for its
// type, using hours summed over both sites. hadAny is false when nothing was
// logged in the period, so an empty list is never read as a clean record.
func (w *Workspace) Violations(id, from, to string) (out []Violation, hadAny bool) {
	a, ok := w.Agreement(id)
	if !ok {
		return nil, false
	}
	birth := mustDay(a.BirthDate)
	dayMins := map[string]int{}
	siteCount := map[string]int{}
	for _, e := range Effective(w.Attendance) {
		if e.Agreement != id {
			continue
		}
		dayMins[e.Date] += e.Minutes
		siteCount[e.Date+" "+e.Site]++
	}
	inside := func(d string) bool { return d >= from && d <= to }
	add := func(d, kind, detail string, r Rule) {
		if inside(d) {
			out = append(out, Violation{id, d, kind, detail, r})
		}
	}
	dates := make([]string, 0, len(dayMins))
	for d := range dayMins {
		dates = append(dates, d)
		hadAny = hadAny || inside(d)
	}
	sort.Strings(dates)
	type week struct {
		mins, days int
		last       string
		minor      bool
	}
	weeks := map[string]*week{}
	var order []string
	for _, d := range dates {
		t := mustDay(d)
		m := dayMins[d]
		minor := AgeOn(birth, t) < MinorAge
		if d < a.Start || d > a.End {
			add(d, "breach", fmt.Sprintf("training logged outside the agreement (%s to %s)", a.Start, a.End), Rule{"Training happens within the registered agreement period", "the agreement"})
		}
		if a.LegacyRA7686 && d > a.CertExpiry {
			add(d, "breach", "training logged after the RA 7686 registration certificate expired on "+a.CertExpiry, RuleTransitory)
		}
		if minor && m > DayMinutes {
			add(d, "breach", fmt.Sprintf("a minor trained %s", FormatMinutes(m)), RuleMinorOvertime)
		}
		switch a.Type {
		case General:
			if m > DayMinutes {
				add(d, "breach", fmt.Sprintf("%s in one day", FormatMinutes(m)), RuleGeneralDay)
			}
		case Apprenticeship:
			if m > DayMinutes+MaxOvertimeMinutes {
				add(d, "breach", fmt.Sprintf("%s in one day: %s overtime", FormatMinutes(m), FormatMinutes(m-DayMinutes)), RuleApprenticeDay)
			}
		}
		for _, site := range []string{SiteSchool, SitePlant} {
			if siteCount[d+" "+site] > 1 {
				add(d, "check", fmt.Sprintf("%d entries at the %s on this day: check one was not typed twice", siteCount[d+" "+site], site), Rule{"The same hours are never logged twice", "this tool"})
			}
		}
		ws := day(WeekStart(t))
		wk := weeks[ws]
		if wk == nil {
			wk = &week{}
			weeks[ws] = wk
			order = append(order, ws)
		}
		wk.mins += m
		wk.days++
		wk.last = d
		wk.minor = wk.minor || minor
	}
	for _, ws := range order {
		wk := weeks[ws]
		if a.Type == Apprenticeship && wk.days > ApprenticeMaxDaysWeek {
			add(wk.last, "breach", fmt.Sprintf("%d training days in the week from Monday %s", wk.days, ws), RuleApprenticeWeek)
		}
		if wk.minor && wk.mins > MinorMaxWeekMins {
			add(wk.last, "breach", fmt.Sprintf("a minor trained %s in the week from Monday %s", FormatMinutes(wk.mins), ws), RuleMinorWeek)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, hadAny
}

// ---------- trainee cap ----------

type CapResult struct {
	Enterprise    string `json:"enterprise"`
	Name          string `json:"name"`
	On            string `json:"on"`
	Trainees      int    `json:"trainees"`
	Upskilling    int    `json:"upskilling"`
	Regular       int    `json:"regular"`
	HeadcountAsOf string `json:"headcountAsOf"`
	Allowed       int    `json:"allowed"`
	Over          int    `json:"over"`
	Status        string `json:"status"` // within, over, cannot-check, none
	Headline      string `json:"headline"`
	Rule          Rule   `json:"rule"`
}

// CapCheck counts, per enterprise, the distinct trainees on a non-upskilling
// agreement running on a day, against 20% of the regular employees recorded
// on or before that day.
func (w *Workspace) CapCheck(on string) []CapResult {
	out := []CapResult{}
	for _, en := range w.Enterprises {
		r := CapResult{Enterprise: en.ID, Name: en.Name, On: on, Rule: RuleCap}
		people, up := map[string]bool{}, map[string]bool{}
		for _, a := range w.Current() {
			if a.Enterprise != en.ID || a.Start > on || a.End < on {
				continue
			}
			key := Fold(a.Trainee) + "|" + a.BirthDate
			if a.Type == Upskilling {
				up[key] = true
			} else {
				people[key] = true
			}
		}
		r.Trainees, r.Upskilling = len(people), len(up)
		var best *Headcount
		for _, h := range Effective(w.Headcounts) {
			if h.Enterprise == en.ID && h.AsOf <= on && (best == nil || h.AsOf > best.AsOf) {
				hh := h
				best = &hh
			}
		}
		switch {
		case r.Trainees == 0:
			r.Status, r.Headline = "none", "No General EBET or apprenticeship trainee is active on this day."
		case best == nil:
			r.Status, r.Headline = "cannot-check", fmt.Sprintf("Cannot check: no regular-employee headcount recorded on or before %s.", on)
		default:
			r.Regular, r.HeadcountAsOf = best.Regular, best.AsOf
			r.Allowed = r.Regular * TraineeCapPct / 100
			if r.Trainees > r.Allowed {
				r.Over = r.Trainees - r.Allowed
				r.Status = "over"
				r.Headline = fmt.Sprintf("Over the cap: %d trainees against %d allowed (20%% of %d regular employees as of %s). %d count as regular employees.", r.Trainees, r.Allowed, r.Regular, r.HeadcountAsOf, r.Over)
			} else {
				r.Status = "within"
				r.Headline = fmt.Sprintf("%d trainees, %d allowed (20%% of %d regular employees as of %s).", r.Trainees, r.Allowed, r.Regular, r.HeadcountAsOf)
			}
		}
		out = append(out, r)
	}
	return out
}

// ---------- hours map ----------

type HoursLine struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	PlanSchool    int    `json:"planSchool"`
	PlanPlant     int    `json:"planPlant"`
	LoggedSchool  int    `json:"loggedSchool"`
	LoggedPlant   int    `json:"loggedPlant"`
	OverPlan      bool   `json:"overPlan"`
	NotInPlanYet  bool   `json:"notInPlan,omitempty"`
	SchoolPercent int    `json:"schoolPercent"`
}

type HoursMap struct {
	Agreement string      `json:"agreement"`
	Lines     []HoursLine `json:"lines"`
	Total     HoursLine   `json:"total"`
	NoPlan    bool        `json:"noPlan"`
}

// Hours maps logged hours, by site, onto the agreement's competency plan.
// Hours logged with no competency appear as their own line, never dropped.
func (w *Workspace) Hours(id string) (HoursMap, error) {
	a, ok := w.Agreement(id)
	if !ok {
		return HoursMap{}, fmt.Errorf("no agreement %q", id)
	}
	m := HoursMap{Agreement: id, Lines: []HoursLine{}, NoPlan: len(a.Plan) == 0}
	idx := map[string]int{}
	for _, c := range a.Plan {
		idx[c.Code] = len(m.Lines)
		m.Lines = append(m.Lines, HoursLine{Code: c.Code, Title: c.Title, PlanSchool: c.SchoolMinutes, PlanPlant: c.PlantMinutes})
	}
	idx[""] = len(m.Lines)
	m.Lines = append(m.Lines, HoursLine{Code: "", Title: "Not assigned to a competency", NotInPlanYet: true})
	for _, e := range Effective(w.Attendance) {
		if e.Agreement != id {
			continue
		}
		i, ok := idx[e.Competency]
		if !ok {
			i = idx[""]
		}
		if e.Site == SiteSchool {
			m.Lines[i].LoggedSchool += e.Minutes
		} else {
			m.Lines[i].LoggedPlant += e.Minutes
		}
	}
	for i := range m.Lines {
		l := &m.Lines[i]
		l.OverPlan = !l.NotInPlanYet && (l.LoggedSchool > l.PlanSchool || l.LoggedPlant > l.PlanPlant)
		m.Total.PlanSchool += l.PlanSchool
		m.Total.PlanPlant += l.PlanPlant
		m.Total.LoggedSchool += l.LoggedSchool
		m.Total.LoggedPlant += l.LoggedPlant
	}
	if t := m.Total.PlanSchool + m.Total.PlanPlant; t > 0 {
		m.Total.SchoolPercent = m.Total.PlanSchool * 100 / t
	}
	m.Total.Title = "Total"
	return m, nil
}
