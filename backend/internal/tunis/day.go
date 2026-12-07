// Package tunis turns instants into Tunis calendar days (Africa/Tunis). Cashback, drawer days and reports
// count by these days, never by UTC dates.
package tunis

import (
	"errors"
	"fmt"
	"time"
	_ "time/tzdata" // embed the zone database: the distroless runtime image has none
)

var loc = func() *time.Location {
	l, err := time.LoadLocation("Africa/Tunis")
	if err != nil {
		panic(err)
	}
	return l
}()

// Day is a calendar day in Tunis.
type Day struct {
	Year  int
	Month time.Month
	Day   int
}

// In is t on the Tunis wall clock.
func In(t time.Time) time.Time { return t.In(loc) }

// DayOf is the Tunis calendar day that contains t.
func DayOf(t time.Time) Day {
	t = t.In(loc)
	return Day{t.Year(), t.Month(), t.Day()}
}

// Bounds are the UTC instants of 00:00 on d and on the next day in Tunis: d covers [start, end).
func Bounds(d Day) (start, end time.Time) {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, loc).UTC(), time.Date(d.Year, d.Month, d.Day+1, 0, 0, 0, 0, loc).UTC()
}

// MonthOf is the Tunis calendar month that contains t: its 1st, and the UTC instant of the next month's 1st at 00:00
// in Tunis (when the month ends).
func MonthOf(t time.Time) (first Day, next time.Time) {
	t = t.In(loc)
	return Day{t.Year(), t.Month(), 1}, time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc).UTC()
}

var errClock = errors.New("tunis: time must be HH:MM, 00:00 to 23:59")

// At is the instant of the wall-clock time hhmm ("09:30") on d in Tunis.
func At(d Day, hhmm string) (time.Time, error) {
	if len(hhmm) != 5 || hhmm[2] != ':' {
		return time.Time{}, errClock
	}
	h, okH := twoDigits(hhmm[:2])
	m, okM := twoDigits(hhmm[3:])
	if !okH || !okM || h > 23 || m > 59 {
		return time.Time{}, errClock
	}
	return time.Date(d.Year, d.Month, d.Day, h, m, 0, 0, loc).UTC(), nil
}

func twoDigits(s string) (int, bool) {
	if s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, false
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), true
}

// String is the ISO date, "2026-10-17".
func (d Day) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day) }
