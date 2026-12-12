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
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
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
	// Açık aktarım: aynı mükellef + dönem + tür için ikinci görev açılmaz;
	// başka türün açık aktarımı engel değildir (göç 000302).
	open, err := s.q.HasOpenLucaExport(ctx, db.HasOpenLucaExportParams{OrganizationID: sc.OrganizationID, EngagementID: e.ID, Period: period, Kinds: kinds})
	if err != nil {
		return nil, 0, err
	}
	if open {
		out = append(out, row(CheckOpenTask, CheckError, "", LocalText{
			TR: "Bu mükellefin bu dönem için seçilen türlerden birinde açık bir aktarımı var; o bitmeden aynı tür yeniden gönderilmez. Başka türleri seçebilir ya da Programa aktarımlar listesinden izleyip iptal edebilirsiniz.",
			EN: "This taxpayer already has an open transfer of one of the chosen kinds for the period; the same kind does not go again until it ends. Choose other kinds, or follow or cancel it in the transfers list.",
		}))
	}

	rep, err := s.previewFiles(ctx, sc, e, period, kinds, includeExported)
	if err != nil {
		return nil, 0, err
	}
	// Yeni cari gerektiren faturalar: aktarımın ilk adımı carileri Luca'da
	// açar, fatura dosyaları ondan sonra kurulur (CariStep). Kuru çalıştırma
	// bu faturaları 120 / 320 ana hesabında görüp eler; cari açılınca
	// gidecekleri için gidecek sayılır.
	var needCari []db.ListInvoicesNeedingCariRow
	if hasKind(kinds, FileIncoming) || hasKind(kinds, FileOutgoing) {
		needCari, err = s.q.ListInvoicesNeedingCari(ctx, db.ListInvoicesNeedingCariParams{
			TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID, Lim: maxNewCariCount + 1,
		})
		if err != nil {
			return nil, 0, err
		}
	}
	if skipInvoices {
		rep = holdInvoices(rep)
	} else if s.lucaAccountsKnown() {
		numbers := make(map[string]bool, len(needCari))
		for _, d := range needCari {
			numbers[d.InvoiceNumber] = true
		}
		rep = countCariWaiting(rep, numbers)
	}
	// Belge türü kodları dosyaya girecek belgelere bakar.
	going := map[string]int64{}
	for _, c := range rep.Counts {
		going[c.Kind] = int64(c.Going)
	}
	count := docCountCheck(row, kinds, rep)
	count.Counts = kindRows(kinds, rep)
	out = append(out, docTypesCheck(row, kinds, going, codes), count)
	if planUnknown(rep) {
		out = append(out, row(CheckPlan, CheckWarn, "", *rowHint(ReportRow{Reason: ReasonPlanUnknown})))
	}
	if len(needCari) > 0 {
		out = append(out, newCariCheck(row, len(needCari), skipInvoices))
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

// cariMain is the main account an invoice without a cari account falls
// back to: the seller of an incoming invoice (320), the buyer of an outgoing
// one (120).
var cariMain = map[string]string{FileIncoming: "320", FileOutgoing: "120"}

// countCariWaiting counts the invoices that the dry run left out only
// because their counterparty has no cari account yet. Such an invoice has a
// single reason, "group account" on its kind's cari main account, and is
// among the invoices that need a new cari (needCari: invoice numbers). The
// export's cari step opens those accounts before the invoice files are
// built, so the invoice goes; without this a period of such invoices could
// never start the step that unblocks it.
func countCariWaiting(rep ServerReport, needCari map[string]bool) ServerReport {
	if len(needCari) == 0 {
		return rep
	}
	type doc struct{ kind, no string }
	reasons := map[doc]int{}
	for _, r := range rep.Skipped {
		reasons[doc{r.Kind, r.DocumentNo}]++
	}
	waits := func(r ReportRow) bool {
		main, ok := cariMain[r.Kind]
		return ok && r.DocumentNo != "" && r.Reason == lucalists.SkipGroupAccount && r.Account == main &&
			needCari[r.DocumentNo] && reasons[doc{r.Kind, r.DocumentNo}] == 1
	}
	moved := map[string]int{}
	kept := make([]ReportRow, 0, len(rep.Skipped))
	for _, r := range rep.Skipped {
		if waits(r) {
			moved[r.Kind]++
			continue
		}
		kept = append(kept, r)
	}
	if len(moved) == 0 {
		return rep
	}
	rep.Skipped = kept
	counts := make([]KindCount, len(rep.Counts))
	copy(counts, rep.Counts)
	for i, c := range counts {
		counts[i].Going = c.Going + moved[c.Kind]
	}
	rep.Counts = counts
	return rep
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

// kindRows is the doc_count row's per-kind list (#1165): every chosen kind
// on its own row, in upload order, with its count and, when some of its
// documents stay out, why. A chosen kind without documents is a 0 row, so
// the window says "Satış faturaları: 0" instead of leaving it out.
func kindRows(kinds []string, rep ServerReport) []KindCount {
	counts := map[string]KindCount{}
	for _, c := range rep.Counts {
		counts[c.Kind] = c
	}
	out := make([]KindCount, 0, len(kinds))
	for _, k := range kinds {
		c, ok := counts[k]
		if !ok {
			c = KindCount{Kind: k}
		}
		c.Why = nil
		left := append(rowsOfKind(rep.Skipped, k), rowsOfKind(rep.AlreadyExported, k)...)
		if len(left) > 0 && (c.Total == 0 || c.Going < c.Total) {
			why := summarize(left)
			c.Why = &why
		}
		out = append(out, c)
	}
	return out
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
