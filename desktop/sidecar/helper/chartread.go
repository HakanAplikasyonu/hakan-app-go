package helper

// Luca'dan kurulum: luca_chart_read görevi. Yardımcı firmayı seçer (VKN/TCKN
// Luca başlığından doğrulanır; runner.process), "Hesap Planı Listesi"
// ekranını sınıf sınıf okur (ReadPlan: yalnız sınıf süzgeci ve "Sonraki
// Sayfa") ve okunan listeyi görev sonucuyla gönderir. Luca'ya hiçbir şey
// yazılmaz: Kaydet, Yükle, Sil, Gönder ya da Fiş Kes'e basılmaz.

import (
	"context"
	"errors"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
)

// CodeChartEmpty hesap planı listesi okundu ama hiç hesap gelmedi.
const CodeChartEmpty = "CHART_EMPTY"

// chartUnsupportedResult haritada hesap planı listesi yokken görevin sonucu.
func chartUnsupportedResult() TaskResult {
	return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeMapUnsupported,
		ErrorMessage: notes.Say("chart_unsupported")}
}

// chartRead luca_chart_read: Luca'da yalnızca okur ve planı döner.
func (r *Runner) chartRead(ctx context.Context, agent string, t Task, pos, total int) TaskResult {
	r.progress(ctx, agent, 1, 1, notes.Say("chart_reading", "n", pos, "total", total))
	plan, err := r.Helper.ReadPlan(ctx)
	if errors.Is(err, ErrNoPlanScreen) {
		return chartUnsupportedResult()
	}
	if err != nil {
		return failure(err, r.Helper)
	}
	return chartResult(plan)
}

// chartResult okumayı görev sonucuna çevirir: hiç hesap yoksa liste
// yüklenmemiştir, görev başarısız biter (sunucu boş planı almaz).
func chartResult(plan PlanRead) TaskResult {
	if len(plan.Accounts) == 0 {
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeChartEmpty, ErrorMessage: notes.Say("chart_empty")}
	}
	return TaskResult{Outcome: OutcomeDone, Plan: &plan}
}
