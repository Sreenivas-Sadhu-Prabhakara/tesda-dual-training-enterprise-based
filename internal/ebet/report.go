package ebet

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
)

// LayoutNotice heads every report. The monitoring layout below is THIS
// TOOL'S OWN working layout: no prescribed TESDA field layout was sourced, and
// it must be checked against the current TESDA monitoring and incentive forms
// before anything is filed. This file is the only place the layout lives.
const LayoutNotice = "WORKING LAYOUT OF THIS TOOL — not a TESDA or BIR form. Check every figure and the layout against the current prescribed forms before filing."

// ReportRow is one agreement's line in the monitoring report.
type ReportRow struct {
	Agreement  Agreement       `json:"agreement"`
	Enterprise string          `json:"enterprise"`
	Revisions  int             `json:"revisions"`
	Hours      HoursMap        `json:"hours"`
	Allowance  AllowanceResult `json:"allowance"`
	Violations []Violation     `json:"violations"`
	Attended   bool            `json:"attended"`
}

// Report is the programme monitoring report for a period.
type Report struct {
	Notice   string      `json:"notice"`
	Provider string      `json:"provider"`
	From     string      `json:"from"`
	To       string      `json:"to"`
	Draft    bool        `json:"draft"`
	Rows     []ReportRow `json:"rows"`
	Cap      []CapResult `json:"cap"`
	Counts   struct {
		Agreements, Breaches, Checks, Short, CannotCheck, NoAttendance, OverCap, CapUnknown int
	} `json:"counts"`
}

// Monitoring compiles every agreement running at any time in the period.
func (w *Workspace) Monitoring(from, to string) (Report, error) {
	if _, err := ParseDay(from); err != nil {
		return Report{}, err
	}
	if _, err := ParseDay(to); err != nil {
		return Report{}, err
	}
	if to < from {
		return Report{}, fmt.Errorf("the period ends before it starts")
	}
	r := Report{Notice: LayoutNotice, Provider: w.Provider, From: from, To: to, Rows: []ReportRow{}}
	for _, a := range w.Current() {
		if a.Start > to || a.End < from {
			continue
		}
		en, _ := w.Enterprise(a.Enterprise)
		row := ReportRow{Agreement: a, Enterprise: en.Name, Revisions: w.Revisions(a.ID)}
		row.Hours, _ = w.Hours(a.ID)
		row.Allowance, _ = w.AllowanceCheck(a.ID, from, to)
		row.Violations, row.Attended = w.Violations(a.ID, from, to)
		if row.Violations == nil {
			row.Violations = []Violation{}
		}
		r.Draft = r.Draft || row.Allowance.Draft
		r.Counts.Agreements++
		for _, v := range row.Violations {
			if v.Kind == "breach" {
				r.Counts.Breaches++
			} else {
				r.Counts.Checks++
			}
		}
		switch row.Allowance.Status {
		case "short", "no-floor-short":
			r.Counts.Short++
		case "cannot-check":
			r.Counts.CannotCheck++
		case "no-attendance":
			r.Counts.NoAttendance++
		}
		r.Rows = append(r.Rows, row)
	}
	r.Cap = w.CapCheck(to)
	for _, c := range r.Cap {
		switch c.Status {
		case "over":
			r.Counts.OverCap++
		case "cannot-check":
			r.Counts.CapUnknown++
		}
	}
	return r, nil
}

var monitoringHeader = []string{
	"agreement", "revision", "trainee", "enterprise", "programme_type", "qualification", "registration_ref",
	"start", "end", "ra7686_cert_expiry", "planned_school_hours", "planned_plant_hours",
	"logged_school_hours_to_date", "logged_plant_hours_to_date", "unassigned_hours_to_date",
	"allowance_status", "allowance_floor_php", "allowance_agreed_php", "allowance_paid_php",
	"short_of_floor_php", "short_of_agreed_php", "wage_rows_unconfirmed", "hour_limit_breaches", "items_to_check", "breach_detail",
}

