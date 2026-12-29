package ebet

import (
	"strings"
	"testing"
)

func fixture(t *testing.T) *Workspace {
	t.Helper()
	w := New()
	if _, err := w.AddEnterprise("Made-up Motors Inc.", now); err != nil {
		t.Fatal(err)
	}
	return w
}

func agreement(typ ProgramType, area, class, start, end, rate string) Agreement {
	rs, _ := ParseRates(start + " " + rate)
	plan, _ := ParsePlan("C1 | Perform shop work | 40 | 160\nC2 | Basic service | 8 | 24")
	return Agreement{Trainee: "Trainee One", BirthDate: "2000-05-05", Enterprise: "EN-001", Type: typ,
		Qualification: "Made-up NC III", Start: start, End: end, WageArea: area, WageClass: class, Rates: rs, Plan: plan}
}

func mustAgree(t *testing.T, w *Workspace, a Agreement) Agreement {
	t.Helper()
	got, _, err := w.SaveAgreement(a, now)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func log(t *testing.T, w *Workspace, id, date, site, hours string) Attendance {
	t.Helper()
	m, err := ParseMinutes(hours)
	if err != nil {
		t.Fatal(err)
	}
	e, err := w.AddAttendance(Attendance{Agreement: id, Date: date, Site: site, Minutes: m}, now)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func confirmAll(t *testing.T, w *Workspace) {
	t.Helper()
	for _, r := range w.Wages {
		if r.Class != MarkerClass && r.WageOrder != "" {
			_ = w.ConfirmWage(r.Seq, "Checker", now)
		}
	}
}

const ncrGeneral = "General (non-agriculture)"

// Risk 1 + hand calculation: NCR general rate PHP 755, apprentice floor 75%.
// Five 8-hour days: 5 × 566.25 = 2,831.25.
// One 10-hour day: 566.25 + 2 h × (566.25 / 8) × 1.25 = 566.25 + 176.953125 = 743.203125.
// Total 3,574.453125, rounded up once: PHP 3,574.46.
func TestApprenticeFloorHandCalculation(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	for _, d := range []string{"2027-01-04", "2027-01-05", "2027-01-06", "2027-01-07", "2027-01-08"} {
		log(t, w, a.ID, d, SitePlant, "8")
	}
	log(t, w, a.ID, "2027-01-09", SiteSchool, "4")
	log(t, w, a.ID, "2027-01-09", SitePlant, "6")
	res, err := w.AllowanceCheck(a.ID, "2027-01-01", "2027-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if res.Required != 357446 {
		t.Fatalf("floor = %s, want 3,574.46", res.Required)
	}
	if res.Status != "short" || res.ShortOfFloor != 357446 || !res.Draft {
		t.Fatalf("with nothing paid and unconfirmed rows: status %s short %s draft %v", res.Status, res.ShortOfFloor, res.Draft)
	}
	if _, err := w.AddPayment(Payment{Agreement: a.ID, PeriodFrom: "2027-01-01", PeriodTo: "2027-01-15", Amount: 357446, PaidOn: "2027-01-16"}, now); err != nil {
		t.Fatal(err)
	}
	confirmAll(t, w)
	res, _ = w.AllowanceCheck(a.ID, "2027-01-01", "2027-01-15")
	if res.Status != "paid" || res.Draft || res.ShortOfFloor != 0 {
		t.Fatalf("paid in full and confirmed: %+v", res.Headline)
	}
}

// Risk 1: the rate is chosen by the day worked, and a replaced rate is not used past its replacement.
func TestWageChosenByDayWorked(t *testing.T) {
	table := NewWageTable(SeedWages(), nil)
	car := "All employers (single published rate)"
	if l := table.Find("CAR", car, "2027-01-01"); l.Row == nil || l.Row.Daily != 50500 {
		t.Errorf("CAR on 1 Jan 2027 = %+v, want 505", l)
	}
	if l := table.Find("CAR", car, "2027-01-02"); l.Row == nil || l.Row.Daily != 54500 {
		t.Errorf("CAR on 2 Jan 2027 = %+v, want 545", l)
	}
	if l := table.Find("CAR", car, "2026-12-21"); l.Problem == "" {
		t.Error("CAR before the rate known to be in force gave a rate")
	}
	if l := table.Find("III", "Non-agriculture", "2026-12-29"); l.Row == nil || l.Row.Daily != 60000 {
		t.Errorf("Region III non-agri on 29 Dec = %+v", l)
	}
	if l := table.Find("III", "Non-agriculture", "2026-12-30"); l.Problem == "" {
		t.Error("Region III after the new order (amount unknown) still used the old 600")
	}
	if l := table.Find("IV-A", "anything", "2027-01-05"); l.Problem == "" {
		t.Error("a ranged region gave a rate")
	}
	if r, _ := WageRegion("NIR-OCC"); r != "VI" {
		t.Errorf("Negros Occidental follows %s", r)
	}
}

func TestUnknownWageDaysMeanCannotCheck(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "III", "Non-agriculture", "2026-12-28", "2027-06-30", "450"))
	log(t, w, a.ID, "2026-12-29", SitePlant, "8")
	log(t, w, a.ID, "2026-12-31", SitePlant, "8")
	res, _ := w.AllowanceCheck(a.ID, "2026-12-28", "2026-12-31")
	if res.Status != "cannot-check" {
		t.Fatalf("status %s, want cannot-check", res.Status)
	}
	// A rate added for the class from the new order's day makes it checkable.
	if _, err := w.AddWage(WageRow{Region: "III", Class: "non agriculture", From: "2026-12-30", Daily: 64500, WageOrder: "Made-up order for test"}, now); err != nil {
		t.Fatal(err)
	}
	if got := w.Wages[len(w.Wages)-1].Class; got != "Non-agriculture" {
		t.Errorf("a class typed another way became %q", got)
	}
	res, _ = w.AllowanceCheck(a.ID, "2026-12-28", "2026-12-31")
	// 600 × 0.75 + 645 × 0.75 = 450 + 483.75
	if res.Status != "short" || res.Required != 93375 {
		t.Fatalf("status %s required %s", res.Status, res.Required)
	}
	if len(res.BelowFloor) != 1 || res.BelowFloor[0] != "2026-12-31" {
		t.Errorf("agreed 450 is below the 483.75 floor on 31 Dec only: %v", res.BelowFloor)
	}
}

