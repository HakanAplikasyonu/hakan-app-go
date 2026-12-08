package agenttasks

// Bir belgenin dosyaya neden girmediği (ya da neden kontrol istediği) sade
// sözle ve tek adımla: aynı metin görevin rapor satırında (hint), biten
// satırın görünen nedeninde (display.go) ve ön kontrolün belge sayısı
// satırında (preflight.go) kullanılır; üçü de dosya kurucunun raporunu okur.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
)

// Report reasons of the builder itself (the writers' own are in lucalists,
// receipts/usecase and accountingexport).
const (
	// ReasonNotExportable: the ledger has no account codes (işletme
	// defteri / serbest meslek); no Luca fiş file is written.
	ReasonNotExportable = "NOT_EXPORTABLE"
	// ReasonPlanUnknown: the taxpayer has no account plan loaded; the
	// accounts of the kind's file were not checked (Check row, no document).
	ReasonPlanUnknown = ae.IssuePlanUnknown
	// ReasonInvoicesSkipped: the pre-check leaves the invoices out (the
	// Luca account plan screen is not introduced).
	ReasonInvoicesSkipped = "INVOICES_SKIPPED"
	// ReasonNotInPlan is the plan gate's code.
	ReasonNotInPlan = lucalists.SkipNotInPlan
)

// reasonLabels: the short name of a reason (the summary) and the step to
// take (the row's hint). %s in a label is the account.
var reasonLabels = map[string]struct{ tr, en, stepTR, stepEN string }{
	receiptsusecase.LucaSkipNoAccount: {"hesap kodu yok", "no account code",
		"Belgeye hesap kodu seçin.", "Choose an account code for the document."},
	lucalists.SkipNoDate: {"tarihi yok", "no date",
		"Belgenin tarihini girin.", "Enter the document's date."},
	lucalists.SkipNoAmount: {"tutarı yok", "no amount",
		"Belgenin tutarını girin.", "Enter the document's amount."},
	lucalists.SkipUnbalanced: {"borç ve alacak tutmuyor", "debit and credit do not balance",
		"Tutarı ve KDV'yi kontrol edin.", "Check the amount and the VAT."},
	lucalists.SkipForeignCurrency: {"dövizli belge", "foreign currency",
		"Dövizli belge dosyayla gitmez; Luca'ya elle girin.", "A foreign currency document does not go by file; enter it in Luca by hand."},
	lucalists.SkipSameAccount: {"borç ve alacak aynı hesap", "debit and credit on the same account",
		"Karşı hesabı düzeltin.", "Correct the counter account."},
	lucalists.SkipZBreakdown: {"KDV kırılımı tutmuyor", "the VAT breakdown does not add up",
		"Z raporunun KDV satırlarını kontrol edin.", "Check the Z report's VAT lines."},
	lucalists.SkipGroupAccount: {"alt hesap değil: %s", "not a sub-account: %s",
		"Luca bu koda fiş kesmez. Belgede alt hesabı seçin ya da hesap planında alt hesap açın.",
		"Luca does not post on this code. Choose the sub-account on the document or open one in the account plan."},
	ReasonNotInPlan: {"hesap planında yok: %s", "not in the account plan: %s",
		"Hesap kodunu düzeltin ya da Hesap planı ekranından planı güncelleyin.",
		"Correct the account code or update the plan on the Account plan screen."},
	ae.IssueDocumentAlreadyExported: {"daha önce aktarıldı", "already exported",
		"Yeniden gönderilmez. Luca'da yoksa önceki aktarımı Programa aktarımlar listesinden kontrol edin.",
		"It is not sent again. If it is not in Luca, check the earlier transfer in the transfers list."},
	ReasonNotExportable: {"bu defter türünde hesap kodu yok", "this ledger type has no account codes",
		"İşletme defteri ve serbest meslek için Luca fiş dosyası üretilmez.", "No Luca voucher file is written for single-entry ledgers."},
	ReasonCariStepPending: {"yeni cariler Luca'da açılmadı", "the new counterparties are not opened in Luca",
		"Faturalar cariler açılınca gider.", "The invoices go once the counterparties are opened."},
	ReasonAccountStepPending: {"Luca hesap planı okunmadı", "Luca's chart of accounts is not read yet",
		"Belgeler, yardımcı Luca'daki hesapları okuyup eksikleri açınca gider.", "The documents go once the helper has read the accounts in Luca and opened the missing ones."},
	ae.IssueAccountNotOpen: {"hesap Luca'da açık değil: %s", "the account is not open in Luca: %s",
		"Yardımcı bu hesabı Luca'da açamadı. Hesabı Luca'da açın ya da belgede başka bir hesap seçin, sonra yeniden aktarın.",
		"The helper could not open this account in Luca. Open it in Luca or choose another account on the document, then transfer again."},
	ReasonInvoicesSkipped: {"hesap planı tanıtılmadığı için bu aktarımda gitmez", "left out of this transfer: the account plan is not introduced",
		"", ""},
	ReasonPlanUnknown: {"hesap planı yüklü değil, hesap kodları denetlenemedi", "no account plan loaded, the account codes were not checked",
		"Alt hesap olmayan koda yazan fişi Luca kesmez. Hesap planı ekranından mükellefin Luca planını yükleyin.",
		"Luca refuses a voucher on a code that is not a sub-account. Load the taxpayer's Luca plan on the Account plan screen."},
	lucalists.CheckItemAccount:         {"kalem hesabı seçilmemiş: %s", "item account not chosen: %s", stepFallbackTR, stepFallbackEN},
	lucalists.CheckCounterpartyAccount: {"cari hesabı bilinmiyor: %s", "counterparty account unknown: %s", stepFallbackTR, stepFallbackEN},
	lucalists.CheckVATAccount:          {"KDV hesabı bilinmiyor: %s", "VAT account unknown: %s", stepFallbackTR, stepFallbackEN},
	lucalists.CheckBankAccount:         {"banka hesabının kodu yok: %s", "the bank account has no code: %s", stepFallbackTR, stepFallbackEN},
	lucalists.CheckCounterAccount:      {"karşı hesap seçilmemiş: %s", "counter account not chosen: %s", stepFallbackTR, stepFallbackEN},
	lucalists.CheckMainAccount:         {"ana hesaba yazıldı: %s", "written on a main account: %s", stepFallbackTR, stepFallbackEN},
}