// WriteMonitoringCSV writes the report in this tool's own layout, notice first.
func WriteMonitoringCSV(out io.Writer, r Report) error {
	cw := csv.NewWriter(out)
	head := LayoutNotice
	if r.Draft {
		head = "DRAFT — wage rows used are not all confirmed. " + head
	}
	_ = cw.Write([]string{head})
	_ = cw.Write([]string{"provider", r.Provider, "period", r.From, r.To})
	_ = cw.Write(monitoringHeader)
	for _, row := range r.Rows {
		a, al := row.Agreement, row.Allowance
		unassigned := row.Hours.Lines[len(row.Hours.Lines)-1]
		breaches, checks, detail := 0, 0, ""
		for _, v := range row.Violations {
			if v.Kind == "breach" {
				breaches++
				detail += fmt.Sprintf("%s %s [%s]; ", v.Date, v.Detail, v.Rule.Source)
			} else {
				checks++
			}
		}
		money := func(c Centavos) string {
			if al.Status == "cannot-check" || al.Status == "no-attendance" {
				return ""
			}
			return fmt.Sprintf("%d.%02d", c/100, c%100)
		}
		floor := money(al.Required)
		if a.Type == General {
			floor = "n/a"
		}
		_ = cw.Write([]string{
			a.ID, strconv.Itoa(a.Rev), a.Trainee, row.Enterprise, string(a.Type), a.Qualification, a.RegistrationRef,
			a.Start, a.End, a.CertExpiry,
			FormatMinutes(row.Hours.Total.PlanSchool), FormatMinutes(row.Hours.Total.PlanPlant),
			FormatMinutes(row.Hours.Total.LoggedSchool), FormatMinutes(row.Hours.Total.LoggedPlant),
			FormatMinutes(unassigned.LoggedSchool + unassigned.LoggedPlant),
			al.Status, floor, money(al.Agreed), money(al.Paid), money(al.ShortOfFloor), money(al.ShortOfAgree),
			strconv.Itoa(len(al.DraftReasons)), strconv.Itoa(breaches), strconv.Itoa(checks), detail,
		})
	}
	_ = cw.Write([]string{})
	_ = cw.Write([]string{"trainee cap on", r.To, "enterprise", "trainees", "regular_employees", "headcount_as_of", "allowed", "over", "status"})
	for _, c := range r.Cap {
		_ = cw.Write([]string{"", "", c.Name, strconv.Itoa(c.Trainees), strconv.Itoa(c.Regular), c.HeadcountAsOf, strconv.Itoa(c.Allowed), strconv.Itoa(c.Over), c.Status})
	}
	cw.Flush()
	return cw.Error()
}

// ---------- s.20 additional deduction ----------

type ClaimLine struct {
	Date    string   `json:"date"`
	What    string   `json:"what"`
	Amount  Centavos `json:"amount"`
	Percent int      `json:"percent"`
	Counted bool     `json:"counted"`
	Why     string   `json:"why,omitempty"`
}

type Claim struct {
	Notice          string      `json:"notice"`
	Year            int         `json:"year"`
	Lines           []ClaimLine `json:"lines"`
	Expenses        Centavos    `json:"expenses"`
	Additional      Centavos    `json:"additional"`
	DirectLabor     Centavos    `json:"directLabor"`
	LaborCap        Centavos    `json:"laborCap"`
	YearCap         Centavos    `json:"yearCap"`
	Cap             Centavos    `json:"cap"`
	CapReason       string      `json:"capReason"`
	Deduction       Centavos    `json:"deduction"`
	Capped          bool        `json:"capped"`
	Headline        string      `json:"headline"`
	Rule            Rule        `json:"rule"`
	Rounding        string      `json:"rounding"`
	Conditions      []string    `json:"conditions"`
	AllowancesAdded bool        `json:"allowancesAdded"`
}

