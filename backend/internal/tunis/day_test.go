package tunis

import (
	"testing"
	"time"
)

func TestDayOfLateUTC(t *testing.T) {
	// 23:30 UTC is already 00:30 the next day in Tunis (UTC+1).
	if got, want := DayOf(time.Date(2026, 10, 16, 23, 30, 0, 0, time.UTC)), (Day{2026, time.October, 17}); got != want {
		t.Errorf("DayOf = %v, want %v", got, want)
	}
	if got, want := DayOf(time.Date(2026, 10, 16, 22, 59, 59, 0, time.UTC)), (Day{2026, time.October, 16}); got != want {
		t.Errorf("DayOf = %v, want %v", got, want)
	}
}

func TestBounds(t *testing.T) {
	start, end := Bounds(Day{2026, time.October, 17})
	if want := time.Date(2026, 10, 16, 23, 0, 0, 0, time.UTC); !start.Equal(want) {
		t.Errorf("start = %v, want %v", start, want)
	}
	if want := time.Date(2026, 10, 17, 23, 0, 0, 0, time.UTC); !end.Equal(want) {
		t.Errorf("end = %v, want %v", end, want)
	}
}

func TestAt(t *testing.T) {
	got, err := At(Day{2026, time.October, 17}, "09:30")
	if err != nil || !got.Equal(time.Date(2026, 10, 17, 8, 30, 0, 0, time.UTC)) {
		t.Errorf("At = %v, %v; want 2026-10-17T08:30:00Z", got, err)
	}
	for _, bad := range []string{"25:00", "9:30", "09:60", "", "0930"} {
		if _, err := At(Day{2026, time.October, 17}, bad); err == nil {
			t.Errorf("At(%q): no error", bad)
		}
	}
}

func TestDayString(t *testing.T) {
	if got := (Day{2026, time.March, 5}).String(); got != "2026-03-05" {
		t.Errorf("String = %q, want 2026-03-05", got)
	}
}

func TestMonthOf(t *testing.T) {
	// 23:30 UTC on 31 December is already January in Tunis (UTC+1).
	first, next := MonthOf(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC))
	if want := (Day{2027, time.January, 1}); first != want {
		t.Errorf("first = %v, want %v", first, want)
	}
	if want := time.Date(2027, 1, 31, 23, 0, 0, 0, time.UTC); !next.Equal(want) {
		t.Errorf("next = %v, want %v", next, want)
	}
	first, next = MonthOf(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	if want := (Day{2026, time.December, 1}); first != want {
		t.Errorf("first = %v, want %v", first, want)
	}
	if want := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC); !next.Equal(want) {
		t.Errorf("next = %v, want %v", next, want)
	}
}