// A fallback account is a main account: Luca refuses it when the plan has
// sub-accounts under it, so the step is to choose the real account.
const (
	stepFallbackTR = "Genel hesaba yazıldı; Luca'da alt hesabı varsa fiş kesilmez. Belgeye hesap kodunu seçin."
	stepFallbackEN = "Written on the general account; Luca refuses it when that account has sub-accounts. Choose the account code on the document."
)

// reasonLabel is the short name of a reason; an unknown code stays as is.
func reasonLabel(reason, account string) LocalText {
	l, ok := reasonLabels[reason]
	if !ok {
		return LocalText{TR: reason, EN: reason}
	}
	return LocalText{TR: withAccount(l.tr, account), EN: withAccount(l.en, account)}
}

// withAccount fills the label's account; without one the ": %s" tail goes.
func withAccount(label, account string) string {
	if !strings.Contains(label, "%s") {
		return label
	}
	if account == "" {
		return strings.TrimSuffix(label, ": %s")
	}
	return fmt.Sprintf(label, account)
}

// rowHint is a report row in plain words: the reason, when it went (already
// exported) and the step to take. Nil for a reason the server does not know.
func rowHint(r ReportRow) *LocalText {
	l, ok := reasonLabels[r.Reason]
	if !ok {
		return nil
	}
	out := reasonLabel(r.Reason, r.Account)
	if d := dayOf(r.ExportedAt); d != "" {
		out.TR += " (" + d + ")"
		out.EN += " (" + d + ")"
	}
	out.TR, out.EN = upperFirst(out.TR)+".", upperFirst(out.EN)+"."
	if l.stepTR != "" {
		out.TR += " " + l.stepTR
		out.EN += " " + l.stepEN
	}
	return &out
}

