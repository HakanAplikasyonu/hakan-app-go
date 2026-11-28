package agenttasks

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/pushtext"
)

func TestReportPeriods(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		kind       string
		in         ReportInput
		start, end string
		bad        bool
	}{
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-10"}, start: "2026-01", end: "2026-10"},
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-10", PeriodStart: "2026-07"}, start: "2026-07", end: "2026-10"},
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-11", PeriodStart: "2026-11"}, start: "2026-11", end: "2026-11"},
		{kind: KindPayrollExport, in: ReportInput{Period: "2026-10", PeriodStart: "2026-01"}, start: "", end: "2026-10"},
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-12"}, bad: true},
		{kind: KindPayrollExport, in: ReportInput{Period: "2026-1"}, bad: true},
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-10", PeriodStart: "2025-11"}, bad: true},
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-02", PeriodStart: "2026-03"}, bad: true},
		{kind: KindTrialBalanceExport, in: ReportInput{Period: "2026-02", PeriodStart: "2026-3"}, bad: true},
	}
	for _, c := range cases {
		start, end, err := ReportPeriods(c.kind, c.in, now)
		if c.bad {
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("%s %+v: err = %v", c.kind, c.in, err)
			}
			continue
		}
		if err != nil || start != c.start || end != c.end {
			t.Errorf("%s %+v = %q %q %v", c.kind, c.in, start, end, err)
		}
	}
}

func TestReportTexts(t *testing.T) {
	if got := ReportLabel(KindTrialBalanceExport, "2026-01", "2026-10"); got != "Ocak–Ekim 2026 mizanı" {
		t.Errorf("label = %q", got)
	}
	if got := ReportLabel(KindTrialBalanceExport, "2026-10", "2026-10"); got != "Ekim 2026 mizanı" {
		t.Errorf("one month label = %q", got)
	}
	if got := ReportLabel(KindPayrollExport, "", "2026-02"); got != "Şubat 2026 bordrosu" {
		t.Errorf("payroll label = %q", got)
	}
	title, body := ReportNotice(KindPayrollExport, "Örnek Ltd", "", "2026-10", true, "")
	if title != "Luca'dan bordro geldi" || body != "Örnek Ltd için Ekim 2026 bordrosu Luca'dan alındı ve HAKAN'a aktarıldı." {
		t.Errorf("ok notice = %q / %q", title, body)
	}
	title, body = ReportNotice(KindTrialBalanceExport, "Örnek Ltd", "2026-01", "2026-03", false, "Dosyada hesap kodu bulunamadı.")
	if title != "Luca'dan mizan alınamadı" || !strings.HasSuffix(body, "alınamadı. Dosyada hesap kodu bulunamadı.") || !strings.Contains(body, "Ocak–Mart 2026 mizanı") {
		t.Errorf("fail notice = %q / %q", title, body)
	}
	if got := reportFailText("FIRM_NOT_FOUND", ""); !strings.Contains(got, "Luca'da bulunamadı") {
		t.Errorf("firm text = %q", got)
	}
	if got := reportFailText("SCREEN_CHANGED", "  Ekran değişti  "); got != "Ekran değişti" {
		t.Errorf("message wins = %q", got)
	}
	if got := reportFailText("XYZ", ""); got == "" {
		t.Error("empty fallback")
	}
	if !IsReport(KindTrialBalanceExport) || !IsReport(KindPayrollExport) || IsReport(KindBulkExport) || IsReport(KindCariSync) {
		t.Error("IsReport")
	}
	if !pushtext.Known(NoticeReportReady) || !pushtext.Known(NoticeReportFailed) {
		t.Error("lock-screen texts missing for the report notifications")
	}
	if docKind(KindPayrollExport) != "payroll" || docKind(KindTrialBalanceExport) != "trial_balance" {
		t.Error("docKind")
	}
}
