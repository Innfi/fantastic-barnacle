package market

// Holiday tables. Update yearly from the exchanges' official calendars:
//   NYSE: https://www.nyse.com/markets/hours-calendars
//   KRX:  https://global.krx.co.kr (Market Holidays)
//
// Rule for editing: list only CONFIRMED closures. A missing holiday costs a
// few redundant fetches of an unchanged price; a wrongly listed holiday
// freezes prices on a real trading day. Years not listed are treated as
// "weekdays open".

var usHolidays = set(
	// 2026
	"2026-01-01", // New Year's Day
	"2026-01-19", // Martin Luther King Jr. Day
	"2026-02-16", // Washington's Birthday
	"2026-04-03", // Good Friday
	"2026-05-25", // Memorial Day
	"2026-06-19", // Juneteenth
	"2026-07-03", // Independence Day (observed; Jul 4 is Saturday)
	"2026-09-07", // Labor Day
	"2026-11-26", // Thanksgiving
	"2026-12-25", // Christmas
	// 2027
	"2027-01-01", // New Year's Day
	"2027-01-18", // Martin Luther King Jr. Day
	"2027-02-15", // Washington's Birthday
	"2027-03-26", // Good Friday
	"2027-05-31", // Memorial Day
	"2027-06-18", // Juneteenth (observed; Jun 19 is Saturday)
	"2027-07-05", // Independence Day (observed; Jul 4 is Sunday)
	"2027-09-06", // Labor Day
	"2027-11-25", // Thanksgiving
	"2027-12-24", // Christmas (observed; Dec 25 is Saturday)
)

// 13:00 ET close.
var usEarlyClose = map[string]clock{
	"2026-11-27": {13, 0}, // day after Thanksgiving
	"2026-12-24": {13, 0}, // Christmas Eve
	"2027-11-26": {13, 0}, // day after Thanksgiving
}

var krHolidays = set(
	// 2026
	"2026-01-01", // New Year's Day
	"2026-02-16", // Seollal
	"2026-02-17", // Seollal
	"2026-02-18", // Seollal
	"2026-03-02", // Independence Movement Day (substitute; Mar 1 is Sunday)
	"2026-05-01", // Labor Day (KRX closed)
	"2026-05-05", // Children's Day
	"2026-05-25", // Buddha's Birthday (substitute; May 24 is Sunday)
	"2026-06-03", // Local elections
	"2026-08-17", // Liberation Day (substitute; Aug 15 is Saturday)
	"2026-09-24", // Chuseok
	"2026-09-25", // Chuseok
	"2026-10-05", // National Foundation Day (substitute; Oct 3 is Saturday)
	"2026-10-09", // Hangul Day
	"2026-12-25", // Christmas
	"2026-12-31", // Year-end market closure
	// 2027 — solar-calendar holidays only. Seollal, Buddha's Birthday and
	// Chuseok follow the lunar calendar: add them once KRX publishes the 2027 calendar.
	"2027-01-01", // New Year's Day
	"2027-03-01", // Independence Movement Day
	"2027-05-05", // Children's Day
	"2027-08-16", // Liberation Day (substitute; Aug 15 is Sunday)
	"2027-10-04", // National Foundation Day (substitute; Oct 3 is Sunday)
	"2027-10-11", // Hangul Day (substitute; Oct 9 is Saturday)
	"2027-12-27", // Christmas (substitute; Dec 25 is Saturday)
	"2027-12-31", // Year-end market closure
)

func set(days ...string) map[string]bool {
	m := make(map[string]bool, len(days))
	for _, d := range days {
		m[d] = true
	}
	return m
}
