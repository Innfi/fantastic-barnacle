// Package market knows when US and KRX regular sessions are open.
package market

import (
	"time"
	_ "time/tzdata" // resolve exchange timezones even without a system tz database (Windows)

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// Status is a region's session state at a point in time.
type Status struct {
	Open      bool  `json:"open"`
	NextOpen  int64 `json:"nextOpen,omitempty"`  // unix seconds; set when closed
	NextClose int64 `json:"nextClose,omitempty"` // unix seconds; set when open
}

type clock struct{ h, m int }

type session struct {
	loc        *time.Location
	open       clock
	close      clock
	holidays   map[string]bool  // "2006-01-02" in exchange-local date
	earlyClose map[string]clock // half days
}

var sessions = map[stock.Region]session{
	stock.RegionUS: {
		loc:        mustLoad("America/New_York"),
		open:       clock{9, 30},
		close:      clock{16, 0},
		holidays:   usHolidays,
		earlyClose: usEarlyClose,
	},
	stock.RegionKR: {
		loc:      mustLoad("Asia/Seoul"),
		open:     clock{9, 0},
		close:    clock{15, 30},
		holidays: krHolidays,
	},
}

// Regions lists the regions in display order.
var Regions = []stock.Region{stock.RegionUS, stock.RegionKR}

// At returns the region's status at t.
func At(r stock.Region, t time.Time) Status {
	s, ok := sessions[r]
	if !ok {
		return Status{}
	}
	local := t.In(s.loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.loc)
	for range 15 { // longest closure (e.g. Seollal + weekend) is well under two weeks
		if open, close, ok := s.sessionOn(day); ok {
			switch {
			case local.Before(open):
				return Status{NextOpen: open.Unix()}
			case local.Before(close):
				return Status{Open: true, NextClose: close.Unix()}
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return Status{}
}

// Snapshot is every region's status at one point in time.
type Snapshot map[stock.Region]Status

// SnapshotAt returns every region's status at t.
func SnapshotAt(t time.Time) Snapshot {
	out := make(Snapshot, len(Regions))
	for _, r := range Regions {
		out[r] = At(r, t)
	}
	return out
}

// SessionChanged reports whether any region opened or closed since prev.
func (s Snapshot) SessionChanged(prev Snapshot) bool {
	for _, r := range Regions {
		if s[r].Open != prev[r].Open {
			return true
		}
	}
	return false
}

// JustClosed reports whether r was open in prev and is closed now.
func (s Snapshot) JustClosed(prev Snapshot, r stock.Region) bool {
	return prev[r].Open && !s[r].Open
}

// Calendar gives the market status at any time. SnapshotAt is the real one.
type Calendar func(time.Time) Snapshot

// PricesMoving reports whether prices seen at now can still change when they
// trail the market by lag: r is open, or closed less than lag ago.
func (c Calendar) PricesMoving(r stock.Region, now time.Time, lag time.Duration) bool {
	return c(now)[r].Open || c(now.Add(-lag))[r].Open
}

// sessionOn returns the session bounds for the local calendar day, or ok=false
// on weekends and holidays.
func (s session) sessionOn(day time.Time) (open, close time.Time, ok bool) {
	if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return open, close, false
	}
	key := day.Format(time.DateOnly)
	if s.holidays[key] {
		return open, close, false
	}
	c := s.close
	if ec, ok := s.earlyClose[key]; ok {
		c = ec
	}
	at := func(k clock) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), k.h, k.m, 0, 0, s.loc)
	}
	return at(s.open), at(c), true
}

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