// withHints fills the rows' hints (read side; hints are not stored).
func withHints(rows []ReportRow) []ReportRow {
	for i := range rows {
		rows[i].Hint = rowHint(rows[i])
	}
	return rows
}

// dayOf writes an RFC 3339 time as GG.AA.YYYY (Turkey's day); "" when unset.
func dayOf(ts string) string {
	if ts == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ""
	}
	return t.In(turkey).Format("02.01.2006")
}

// turkey is UTC+3 all year.
var turkey = time.FixedZone("TRT", 3*60*60)

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	switch r[0] {
	case 'i':
		r[0] = 'İ'
	case 'ı':
		r[0] = 'I'
	default:
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
	}
	return string(r)
}

// maxSummaryAccounts bounds the accounts named in one summary group.
const maxSummaryAccounts = 3

// summarize groups rows by reason: "hesap kodu yok (2), daha önce aktarıldı
// (1, son 07.12.2026), alt hesap değil: 780 (1)". Groups come in the order
// of their first row. A row without a document (a whole kind held back)
// names the reason only.
func summarize(rows []ReportRow) LocalText {
	type group struct {
		reason   string
		n        int
		docless  bool // a kind-wide reason: named without a count
		accounts []string
		latest   string
	}
	var order []string
	groups := map[string]*group{}
	for _, r := range rows {
		g := groups[r.Reason]
		if g == nil {
			g = &group{reason: r.Reason}
			groups[r.Reason] = g
			order = append(order, r.Reason)
		}
		if kindWide(r.Reason) {
			g.docless = true
		} else {
			g.n++
		}
		for _, a := range strings.Split(r.Account, ", ") {
			if a != "" && !contains(g.accounts, a) {
				g.accounts = append(g.accounts, a)
			}
		}
		if r.ExportedAt > g.latest {
			g.latest = r.ExportedAt
		}
	}
	var tr, en []string
	for _, k := range order {
		g := groups[k]
		sort.Strings(g.accounts)
		acc := g.accounts
		more := ""
		if len(acc) > maxSummaryAccounts {
			acc, more = acc[:maxSummaryAccounts], " …"
		}
		l := reasonLabel(g.reason, strings.Join(acc, ", ")+more)
		if g.docless {
			tr, en = append(tr, l.TR), append(en, l.EN)
			continue
		}
		countTR, countEN := fmt.Sprint(g.n), fmt.Sprint(g.n)
		if d := dayOf(g.latest); d != "" {
			countTR += ", son " + d
			countEN += ", latest " + d
		}
		tr = append(tr, l.TR+" ("+countTR+")")
		en = append(en, l.EN+" ("+countEN+")")
	}
	return LocalText{TR: strings.Join(tr, ", "), EN: strings.Join(en, ", ")}
}

// kindWide: the reason is about a whole kind, its row names no document.
func kindWide(reason string) bool {
	switch reason {
	case ReasonNotExportable, ReasonCariStepPending, ReasonAccountStepPending, ReasonInvoicesSkipped, ReasonPlanUnknown:
		return true
	}
	return false
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// rowsOfKind are the rows of one file kind.
func rowsOfKind(rows []ReportRow, kind string) []ReportRow {
	var out []ReportRow
	for _, r := range rows {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

// planUnknown reports whether a kind's file was written unchecked.
func planUnknown(rep ServerReport) bool {
	for _, r := range rep.Check {
		if r.Reason == ReasonPlanUnknown {
			return true
		}
	}
	return false
}
