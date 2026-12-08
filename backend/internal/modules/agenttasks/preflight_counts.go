package agenttasks

// Ön kontrolün mükellef satırlarından belge sayısı, açık aktarım, hesap
// planı ve yeni cari satırları. Sayılar dosya kurucunun kuru
// çalıştırmasından gelir (Builder.Build, DryRun): görev açılınca yazılacak
// dosyalarla aynı yazıcılar, aynı çift aktarım koruması, aynı plan denetimi.

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// maxNewCariCount bounds the new_cari row's count ("500+").
const maxNewCariCount = 500

type rowFn func(key, status, action string, m LocalText) PreflightCheck

// countChecks are the taxpayer's rows after the firm row: an open transfer
// of the period, the document type codes, the document count and, when they
// apply, the missing account plan and the invoices that need a new cari.
// The number is the taxpayer's documents left out as already exported.
func (s *Service) countChecks(ctx context.Context, sc Scope, e db.ListHelperEngagementsRow, period string,
	kinds []string, skipInvoices, includeExported bool, codes map[string]string, row rowFn) ([]PreflightCheck, int, error) {
	var out []PreflightCheck
	// Açık aktarım: aynı mükellef + dönem için ikinci görev açılmaz.
	open, err := s.q.HasOpenLucaExport(ctx, db.HasOpenLucaExportParams{OrganizationID: sc.OrganizationID, EngagementID: e.ID, Period: period})
	if err != nil {
		return nil, 0, err
	}
	if open {
		out = append(out, row(CheckOpenTask, CheckError, "", LocalText{
			TR: "Bu mükellefin bu dönem için açık bir aktarımı var; o bitmeden yenisi açılmaz. Programa aktarımlar listesinden izleyin ya da iptal edin.",
			EN: "This taxpayer already has an open transfer for the period; a new one does not start until it ends. Follow or cancel it in the transfers list.",
		}))
	}

	rep, err := s.previewFiles(ctx, sc, e, period, kinds, includeExported)
	if err != nil {
		return nil, 0, err
	}
	if skipInvoices {
		rep = holdInvoices(rep)
	}
	// Belge türü kodları dosyaya girecek belgelere bakar.
	going := map[string]int64{}
	for _, c := range rep.Counts {
		going[c.Kind] = int64(c.Going)
	}
	count := docCountCheck(row, kinds, rep)
	count.Counts = rep.Counts
	out = append(out, docTypesCheck(row, kinds, going, codes), count)
	if planUnknown(rep) {
		out = append(out, row(CheckPlan, CheckWarn, "", *rowHint(ReportRow{Reason: ReasonPlanUnknown})))
	}

	// Yeni cari gerektiren faturalar ayrı satır.
	if hasKind(kinds, FileIncoming) || hasKind(kinds, FileOutgoing) {
		docs, err := s.q.ListInvoicesNeedingCari(ctx, db.ListInvoicesNeedingCariParams{
			TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID, Lim: maxNewCariCount + 1,
		})
		if err != nil {
			return nil, 0, err
		}
		if len(docs) > 0 {
			out = append(out, newCariCheck(row, len(docs), skipInvoices))
		}
	}
	return out, len(rep.AlreadyExported), nil
}

func newCariCheck(row rowFn, n int, skipInvoices bool) PreflightCheck {
	num := fmt.Sprint(n)
	if n > maxNewCariCount {
		num = fmt.Sprintf("%d+", maxNewCariCount)
	}
	if skipInvoices {
		return row(CheckNewCari, CheckWarn, "", LocalText{
			TR: num + " faturanın karşı tarafı için Luca'da yeni cari gerekiyor. Hesap planı tanıtılmadığı için faturalar bu aktarımda gitmez; carileri Luca'da açın.",
			EN: num + " invoices need a new counterparty account in Luca. Invoices are left out of this transfer (the account plan is not introduced); open the accounts in Luca.",
		})
	}
	return row(CheckNewCari, CheckWarn, "", LocalText{
		TR: num + " faturanın karşı tarafı için Luca'da yeni cari gerekiyor. Aktarımın ilk adımı bu carileri açar; açılamazsa faturalar bekler, diğer belgeler gider.",
		EN: num + " invoices need a new counterparty account in Luca. The transfer's first step opens them; if it cannot, the invoices wait and the other documents go.",
	})
}

