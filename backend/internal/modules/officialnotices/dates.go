package officialnotices

import "time"

// ServiceDays: an electronic notice counts as served at the end of the fifth
// day after it reached the recipient (VUK 107/A). Weekends and holidays are
// not skipped and it does not matter whether the notice was read.
const ServiceDays = 5

// ServedOn is the day a notice delivered on day counts as served.
func ServedOn(delivered time.Time) time.Time { return dateOnly(delivered).AddDate(0, 0, ServiceDays) }

// reminderDays are the reminders before the last day, nearest first. Each is
// sent once per last day.
var reminderDays = []int{1, 3, 7}

// reminderStep is the reminder a notice with daysLeft days is in: the
// smallest step that still covers it. ok is false when the last day passed or
// is more than a week away. A notice recorded two days before its last day
// gets the 3-day reminder and then the 1-day one, not the 7-day one.
func reminderStep(daysLeft int) (step int, ok bool) {
	if daysLeft < 0 {
		return 0, false
	}
	for _, d := range reminderDays {
		if daysLeft <= d {
			return d, true
		}
	}
	return 0, false
}

// daysBetween counts calendar days from a to b.
func daysBetween(a, b time.Time) int {
	return int(dateOnly(b).Sub(dateOnly(a)).Hours() / 24)
}

var istanbul = func() *time.Location {
	if loc, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return loc
	}
	return time.FixedZone("TRT", 3*60*60)
}()

// today is the calendar day of t in Türkiye, as a UTC midnight date (the form
// pgtype.Date uses).
func today(t time.Time) time.Time { return dateOnly(t.In(istanbul)) }

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
