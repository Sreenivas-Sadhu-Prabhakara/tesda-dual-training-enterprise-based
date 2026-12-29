package ebet

import (
	"fmt"
	"sort"
	"strings"
)

// WageRow is one dated minimum wage: a region, a class of employer, the daily
// amount and the day it starts. Rows are never edited: a correction is a new
// row that supersedes the old one, and both stay visible.
//
// Class "*" is a marker: a wage order takes effect for the whole region on
// From, and this tool does not know the amount for any class. A marker newer
// than a class's own row makes the lookup answer "cannot check" from that day,
// so a rate that has been replaced is never used past its replacement.
type WageRow struct {
	Seq        int      `json:"seq"`
	Region     string   `json:"region"`
	Class      string   `json:"class"`
	From       string   `json:"from"`
	Daily      Centavos `json:"daily"` // 0 on a marker
	Range      string   `json:"range,omitempty"`
	WageOrder  string   `json:"wageOrder"`
	Source     string   `json:"source"`
	Note       string   `json:"note,omitempty"`
	Supersedes int      `json:"supersedes,omitempty"`
	RecordedAt string   `json:"recordedAt"`
	RecordedBy string   `json:"recordedBy"`
}

// WageConfirmation records that a named person read a row against its wage order.
type WageConfirmation struct {
	Seq        int    `json:"seq"`
	By         string `json:"by"`
	RecordedAt string `json:"recordedAt"`
}

// MarkerClass is the class of a region-wide marker row.
const MarkerClass = "*"

// Region is a wage area the user can pick. Negros Island Region has no wage
// order of its own yet; its provinces follow older regional orders.
type Region struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Follows string `json:"follows,omitempty"`
}

var Regions = []Region{
	{"NCR", "Metro Manila (NCR)", ""},
	{"CAR", "Cordillera (CAR)", ""},
	{"I", "Region I · Ilocos", ""},
	{"II", "Region II · Cagayan Valley", ""},
	{"III", "Region III · Central Luzon", ""},
	{"IV-A", "Region IV-A · CALABARZON", ""},
	{"MIMAROPA", "MIMAROPA", ""},
	{"V", "Region V · Bicol", ""},
	{"VI", "Region VI · Western Visayas", ""},
	{"VII", "Region VII · Central Visayas", ""},
	{"VIII", "Region VIII · Eastern Visayas", ""},
	{"IX", "Region IX · Zamboanga Peninsula", ""},
	{"X", "Region X · Northern Mindanao", ""},
	{"XI", "Region XI · Davao", ""},
	{"XII", "Region XII · SOCCSKSARGEN", ""},
	{"XIII", "Region XIII · Caraga", ""},
	{"BARMM", "BARMM", ""},
	{"NIR-OCC", "Negros Island Region · Negros Occidental incl. Bacolod (follows Region VI)", "VI"},
	{"NIR-ORS", "Negros Island Region · Negros Oriental and Siquijor (follow Region VII)", "VII"},
}

// WageRegion is the region whose rows govern an area.
func WageRegion(area string) (string, error) {
	for _, r := range Regions {
		if r.Code == area {
			if r.Follows != "" {
				return r.Follows, nil
			}
			return r.Code, nil
		}
	}
	return "", fmt.Errorf("%q is not a wage area this tool knows", area)
}

const (
	nwpc     = "https://nwpc.dole.gov.ph/ (as read by the Open MSME law check, 22 Dec 2026)"
	seedBy   = "seed: Open MSME law check of 22 Dec 2026"
	inForce  = "Known to be in force on 22 Dec 2026; the day it started was not read, so days before 22 Dec 2026 have no rate here."
	noSplit  = "Published as a range; which class gets which amount is not in this tool. Add a row for your class from the wage order."
	seedTime = "2026-12-22T00:00:00Z"
)