// IncentiveClaim works out the s.20 additional deduction for a calendar
// year. Each expense takes the percentage in force on its own date. Direct
// labour expense is required: without it the cap is unknown, and an uncapped
// figure would overstate the claim.
func (w *Workspace) IncentiveClaim(year int, directLabor Centavos, includeAllowances bool) (Claim, error) {
	if year < 2024 || year > 2100 {
		return Claim{}, fmt.Errorf("%d is not a year this deduction can apply to", year)
	}
	if directLabor <= 0 {
		return Claim{}, fmt.Errorf("type the year's total direct labour expenses: the deduction is capped at %d%% of it, so without it the cap cannot be worked out", DeductionLaborPct)
	}
	c := Claim{Notice: LayoutNotice, Year: year, Lines: []ClaimLine{}, DirectLabor: directLabor, Rule: RuleDeduction, AllowancesAdded: includeAllowances,
		YearCap:  DeductionYearCap,
		Rounding: "Each percentage is applied to the band's total and rounded down to the centavo, so the claim is never above the exact figure.",
		Conditions: []string{
			"s.20 applies to a registered EBET programme, and the enterprise must secure the proper certification from TESDA. This tool cannot see either.",
			"The Act does not list which expenses count as actual training expenses. Every line here is yours to defend.",
			"This uses calendar years. If your taxable year is a fiscal year, ask your accountant how the dates map.",
		}}
	y := strconv.Itoa(year)
	pct := func(d string) (int, string) {
		if d < ActApprovedOn {
			return 0, "dated before RA 12063 was approved on " + ActApprovedOn
		}
		if d < DeductionStepDate {
			return DeductionPctTo2027, ""
		}
		return DeductionPctFrom2028, ""
	}
	add := func(d, what string, amt Centavos) {
		p, why := pct(d)
		c.Lines = append(c.Lines, ClaimLine{Date: d, What: what, Amount: amt, Percent: p, Counted: p > 0, Why: why})
	}
	for _, x := range Effective(w.Expenses) {
		if x.Date[:4] == y {
			add(x.Date, x.Category, x.Amount)
		}
	}
	if includeAllowances {
		types := map[string]ProgramType{}
		for _, a := range w.Current() {
			types[a.ID] = a.Type
		}
		for _, p := range Effective(w.Payments) {
			if p.PaidOn[:4] != y {
				continue
			}
			if types[p.Agreement] == Upskilling {
				c.Lines = append(c.Lines, ClaimLine{Date: p.PaidOn, What: "wages paid on upskilling " + p.Agreement, Amount: p.Amount, Why: "an upskilling trainee's wages are wages, not an allowance: left out"})
				continue
			}
			add(p.PaidOn, "allowance paid on "+p.Agreement, p.Amount)
		}
	}
	sort.SliceStable(c.Lines, func(i, j int) bool { return c.Lines[i].Date < c.Lines[j].Date })
	bands := map[int]Centavos{}
	for _, l := range c.Lines {
		if l.Counted {
			c.Expenses += l.Amount
			bands[l.Percent] += l.Amount
		}
	}
	for p, amt := range bands {
		c.Additional += Centavos(int64(amt) * int64(p) / 100)
	}
	c.LaborCap = Centavos(int64(directLabor) * int64(DeductionLaborPct) / 100)
	c.Cap, c.CapReason = c.LaborCap, fmt.Sprintf("%d%% of direct labour expenses (PHP %s) is lower than PHP 25,000,000.00", DeductionLaborPct, directLabor)
	if c.YearCap < c.LaborCap {
		c.Cap, c.CapReason = c.YearCap, "PHP 25,000,000.00 a year is lower than 5% of direct labour expenses"
	}
	c.Deduction = c.Additional
	if c.Additional > c.Cap {
		c.Deduction, c.Capped = c.Cap, true
	}
	switch {
	case c.Expenses == 0:
		c.Headline = fmt.Sprintf("No training expense is recorded for %d: there is nothing to claim, which is not the same as nothing being owed to you.", year)
	case c.Capped:
		c.Headline = fmt.Sprintf("Additional deduction PHP %s — capped (%s; uncapped it would be PHP %s).", c.Deduction, c.CapReason, c.Additional)
	default:
		c.Headline = fmt.Sprintf("Additional deduction PHP %s on PHP %s of training expenses (under the cap of PHP %s).", c.Deduction, c.Expenses, c.Cap)
	}
	if c.Expenses > 0 && c.Deduction == 0 && !c.Capped {
		c.Headline += " It rounds to nothing: the amounts are too small for a centavo."
	}
	return c, nil
}
