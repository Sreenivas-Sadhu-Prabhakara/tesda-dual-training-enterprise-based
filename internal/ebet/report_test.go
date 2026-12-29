package ebet

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// Risk 6: the s.20 deduction. Hand calculation for 2027:
// expenses 200,000.00 + allowance 33,333.33 at 50% = 116,666.665, rounded down 116,666.66.
// Direct labour 3,000,000.00 → cap 5% = 150,000.00, under PHP 25M. Not capped.
func TestIncentiveClaim(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	u := agreement(Upskilling, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "800")
	u.Trainee = "Upskill"
	ua := mustAgree(t, w, u)
	if _, err := w.AddExpense(Expense{Date: "2027-02-01", Category: "trainer fees", Amount: 20000000}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddExpense(Expense{Date: "2024-10-01", Category: "old", Amount: 500000}, now); err != nil {
		t.Fatal(err)
	}
	for _, p := range []Payment{
		{Agreement: a.ID, PeriodFrom: "2027-01-04", PeriodTo: "2027-01-31", Amount: 3333333, PaidOn: "2027-02-01"},
		{Agreement: ua.ID, PeriodFrom: "2027-01-04", PeriodTo: "2027-01-31", Amount: 1600000, PaidOn: "2027-02-01"},
	} {
		if _, err := w.AddPayment(p, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.IncentiveClaim(2027, 0, true); err == nil {
		t.Error("a claim with no direct labour expense was worked out uncapped")
	}
	c, err := w.IncentiveClaim(2027, 300000000, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.Expenses != 23333333 || c.Additional != 11666666 || c.Cap != 15000000 || c.Capped || c.Deduction != 11666666 {
		t.Fatalf("%+v", c)
	}
	c, _ = w.IncentiveClaim(2027, 100000000, true) // cap 50,000.00
	if !c.Capped || c.Deduction != 5000000 || !strings.Contains(c.Headline, "capped") {
		t.Errorf("capped claim: %s", c.Headline)
	}
	c, _ = w.IncentiveClaim(2027, 300000000, false)
	if c.Expenses != 20000000 {
		t.Errorf("allowances left out: expenses %s", c.Expenses)
	}
	c, _ = w.IncentiveClaim(2024, 300000000, false)
	if c.Expenses != 0 || len(c.Lines) != 1 || c.Lines[0].Counted {
		t.Errorf("an expense before the Act was counted: %+v", c.Lines)
	}
}

func TestDeductionRateFollowsTheExpenseDate(t *testing.T) {
	w := fixture(t)
	later := time.Date(2028, 6, 1, 0, 0, 0, 0, time.UTC)
	if _, err := w.AddExpense(Expense{Date: "2028-01-01", Category: "fees", Amount: 100000}, later); err != nil {
		t.Fatal(err)
	}
	c, _ := w.IncentiveClaim(2028, 1_000_000_000_00, false)
	if c.Additional != 75000 {
		t.Errorf("2028 expense at 75%%: %s", c.Additional)
	}
	c, _ = w.IncentiveClaim(2028, 1_000_000_000_000, false) // 5% would be 500M: the PHP 25M cap is lower
	if c.Cap != DeductionYearCap || !strings.Contains(c.CapReason, "25,000,000") {
		t.Errorf("year cap: %s %s", c.Cap, c.CapReason)
	}
	tiny := fixture(t)
	if _, err := tiny.AddExpense(Expense{Date: "2027-01-05", Category: "fees", Amount: 1}, now); err != nil {
		t.Fatal(err)
	}
	c, _ = tiny.IncentiveClaim(2027, 100000000, false)
	if c.Deduction != 0 || !strings.Contains(c.Headline, "rounds to nothing") {
		t.Errorf("one centavo: %s", c.Headline)
	}
}

func TestMonitoringReportSaysWhatItIs(t *testing.T) {
	w := fixture(t)
	a := mustAgree(t, w, agreement(Apprenticeship, "NCR", ncrGeneral, "2027-01-04", "2027-12-31", "566.25"))
	log(t, w, a.ID, "2027-01-04", SitePlant, "11")
	r, err := w.Monitoring("2027-01-01", "2027-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Draft || r.Counts.Breaches != 1 || r.Counts.Short != 1 || r.Counts.CapUnknown != 1 {
		t.Fatalf("counts %+v draft %v", r.Counts, r.Draft)
	}
	var buf bytes.Buffer
	if err := WriteMonitoringCSV(&buf, r); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "DRAFT") || !strings.Contains(out, "not a TESDA or BIR form") {
		t.Errorf("the CSV does not say it is a draft in the tool's own layout:\n%s", out)
	}
	if !strings.Contains(out, "s.13(b)") || !strings.Contains(out, "cannot-check") {
		t.Errorf("breach basis or cap status missing:\n%s", out)
	}
}
