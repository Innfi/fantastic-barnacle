package market

import (
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

func at(t *testing.T, loc, s string) time.Time {
	t.Helper()
	l, err := time.LoadLocation(loc)
	if err != nil {
		t.Fatal(err)
	}
	v, err := time.ParseInLocation("2006-01-02 15:04", s, l)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestUS(t *testing.T) {
	ny := func(s string) time.Time { return at(t, "America/New_York", s) }
	cases := []struct {
		now       string
		open      bool
		nextOpen  string // when closed
		nextClose string // when open
	}{
		{"2026-12-14 09:29", false, "2026-12-14 09:30", ""}, // Monday pre-open
		{"2026-12-14 09:30", true, "", "2026-12-14 16:00"},  // open boundary inclusive
		{"2026-12-14 15:59", true, "", "2026-12-14 16:00"},
		{"2026-12-14 16:00", false, "2026-12-15 09:30", ""}, // close boundary exclusive
		{"2026-12-12 12:00", false, "2026-12-14 09:30", ""}, // Saturday
		{"2026-12-24 12:00", true, "", "2026-12-24 13:00"},  // early close
		{"2026-12-24 13:00", false, "2026-12-28 09:30", ""}, // skips Christmas + weekend
		{"2026-11-26 10:00", false, "2026-11-27 09:30", ""}, // Thanksgiving
		{"2027-07-02 17:00", false, "2027-07-06 09:30", ""}, // skips observed Jul 5
	}
	for _, c := range cases {
		got := At(stock.RegionUS, ny(c.now))
		want := Status{Open: c.open}
		if c.nextOpen != "" {
			want.NextOpen = ny(c.nextOpen).Unix()
		}
		if c.nextClose != "" {
			want.NextClose = ny(c.nextClose).Unix()
		}
		if got != want {
			t.Errorf("US at %s = %+v, want %+v", c.now, got, want)
		}
	}
}

func TestKR(t *testing.T) {
	seoul := func(s string) time.Time { return at(t, "Asia/Seoul", s) }
	cases := []struct {
		now      string
		open     bool
		nextOpen string
	}{
		{"2026-12-14 08:59", false, "2026-12-14 09:00"},
		{"2026-12-14 09:00", true, ""},
		{"2026-12-14 15:29", true, ""},
		{"2026-12-14 15:30", false, "2026-12-15 09:00"},
		{"2026-12-24 16:00", false, "2026-12-28 09:00"}, // Christmas Fri + weekend
		{"2026-12-30 16:00", false, "2027-01-04 09:00"}, // year-end closure, New Year, weekend
		{"2026-02-13 16:00", false, "2026-02-19 09:00"}, // Seollal
	}
	for _, c := range cases {
		got := At(stock.RegionKR, seoul(c.now))
		if got.Open != c.open {
			t.Errorf("KR at %s open = %v", c.now, got.Open)
		}
		if c.nextOpen != "" && got.NextOpen != seoul(c.nextOpen).Unix() {
			t.Errorf("KR at %s nextOpen = %s, want %s", c.now,
				time.Unix(got.NextOpen, 0).In(sessions[stock.RegionKR].loc), c.nextOpen)
		}
	}
}

func TestDSTUsesLocalWallClock(t *testing.T) {
	// US DST started 2026-03-08: 09:30 ET is 13:30 UTC after, 14:30 UTC before.
	before := At(stock.RegionUS, time.Date(2026, 3, 6, 14, 29, 0, 0, time.UTC))
	after := At(stock.RegionUS, time.Date(2026, 3, 9, 13, 30, 0, 0, time.UTC))
	if before.Open || !after.Open {
		t.Fatalf("before = %+v, after = %+v", before, after)
	}
}

func TestSameInstantDifferentRegions(t *testing.T) {
	// 2026-12-14 10:00 KST = 2026-12-13 20:00 ET (Sunday): KR open, US closed.
	now := at(t, "Asia/Seoul", "2026-12-14 10:00")
	snap := SnapshotAt(now)
	if !snap[stock.RegionKR].Open || snap[stock.RegionUS].Open {
		t.Fatalf("snapshot = %+v", snap)
	}
}

func TestHolidayKeysAreWeekdays(t *testing.T) {
	for region, s := range sessions {
		for d := range s.holidays {
			day, err := time.ParseInLocation(time.DateOnly, d, s.loc)
			if err != nil {
				t.Errorf("%s: bad date %q", region, d)
				continue
			}
			if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
				t.Errorf("%s: holiday %s falls on %s (list the observed weekday instead)", region, d, wd)
			}
		}
	}
}

func TestPricesMoving(t *testing.T) {
	cal := Calendar(SnapshotAt)
	for now, want := range map[string]bool{
		"2026-12-11 08:59": false, // before the open
		"2026-12-11 09:00": true,
		"2026-12-11 15:29": true,
		"2026-12-11 15:54": true, // closed 24 minutes ago
		"2026-12-11 15:55": false,
		"2026-12-12 10:00": false, // Saturday
	} {
		if got := cal.PricesMoving(stock.RegionKR, at(t, "Asia/Seoul", now), 25*time.Minute); got != want {
			t.Errorf("PricesMoving at %s KST = %v, want %v", now, got, want)
		}
	}
}

func TestSnapshotTransitions(t *testing.T) {
	open := SnapshotAt(at(t, "Asia/Seoul", "2026-12-11 15:29"))
	closed := SnapshotAt(at(t, "Asia/Seoul", "2026-12-11 15:30"))
	if !closed.SessionChanged(open) || closed.SessionChanged(closed) {
		t.Error("SessionChanged wrong")
	}
	if !closed.JustClosed(open, stock.RegionKR) || open.JustClosed(closed, stock.RegionKR) || closed.JustClosed(open, stock.RegionUS) {
		t.Error("JustClosed wrong")
	}
}