func TestCorrectedWageRowReplacesTheOld(t *testing.T) {
	w := fixture(t)
	old := w.Wages[0]
	if _, err := w.AddWage(WageRow{Region: "NCR", Class: old.Class, From: old.From, Daily: 75600, WageOrder: "Wage Order NCR-28", Supersedes: old.Seq}, now); err != nil {
		t.Fatal(err)
	}
	if l := NewWageTable(w.Wages, nil).Find("NCR", old.Class, "2026-10-01"); l.Row.Daily != 75600 {
		t.Errorf("after correction the rate is %s", l.Row.Daily)
	}
	if err := w.ConfirmWage(old.Seq, "X", now); err == nil {
		t.Error("a superseded row was confirmed")
	}
	if _, err := w.AddWage(WageRow{Region: "NCR", Class: old.Class, From: old.From, Daily: 1, WageOrder: "x", Supersedes: old.Seq}, now); err == nil {
		t.Error("a row was corrected twice")
	}
	if err := w.ConfirmWage(w.Wages[4].Seq, "X", now); err == nil { // Region I marker
		t.Error("a marker was confirmed")
	}
	if err := w.ConfirmWage(3, "X", now); err == nil || !strings.Contains(err.Error(), "wage order") { // CAR, no order named
		t.Errorf("a row with no wage order named was confirmed: %v", err)
	}
}

// Risk 2: the rules for each programme type.
func TestProgrammeTypeLimits(t *testing.T) {
	w := fixture(t)
	if _, _, err := w.SaveAgreement(agreement(General, "NCR", "", "2027-01-01", "2027-06-30", "200"), now); err != nil {
		t.Errorf("a six-month General EBET was refused: %v", err)
	}
	g := agreement(General, "NCR", "", "2027-01-01", "2027-07-01", "200")
	g.Trainee = "Other"
	if _, _, err := w.SaveAgreement(g, now); err == nil || !strings.Contains(err.Error(), "s.4(f)") {
		t.Errorf("a General EBET over six months: %v", err)
	}
	long := agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-01", "2030-01-01", "600")
	if _, _, err := w.SaveAgreement(long, now); err == nil || !strings.Contains(err.Error(), "s.11") {
		t.Errorf("an apprenticeship over three years: %v", err)
	}
	minor := agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-01", "2027-12-31", "600")
	minor.BirthDate = "2009-06-01"
	if _, _, err := w.SaveAgreement(minor, now); err == nil || !strings.Contains(err.Error(), "s.4(a)") {
		t.Errorf("a 17-year-old apprentice: %v", err)
	}
	if _, _, err := w.SaveAgreement(agreement(Apprenticeship, "NCR", "No such class", "2027-01-01", "2027-12-31", "600"), now); err == nil {
		t.Error("an apprenticeship with a class not in the wage table was accepted")
	}
	legacy := agreement(Upskilling, "NCR", ncrGeneral, "2027-01-01", "2027-12-31", "800")
	legacy.Trainee, legacy.LegacyRA7686 = "Legacy", true
	if _, _, err := w.SaveAgreement(legacy, now); err == nil {
		t.Error("an RA 7686 programme with no certificate expiry was accepted")
	}
}

