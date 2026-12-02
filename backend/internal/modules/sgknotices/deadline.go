package sgknotices

import "time"

// Kinds of notice.
const (
	KindHire = "hire" // işe giriş bildirgesi
	KindExit = "exit" // işten ayrılış bildirgesi
)

// Hire deadline rules (5510 sayılı Kanun m.8 ve Sigortalı İşlemleri
// Yönetmeliği; kural tarihleri PR'da "doğrulanmalı" olarak listelendi).
const (
	// HireStandard: en geç sigortalılık başlangıcından (işe başlamadan) bir
	// gün önce.
	HireStandard = "standard"
	// HireSameDay: inşaat, balıkçılık ve tarım işyerlerinde en geç
	// çalışmaya başladığı gün.
	HireSameDay = "same_day"
	// HireOneMonth: yeni kurulan işyerinde ilk sigortalı ile kamu
	// idarelerindeki bazı istisnalar: çalışmaya başladığı tarihten itibaren
	// bir ay içinde.
	HireOneMonth = "one_month"
)

// HireRules are the accepted hire rules, in display order.
var HireRules = []string{HireStandard, HireSameDay, HireOneMonth}

// ExitDays: işten ayrılış bildirgesi ayrılış tarihinden itibaren 10 gün
// içinde verilir (ayrılış günü sayılmaz; son gün resmî tatile denk gelirse
// uzayıp uzamadığı doğrulanmalı, burada uzatılmaz).
const ExitDays = 10

// DefaultDaysBefore: a notice is "due soon" when this many days or fewer are
// left (today being the last day included). The warning reads the same
// value from warning_codes (SGK_NOTICE_DUE_SOON.days_before).
const DefaultDaysBefore = 2

// DefaultLookbackDays: exits older than this are not checked for a missing
// exit notice (SGK_EXIT_NOTICE_MISSING.lookback_days).
const DefaultLookbackDays = 90

// Statuses of a notice.
const (
	StatusPending   = "pending"    // verilmedi, süre var
	StatusDueSoon   = "due_soon"   // verilmedi, son güne DefaultDaysBefore gün ya da daha az
	StatusOverdue   = "overdue"    // verilmedi, son gün geçti
	StatusFiled     = "filed"      // süresinde verildi
	StatusFiledLate = "filed_late" // son günden sonra verildi
)

// ValidHireRule reports whether r is a known hire rule.
func ValidHireRule(r string) bool {
	for _, x := range HireRules {
		if x == r {
			return true
		}
	}
	return false
}

// Due is the last day to file the notice of kind for an event (start or
// exit) on day; rule applies to hire notices only.
func Due(kind, rule string, day time.Time) time.Time {
	d := dateOnly(day)
	if kind == KindExit {
		return d.AddDate(0, 0, ExitDays)
	}
	switch rule {
	case HireSameDay:
		return d
	case HireOneMonth:
		return d.AddDate(0, 1, 0)
	default:
		return d.AddDate(0, 0, -1)
	}
}

// Status is the state of a notice with last day due, filed on filed (nil:
// not filed) as of today; daysLeft is nil for a filed notice and negative
// when late.
func Status(due time.Time, filed *time.Time, today time.Time, daysBefore int) (string, *int) {
	due = dateOnly(due)
	if filed != nil {
		if dateOnly(*filed).After(due) {
			return StatusFiledLate, nil
		}
		return StatusFiled, nil
	}
	left := DaysBetween(dateOnly(today), due)
	switch {
	case left < 0:
		return StatusOverdue, &left
	case left <= daysBefore:
		return StatusDueSoon, &left
	default:
		return StatusPending, &left
	}
}

// DaysBetween counts calendar days from a to b (both dates, UTC midnight).
func DaysBetween(a, b time.Time) int {
	return int(dateOnly(b).Sub(dateOnly(a)).Hours() / 24)
}

var istanbul = func() *time.Location {
	if loc, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return loc
	}
	return time.FixedZone("TRT", 3*60*60)
}()

// Today is the calendar day of t in Europe/Istanbul, as a UTC midnight
// date (the form pgtype.Date uses).
func Today(t time.Time) time.Time {
	y, m, d := t.In(istanbul).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