// previewFiles is the file builder's dry run for one taxpayer: what a task
// opened now would write, so the pre-check's numbers are the files'
// numbers. Without a builder (no storage) it falls back to the loose
// candidate count.
func (s *Service) previewFiles(ctx context.Context, sc Scope, e db.ListHelperEngagementsRow, period string, kinds []string, includeExported bool) (ServerReport, error) {
	if s.builder == nil {
		c, err := s.q.LucaExportCandidateCounts(ctx, db.LucaExportCandidateCountsParams{
			TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID,
		})
		if err != nil {
			return ServerReport{}, err
		}
		loose := map[string]int64{
			FileBank: c.Bank, FileZ: c.Z, FileIncoming: c.IncomingInvoices, FileOutgoing: c.OutgoingInvoices,
			FileExpenses: c.Expenses, FileJournals: c.Journals,
		}
		rep := ServerReport{}
		for _, k := range kinds {
			if n := int(loose[k]); n > 0 {
				rep.Counts = append(rep.Counts, KindCount{Kind: k, Total: n, Going: n})
			}
		}
		return rep, nil
	}
	built, err := s.builder.Build(ctx, s.q, BuildInput{
		OrganizationID: sc.OrganizationID, EngagementID: e.ID, EngagementUUID: e.Uuid, EngagementStatus: e.Status,
		EngagementStartedAt: e.StartedAt.Time, TaxpayerID: e.TaxpayerID, TaxpayerUUID: e.TaxpayerUuid,
		Period: period, Kinds: kinds, UserID: sc.UserID, DryRun: true, IncludeExported: includeExported,
	})
	if err != nil {
		return ServerReport{}, err
	}
	return built.Report, nil
}

// holdInvoices marks the invoices as left out of the run (skip_invoices):
// they stay in the count, none goes.
func holdInvoices(rep ServerReport) ServerReport {
	for i, c := range rep.Counts {
		if c.Kind == FileIncoming || c.Kind == FileOutgoing {
			rep.Counts[i].Going = 0
			rep.Skipped = append(rep.Skipped, ReportRow{Kind: c.Kind, Reason: ReasonInvoicesSkipped})
		}
	}
	return rep
}

// docCountCheck says, per kind, how many documents the period has, how many
// go into a file and why the rest do not: "3 masraf (1 aktarılacak, 2
// girmeyecek: hesap kodu yok (1), daha önce aktarıldı (1, son 07.12.2026))".
// Nothing would go: error (the taxpayer gets no task). Documents left out
// for a reason the office can fix: warning.
func docCountCheck(row rowFn, kinds []string, rep ServerReport) PreflightCheck {
	counts := map[string]KindCount{}
	for _, c := range rep.Counts {
		counts[c.Kind] = c
	}
	var tr, en []string
	going := 0
	for _, k := range kinds {
		left := append(rowsOfKind(rep.Skipped, k), rowsOfKind(rep.AlreadyExported, k)...)
		c := counts[k]
		if c.Total == 0 {
			if len(left) > 0 { // a kind that cannot go at all (NOT_EXPORTABLE)
				why := summarize(left)
				tr = append(tr, kindLabels[k][0]+": "+why.TR)
				en = append(en, kindLabels[k][1]+": "+why.EN)
			}
			continue
		}
		going += c.Going
		partTR, partEN := fmt.Sprintf("%d %s", c.Total, kindLabels[k][0]), fmt.Sprintf("%d %s", c.Total, kindLabels[k][1])
		if c.Going < c.Total {
			why := summarize(left)
			partTR += fmt.Sprintf(" (%d aktarılacak, %d girmeyecek: %s)", c.Going, c.Total-c.Going, why.TR)
			partEN += fmt.Sprintf(" (%d will go, %d will not: %s)", c.Going, c.Total-c.Going, why.EN)
		}
		tr, en = append(tr, partTR), append(en, partEN)
	}
	if len(tr) == 0 {
		return row(CheckDocCount, CheckError, "", LocalText{
			TR: "Bu dönemde aktarılacak onaylı belge yok.",
			EN: "The period has no approved document to transfer.",
		})
	}
	m := LocalText{
		TR: "Dönemdeki belgeler: " + strings.Join(tr, ", ") + ".",
		EN: "Documents of the period: " + strings.Join(en, ", ") + ".",
	}
	switch {
	case going == 0:
		m.TR, m.EN = "Bu dönemde dosyaya girecek belge yok. "+m.TR, "No document of the period would go into a file. "+m.EN
		return row(CheckDocCount, CheckError, "", m)
	case len(rep.Skipped) > 0:
		return row(CheckDocCount, CheckWarn, "", m)
	}
	return row(CheckDocCount, CheckOK, "", m)
}

// skippable: an error row that leaves its taxpayer out of the run instead
// of stopping it (nothing to send, or the period has an open transfer).
func skippable(key string) bool { return key == CheckDocCount || key == CheckOpenTask }

// blocking: an error row other than a skipped taxpayer's (the others
// still go).
func blocking(cs []PreflightCheck) bool {
	for _, c := range cs {
		if c.Status == CheckError && !skippable(c.Key) {
			return true
		}
	}
	return false
}

// allEmpty: taxpayers were chosen and every one of them is skipped.
func allEmpty(cs []PreflightCheck, chosen bool) bool {
	if !chosen {
		return false
	}
	seen, skipped := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, c := range cs {
		if c.EngagementUUID == nil {
			continue
		}
		seen[*c.EngagementUUID] = true
		if c.Status == CheckError && skippable(c.Key) {
			skipped[*c.EngagementUUID] = true
		}
	}
	return len(skipped) == len(seen)
}