func TestGeneralHasNoFloorAndUpskillingIsFullWage(t *testing.T) {
	w := fixture(t)
	g := mustAgree(t, w, agreement(General, "NCR", "", "2027-01-04", "2027-06-30", "250"))
	log(t, w, g.ID, "2027-01-04", SitePlant, "4")
	log(t, w, g.ID, "2027-01-05", SitePlant, "8")
	res, _ := w.AllowanceCheck(g.ID, "2027-01-01", "2027-01-31")
	if res.Required != 0 || res.Agreed != 50000 || res.Status != "no-floor-short" || res.Rule.Source != "RA 12063 s.13(a)" {
		t.Fatalf("general: required %s agreed %s status %s", res.Required, res.Agreed, res.Status)
	}
	u := agreement(Upskilling, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "700")
	u.Trainee = "Upskill One"
	ua := mustAgree(t, w, u)
	log(t, w, ua.ID, "2027-01-04", SitePlant, "8")
	res, _ = w.AllowanceCheck(ua.ID, "2027-01-01", "2027-01-31")
	if res.Required != 75500 || len(res.BelowFloor) != 1 {
		t.Fatalf("upskilling floor %s below %v, want 755.00 and agreed 700 below it", res.Required, res.BelowFloor)
	}
}

// Risk 3: corrections, duplicates, order of recording.
func TestLateCorrectionGivesTheSameTotals(t *testing.T) {
	build := func(lateCorrection bool) AllowanceResult {
		w := fixture(t)
		a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
		first := log(t, w, a.ID, "2027-01-04", SitePlant, "6")
		if !lateCorrection {
			if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-04", Site: SitePlant, Minutes: 480, Supersedes: first.Seq}, now); err != nil {
				t.Fatal(err)
			}
		}
		log(t, w, a.ID, "2027-01-05", SitePlant, "8")
		if lateCorrection {
			if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-04", Site: SitePlant, Minutes: 480, Supersedes: first.Seq}, now); err != nil {
				t.Fatal(err)
			}
		}
		res, _ := w.AllowanceCheck(a.ID, "2027-01-01", "2027-01-31")
		return res
	}
	inOrder, late := build(false), build(true)
	if inOrder.Required != late.Required || inOrder.Required != 113250 {
		t.Fatalf("in order %s, late %s, want 1,132.50 both", inOrder.Required, late.Required)
	}
}

func TestAttendanceRegisterRefusals(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	first := log(t, w, a.ID, "2027-01-04", SitePlant, "8")
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-03-02", Site: SitePlant, Minutes: 480}, now); err == nil {
		t.Error("attendance for tomorrow was accepted")
	}
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-04", Site: SitePlant, Minutes: 420, Supersedes: first.Seq}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-04", Site: SitePlant, Minutes: 400, Supersedes: first.Seq}, now); err == nil {
		t.Error("the same entry was corrected twice")
	}
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-05", Site: SitePlant, Minutes: 16 * 60}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-05", Site: SiteSchool, Minutes: 9 * 60}, now); err == nil {
		t.Error("25 hours in one day were accepted")
	}
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Supersedes: 2, Void: true}, now); err == nil {
		t.Error("a void with no reason was accepted")
	}
	if len(w.Attendance) != 3 {
		t.Errorf("register holds %d entries, want 3 (nothing removed)", len(w.Attendance))
	}
}

