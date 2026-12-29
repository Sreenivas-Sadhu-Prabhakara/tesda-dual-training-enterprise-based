package ebet

import (
	"testing"
	"time"
)

// Risk 7: a typed figure is misread.
func TestParseCentavosGroupings(t *testing.T) {
	good := map[string]Centavos{
		"505": 50500, "566.25": 56625, "1234.5": 123450, "1,234.50": 123450,
		"1,000,000": 100000000, "1,00,000": 10000000, "12,34,567.89": 123456789, "PHP 755": 75500, "₱718.00": 71800,
	}
	for in, want := range good {
		got, err := ParseCentavos(in)
		if err != nil || got != want {
			t.Errorf("ParseCentavos(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"1,5", "80,50", "1,00,00", "12,3456", "1.234,50", "-5", "", "abc", "1.005", "5e3"} {
		if got, err := ParseCentavos(bad); err == nil {
			t.Errorf("ParseCentavos(%q) = %d, want a refusal", bad, got)
		}
	}
}

func TestEveryFormattedAmountReadsBack(t *testing.T) {
	for _, c := range []Centavos{0, 1, 99, 100, 56625, 123456789, 2500000000} {
		got, err := ParseCentavos(c.String())
		if err != nil || got != c {
			t.Errorf("%d -> %q -> %d, %v", c, c.String(), got, err)
		}
	}
}

func TestParseMinutes(t *testing.T) {
	good := map[string]int{"8": 480, "7.5": 450, "7.25": 435, "7:30": 450, "0:45": 45, "10": 600}
	for in, want := range good {
		if got, err := ParseMinutes(in); err != nil || got != want {
			t.Errorf("ParseMinutes(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"7,5", "7.33", "7:5", "7:60", "", "-1", "x"} {
		if _, err := ParseMinutes(bad); err == nil {
			t.Errorf("ParseMinutes(%q) accepted", bad)
		}
	}
	for _, m := range []int{0, 1, 59, 450, 6001} {
		if got, _ := ParseMinutes(FormatMinutes(m)); got != m {
			t.Errorf("FormatMinutes(%d) does not read back", m)
		}
	}
}

func TestDatesAndMonths(t *testing.T) {
	if _, err := ParseDay("2027-02-29"); err == nil {
		t.Error("2027-02-29 accepted")
	}
	if got := day(AddMonths(mustDay("2026-08-31"), 6)); got != "2027-02-28" {
		t.Errorf("31 Aug + 6 months = %s", got)
	}
	if got := AgeOn(mustDay("2009-03-01"), mustDay("2027-02-28")); got != 17 {
		t.Errorf("age = %d, want 17", got)
	}
	if got := AgeOn(mustDay("2009-03-01"), mustDay("2027-03-01")); got != 18 {
		t.Errorf("age on birthday = %d, want 18", got)
	}
	if got := day(WeekStart(mustDay("2027-01-10"))); got != "2027-01-04" { // a Sunday
		t.Errorf("week of Sunday 10 Jan starts %s", got)
	}
	if Fold("Asha  Rao") != Fold("asha-rao") {
		t.Error("fold does not join look-alikes")
	}
}

var now = time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