// SeedWages is the starting table: only the figures the catalog's law check
// verified, every one of them unconfirmed until somebody reads it against the
// wage order. Ranged regions get a marker, never a guessed class split.
func SeedWages() []WageRow {
	type s struct {
		region, class, from, rng, order, note string
		pesos                                 int64
	}
	all := []s{
		{"NCR", "General (non-agriculture)", "2026-09-26", "", "Wage Order NCR-28", "NCR-27, which would raise rates on 20 Jan 2027, is on hold by court cases and is not entered.", 755},
		{"NCR", "Agriculture, retail or service with 15 workers or fewer; manufacturing with fewer than 10 workers", "2026-09-26", "", "Wage Order NCR-28", "", 718},
		{"CAR", "All employers (single published rate)", "2026-12-22", "", "", inForce, 505},
		{"CAR", "All employers (single published rate)", "2027-01-02", "", "", "", 545},
		{"I", MarkerClass, "2026-12-14", "PHP 505–545", "", noSplit, 0},
		{"I", MarkerClass, "2027-05-20", "PHP 515–545", "", noSplit, 0},
		{"II", MarkerClass, "2026-12-16", "PHP 520–530", "", noSplit, 0},
		{"II", MarkerClass, "2027-05-01", "PHP 530–540", "", noSplit, 0},
		{"III", "Non-agriculture", "2026-12-22", "", "", inForce, 600},
		{"III", "Agriculture", "2026-12-22", "", "", inForce, 570},
		{"III", "Retail and service", "2026-12-22", "", "", inForce, 590},
		{"III", "Aurora · non-agriculture", "2026-12-22", "", "", inForce, 560},
		{"III", "Aurora · agriculture", "2026-12-22", "", "", inForce, 545},
		{"III", MarkerClass, "2026-12-30", "PHP 560–645", "", noSplit, 0},
		{"IV-A", MarkerClass, "2026-10-26", "PHP 550–645", "", noSplit, 0},
		{"MIMAROPA", "All employers (single published rate)", "2026-01-01", "", "", "", 455},
		{"V", "All employers (single published rate)", "2026-12-01", "", "", "", 480},
		{"VI", MarkerClass, "2026-11-20", "PHP 565–590", "", noSplit, 0},
		{"VII", MarkerClass, "2026-10-14", "PHP 542–582", "", noSplit, 0},
		{"VIII", MarkerClass, "2026-06-01", "PHP 440–470", "", noSplit, 0},
		{"IX", MarkerClass, "2026-06-01", "PHP 451–464", "", noSplit, 0},
		{"X", MarkerClass, "2026-05-01", "PHP 485–500", "", noSplit, 0},
		{"XI", MarkerClass, "2026-09-01", "PHP 525–540", "", noSplit, 0},
		{"XII", MarkerClass, "2026-11-22", "PHP 459–476", "", noSplit, 0},
		{"XII", MarkerClass, "2027-01-01", "PHP 484–501", "", noSplit, 0},
		{"XIII", "All employers (single published rate)", "2026-12-22", "", "", inForce, 475},
		{"XIII", "All employers (single published rate)", "2027-01-04", "", "", "", 498},
		{"XIII", "All employers (single published rate)", "2027-05-01", "", "", "", 518},
		{"BARMM", MarkerClass, "2026-12-01", "PHP 426–461", "", noSplit, 0},
	}
	out := make([]WageRow, 0, len(all))
	for i, r := range all {
		out = append(out, WageRow{
			Seq: i + 1, Region: r.region, Class: r.class, From: r.from, Daily: Centavos(r.pesos * 100),
			Range: r.rng, WageOrder: r.order, Source: nwpc, Note: r.note, RecordedAt: seedTime, RecordedBy: seedBy,
		})
	}
	return out
}

// WageTable answers lookups over the effective rows and confirmations.
type WageTable struct {
	rows      []WageRow // effective only
	confirmed map[int]string
}

// NewWageTable keeps the rows nothing supersedes.
func NewWageTable(rows []WageRow, confs []WageConfirmation) WageTable {
	gone := map[int]bool{}
	for _, r := range rows {
		if r.Supersedes != 0 {
			gone[r.Supersedes] = true
		}
	}
	t := WageTable{confirmed: map[int]string{}}
	for _, r := range rows {
		if !gone[r.Seq] {
			t.rows = append(t.rows, r)
		}
	}
	sort.SliceStable(t.rows, func(i, j int) bool { return t.rows[i].From < t.rows[j].From })
	for _, c := range confs {
		t.confirmed[c.Seq] = c.By
	}
	return t
}

// Classes lists the classes with a real amount in a region.
func (t WageTable) Classes(region string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range t.rows {
		if r.Region == region && r.Class != MarkerClass && !seen[r.Class] {
			seen[r.Class] = true
			out = append(out, r.Class)
		}
	}
	return out
}

// CanonicalClass returns the existing spelling of a class typed another way.
func (t WageTable) CanonicalClass(region, class string) (string, bool) {
	for _, c := range t.Classes(region) {
		if Fold(c) == Fold(class) {
			return c, true
		}
	}
	return class, false
}

// Lookup is the outcome of finding the minimum wage for one day.
type Lookup struct {
	Row       *WageRow `json:"row,omitempty"`
	Confirmed bool     `json:"confirmed"`
	Problem   string   `json:"problem,omitempty"`
}

// Find picks the row in force on a day: the latest From on or before it among
// the class's own rows and the region's markers. A marker or nothing at all
// is a Problem, never a rate.
func (t WageTable) Find(region, class, on string) Lookup {
	var best *WageRow
	for i := range t.rows {
		r := &t.rows[i]
		if r.Region != region || r.From > on || (r.Class != class && r.Class != MarkerClass) {
			continue
		}
		if best == nil || r.From > best.From || (r.From == best.From && r.Class != MarkerClass) {
			best = r
		}
	}
	switch {
	case best == nil:
		return Lookup{Problem: fmt.Sprintf("no minimum wage for %s · %s on %s in the wage table", region, class, on)}
	case best.Class == MarkerClass:
		return Lookup{Row: best, Problem: fmt.Sprintf("a wage order for %s took effect on %s (%s) and the table has no %s rate from that day: add it from the wage order", region, best.From, strings.TrimSpace(best.Range), class)}
	}
	_, ok := t.confirmed[best.Seq]
	return Lookup{Row: best, Confirmed: ok}
}