// Risk 4: hour limits, from hours summed over both sites.
func TestHourLimitBreaches(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	log(t, w, a.ID, "2027-01-04", SiteSchool, "4")
	log(t, w, a.ID, "2027-01-04", SitePlant, "6:30") // 10:30 total, 2:30 overtime
	for _, d := range []string{"05", "06", "07", "08", "09", "10"} {
		log(t, w, a.ID, "2027-01-"+d, SitePlant, "8") // seven days Mon–Sun
	}
	log(t, w, a.ID, "2027-01-10", SitePlant, "1") // a second plant entry the same day
	vs, had := w.Violations(a.ID, "2027-01-01", "2027-01-31")
	if !had {
		t.Fatal("attendance not seen")
	}
	text := ""
	for _, v := range vs {
		text += v.Date + " " + v.Detail + " [" + v.Rule.Source + "]\n"
	}
	for _, want := range []string{"2:30 overtime [RA 12063 s.13(b)]", "7 training days", "2 entries at the plant"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if _, had := w.Violations(a.ID, "2027-02-01", "2027-02-28"); had {
		t.Error("an empty month read as attended")
	}
	res, _ := w.AllowanceCheck(a.ID, "2027-02-01", "2027-02-28")
	if res.Status != "no-attendance" || !strings.Contains(res.Headline, "Nothing was checked") {
		t.Errorf("empty month: %s", res.Headline)
	}
}

func TestMinorLimits(t *testing.T) {
	w := fixture(t)
	g := agreement(General, "NCR", "", "2027-01-04", "2027-06-30", "250")
	g.BirthDate = "2010-01-01"
	a := mustAgree(t, w, g)
	log(t, w, a.ID, "2027-01-04", SitePlant, "8:30")
	for _, d := range []string{"05", "06", "07", "08"} {
		log(t, w, a.ID, "2027-01-"+d, SitePlant, "8")
	}
	log(t, w, a.ID, "2027-01-09", SitePlant, "1")
	vs, _ := w.Violations(a.ID, "2027-01-01", "2027-01-31")
	text := ""
	for _, v := range vs {
		text += v.Detail + " [" + v.Rule.Text + "]\n"
	}
	if !strings.Contains(text, "a minor trained 8:30 [A minor never trains overtime") {
		t.Errorf("minor overtime not raised:\n%s", text)
	}
	if !strings.Contains(text, "a minor trained 41:30 in the week") {
		t.Errorf("minor 40-hour week not raised:\n%s", text)
	}
}

// Risk 5: the trainee cap.
func TestTraineeCap(t *testing.T) {
	w := fixture(t)
	for i, name := range []string{"Ana", "Ben", "Cris"} {
		a := agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25")
		a.Trainee = name
		a.BirthDate = []string{"2000-01-01", "2000-01-02", "2000-01-03"}[i]
		mustAgree(t, w, a)
	}
	u := agreement(Upskilling, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "800")
	u.Trainee = "Dee"
	mustAgree(t, w, u)
	if c := w.CapCheck("2027-02-01")[0]; c.Status != "cannot-check" {
		t.Fatalf("no headcount: %s", c.Status)
	}
	if _, err := w.AddHeadcount(Headcount{Enterprise: "EN-001", AsOf: "2027-02-15", Regular: 50}, now); err != nil {
		t.Fatal(err)
	}
	if c := w.CapCheck("2027-02-01")[0]; c.Status != "cannot-check" {
		t.Errorf("a later headcount was used for an earlier day: %s", c.Status)
	}
	if _, err := w.AddHeadcount(Headcount{Enterprise: "EN-001", AsOf: "2027-01-02", Regular: 14}, now); err != nil {
		t.Fatal(err)
	}
	c := w.CapCheck("2027-02-01")[0]
	if c.Status != "over" || c.Trainees != 3 || c.Allowed != 2 || c.Over != 1 || c.Upskilling != 1 {
		t.Fatalf("14 regular, 3 apprentices: %+v", c)
	}
	if c := w.CapCheck("2027-02-20")[0]; c.Status != "within" || c.Allowed != 10 {
		t.Errorf("50 regular: %+v", c)
	}
}

func TestLookAlikeTraineeAndDuplicate(t *testing.T) {
	w := fixture(t)
	mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	dup := agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25")
	dup.Trainee = "trainee  one."
	if _, _, err := w.SaveAgreement(dup, now); err == nil {
		t.Error("the same trainee typed another way got a second agreement")
	}
	dup.BirthDate = "2001-01-01"
	_, warn, err := w.SaveAgreement(dup, now)
	if err != nil || len(warn) != 1 {
		t.Errorf("look-alike with another birth date: %v %v", warn, err)
	}
}

func TestAmendmentKeepsHistoryAndNamesLeftovers(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-04", Site: SitePlant, Minutes: 480, Competency: "c2"}, now); err != nil {
		t.Fatal(err)
	}
	b := a
	b.Plan = b.Plan[:1]
	if _, _, err := w.SaveAgreement(b, now); err == nil {
		t.Error("an amendment with no reason was accepted")
	}
	b.Reason = "plan revised"
	_, warn, err := w.SaveAgreement(b, now)
	if err != nil || len(warn) != 1 || !strings.Contains(warn[0], "C2") {
		t.Fatalf("leftover warning %v %v", warn, err)
	}
	if w.Revisions(a.ID) != 2 || len(w.Agreements) != 2 {
		t.Error("the earlier revision was not kept")
	}
	h, _ := w.Hours(a.ID)
	if un := h.Lines[len(h.Lines)-1]; un.LoggedPlant != 480 {
		t.Errorf("hours on a dropped competency vanished: %+v", un)
	}
}

