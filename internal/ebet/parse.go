package ebet

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Centavos is money in whole centavos. Pesos are never held as a float.
type Centavos int64

// ISO is the only date format read or written.
const ISO = "2006-01-02"

var (
	plainNumber  = regexp.MustCompile(`^\d+(\.\d+)?$`)
	intlGrouped  = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`)
	indianGroups = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}(\.\d+)?$`)
)

// ParseCentavos reads a peso amount typed by a person: "505", "1234.5",
// "1,234.50" (international grouping) or "1,23,456.00" (Indian grouping). A
// comma anywhere else — "1,5", "80,50", "1,00,00" — is refused with what was
// typed, never stripped, because stripping it turns 1,5 into 15.
func ParseCentavos(raw string) (Centavos, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "PHP"), "₱")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative: an amount here is never below zero", raw)
	}
	if strings.Contains(s, ",") {
		if !intlGrouped.MatchString(s) && !indianGroups.MatchString(s) {
			return 0, fmt.Errorf("%q has a comma that is not a thousands separator: type 1,234.50 or 1234.50 (a decimal comma is not accepted)", raw)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places: amounts are kept to the centavo", raw)
	}
	frac = (frac + "00")[:2]
	if len(whole) > 13 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	return Centavos(w*100 + f), nil
}

// String writes 1,234.50 — international grouping, which ParseCentavos reads
// back unchanged, so every value the tool puts into a form round-trips.
func (c Centavos) String() string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := strconv.FormatInt(int64(c)/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := fmt.Sprintf("%s.%02d", b.String(), int64(c)%100)
	if neg {
		return "-" + out
	}
	return out
}

// ParseMinutes reads hours as "8", "7.5", "7.25" or "7:30" and returns whole
// minutes. A decimal that is not a whole number of minutes (7.33 h) is refused
// rather than rounded, and a comma is refused outright.
func ParseMinutes(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no hours were typed")
	}
	if strings.Contains(s, ",") {
		return 0, fmt.Errorf("%q: type hours with a point or a colon, as 7.5 or 7:30", raw)
	}
	if h, m, ok := strings.Cut(s, ":"); ok {
		hh, e1 := strconv.Atoi(h)
		mm, e2 := strconv.Atoi(m)
		if e1 != nil || e2 != nil || hh < 0 || mm < 0 || mm > 59 || len(m) != 2 {
			return 0, fmt.Errorf("%q is not hours and minutes (H:MM)", raw)
		}
		return hh*60 + mm, nil
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not a number of hours", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 4 {
		return 0, fmt.Errorf("%q has too many decimal places", raw)
	}
	w, _ := strconv.Atoi(whole)
	if w > 100000 {
		return 0, fmt.Errorf("%q is too many hours", raw)
	}
	scale := 1
	for range frac {
		scale *= 10
	}
	f := 0
	if frac != "" {
		f, _ = strconv.Atoi(frac)
	}
	num := f * 60
	if num%scale != 0 {
		return 0, fmt.Errorf("%q hours is not a whole number of minutes: type it as H:MM", raw)
	}
	return w*60 + num/scale, nil
}

// FormatMinutes writes H:MM, which ParseMinutes reads back.
func FormatMinutes(m int) string { return fmt.Sprintf("%d:%02d", m/60, m%60) }

// ParseDay reads YYYY-MM-DD and refuses a day that is not in its month.
func ParseDay(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	t, err := time.ParseInLocation(ISO, s, time.UTC)
	if err != nil || t.Format(ISO) != s {
		return time.Time{}, fmt.Errorf("%q is not a real date in YYYY-MM-DD form", raw)
	}
	return t, nil
}

// mustDay is for dates the tool itself wrote and has already validated.
func mustDay(s string) time.Time {
	t, err := ParseDay(s)
	if err != nil {
		panic(err)
	}
	return t
}

func day(t time.Time) string { return t.Format(ISO) }

// AddMonths moves a date by whole calendar months, clamping to the end of a
// shorter month (31 August + 6 months = 28 February), never spilling into the
// next month as time.AddDate does.
func AddMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	d := t.Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// AgeOn is completed years on a day.
func AgeOn(birth, on time.Time) int {
	age := on.Year() - birth.Year()
	if on.Month() < birth.Month() || (on.Month() == birth.Month() && on.Day() < birth.Day()) {
		age--
	}
	return age
}

// WeekStart is the Monday of the calendar week holding t.
func WeekStart(t time.Time) time.Time {
	off := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -off)
}

// Fold is how two names are compared: case, spaces and punctuation removed,
// so "Asha  Rao", "asha rao" and "Asha-Rao" are one person.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