func TestHoursMap(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	if _, err := w.AddAttendance(Attendance{Agreement: a.ID, Date: "2027-01-04", Site: SiteSchool, Minutes: 9 * 60, Competency: "C2"}, now); err != nil {
		t.Fatal(err)
	}
	log(t, w, a.ID, "2027-01-05", SitePlant, "3")
	h, _ := w.Hours(a.ID)
	if !h.Lines[1].OverPlan || h.Lines[1].LoggedSchool != 540 {
		t.Errorf("C2 school 9 h against a plan of 8: %+v", h.Lines[1])
	}
	if h.Lines[2].LoggedPlant != 180 || h.Total.PlanSchool != 48*60 || h.Total.SchoolPercent != 20 {
		t.Errorf("totals %+v unassigned %+v", h.Total, h.Lines[2])
	}
}

func TestStraddlingPaymentIsNotCounted(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	log(t, w, a.ID, "2027-01-04", SitePlant, "8")
	if _, err := w.AddPayment(Payment{Agreement: a.ID, PeriodFrom: "2027-01-01", PeriodTo: "2027-01-31", Amount: 100000, PaidOn: "2027-02-01"}, now); err != nil {
		t.Fatal(err)
	}
	res, _ := w.AllowanceCheck(a.ID, "2027-01-01", "2027-01-15")
	if res.Paid != 0 || len(res.Straddling) != 1 || res.Status != "short" {
		t.Errorf("paid %s straddling %d status %s", res.Paid, len(res.Straddling), res.Status)
	}
}

func TestYearlyIncrease(t *testing.T) {
	w := fixture(t)
	a := agreement(Apprenticeship, "NCR", ncrGeneral, "2025-01-06", "2027-01-05", "566.25")
	mustAgree(t, w, a)
	res, _ := w.AllowanceCheck("AG-001", "2026-01-01", "2026-02-01")
	if len(res.Warnings) == 0 || !strings.Contains(strings.Join(res.Warnings, " "), "year 2 starts 2026-01-06") {
		t.Errorf("no yearly increase warning: %v", res.Warnings)
	}
}

// Review: an amendment that lowers the wage class is applied to past days, so
// a shortfall at PHP 755 read "floor met" at PHP 718 with no word. The result
// must name the revision that changed the floor terms; a revision that leaves
// them alone must not.
func TestRevisionThatChangesTheFloorTermsIsNamed(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	log(t, w, a.ID, "2027-01-04", SitePlant, "8")
	if _, err := w.AddPayment(Payment{Agreement: a.ID, PeriodFrom: "2027-01-04", PeriodTo: "2027-01-04", Amount: 54000, PaidOn: "2027-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	b := a
	b.Reason = "plan reworded"
	b.Plan = b.Plan[:1]
	mustAgree(t, w, b)
	res, _ := w.AllowanceCheck(a.ID, "2027-01-04", "2027-01-04")
	if res.Status != "short" || len(res.Warnings) != 0 {
		t.Fatalf("plan-only revision: status %s warnings %v", res.Status, res.Warnings)
	}
	c := b
	c.Reason = "enterprise now under 10 workers"
	c.WageClass = NewWageTable(w.Wages, w.Confirmations).Classes("NCR")[1]
	mustAgree(t, w, c)
	res, _ = w.AllowanceCheck(a.ID, "2027-01-04", "2027-01-04")
	if res.Required != 53850 || res.Status != "short" { // 718 × 75% = 538.50 floor met, agreed 566.25 not
		t.Fatalf("after the class change: floor %s status %s", res.Required, res.Status)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "revision 3") || !strings.Contains(res.Warnings[0], "revision 2)") {
		t.Fatalf("the class change was not named: %v", res.Warnings)
	}
}

// Review: a 13-digit daily rate overflowed int64 and printed a negative agreed amount.
func TestDailyRateOverTheCeilingIsRefused(t *testing.T) {
	if _, err := ParseRates("2027-01-04 1,000,000.01"); err == nil {
		t.Error("an agreed rate over PHP 1,000,000 a day was accepted")
	}
	if _, err := ParseRates("2027-01-04 1,000,000.00"); err != nil {
		t.Errorf("the ceiling itself was refused: %v", err)
	}
	w := fixture(t)
	if _, err := w.AddWage(WageRow{Region: "NCR", Class: ncrGeneral, From: "2027-01-01", Daily: 9_999_999_999_999_99, WageOrder: "typo"}, now); err == nil {
		t.Error("a 13-digit minimum wage was accepted")
	}
}
