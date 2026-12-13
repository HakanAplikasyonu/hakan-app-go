package asistan

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
)

// Categories a file card is counted under.
const (
	CatZReport      = "z_report"
	CatExpense      = "expense"
	CatFuel         = "fuel"
	CatPurchase     = "purchase_invoice"
	CatReceipt      = "receipt"
	CatBank         = "bank_statement"
	CatEInvoice     = "e_invoice"
	CatPayroll      = "payroll"
	CatTrialBalance = "trial_balance"
	CatAccountPlan  = "account_plan"
	CatForeign      = "foreign_invoice"
	CatUnknown      = "unknown"
)

var categoryLabels = map[string]string{
	CatZReport: "Z raporu", CatExpense: "Masraf fişi", CatFuel: "Akaryakıt fişi", CatPurchase: "Alış faturası",
	CatReceipt: "Fiş", CatBank: "Banka ekstresi", CatEInvoice: "e-Fatura", CatPayroll: "Bordro dökümü",
	CatTrialBalance: "Mizan", CatAccountPlan: "Hesap planı", CatForeign: "Yabancı fatura", CatUnknown: "Tanınmadı",
}

// CategoryLabel is the Turkish name of a category.
func CategoryLabel(c string) string {
	if l, ok := categoryLabels[c]; ok {
		return l
	}
	return categoryLabels[CatUnknown]
}

func category(kind string, d *documents.Detail) string {
	switch kind {
	case documents.KindReceipt:
		rk := ""
		if d != nil {
			rk = d.ReceiptKind
		}
		switch rk {
		case extract.KindZReport:
			return CatZReport
		case extract.KindFuel:
			return CatFuel
		case extract.KindExpense:
			return CatExpense
		case extract.KindPurchaseInvoice:
			return CatPurchase
		}
		return CatReceipt
	case documents.KindBankStatement:
		return CatBank
	case documents.KindEInvoice:
		return CatEInvoice
	case documents.KindPayroll:
		return CatPayroll
	case documents.KindTrialBalance:
		return CatTrialBalance
	case documents.KindAccountPlan:
		return CatAccountPlan
	case documents.KindForeignInvoice:
		return CatForeign
	}
	return CatUnknown
}

// kindChoices are the answers of "Bu dosya ne?" (value → kind + receipt kind).
var kindChoices = []struct {
	value, kind, receipt, label string
}{
	{"z_report", documents.KindReceipt, extract.KindZReport, "Z raporu"},
	{"expense_receipt", documents.KindReceipt, extract.KindExpense, "Masraf fişi"},
	{"fuel_receipt", documents.KindReceipt, extract.KindFuel, "Akaryakıt fişi"},
	{"purchase_invoice", documents.KindReceipt, extract.KindPurchaseInvoice, "Alış faturası"},
	{"bank_statement", documents.KindBankStatement, "", "Banka ekstresi"},
	{"e_invoice", documents.KindEInvoice, "", "e-Fatura (XML)"},
	{"payroll", documents.KindPayroll, "", "Bordro dökümü"},
	{"trial_balance", documents.KindTrialBalance, "", "Mizan"},
	{"foreign_invoice", documents.KindForeignInvoice, "", "Yabancı fatura"},
}

// splitKind turns a question answer into the document kind and the receipt
// hint. A plain document kind (receipt, account_plan) is accepted too.
func splitKind(v string) (string, string, bool) {
	for _, c := range kindChoices {
		if c.value == v {
			return c.kind, c.receipt, true
		}
	}
	if documents.ValidChatKind(v) {
		return v, "", true
	}
	return "", "", false
}

func kindOptions() []Option {
	out := make([]Option, 0, len(kindChoices))
	for _, c := range kindChoices {
		out = append(out, Option{Value: c.value, Label: c.label})
	}
	return out
}

// question is what to ask about a waiting file: the kind first (it decides
// the permission and the intake), then the taxpayer, then the month.
func question(kind string, eng *uuid.UUID, reason string) *FileQuestion {
	switch {
	case kind == documents.KindUnknown || kind == "":
		return &FileQuestion{Code: AskKind, Text: "Bu dosya ne?", Options: kindOptions()}
	case eng == nil:
		return &FileQuestion{Code: AskTaxpayer, Text: "Hangi mükellefin?", Options: []Option{}}
	case strings.Contains(reason, "Dönem"):
		return &FileQuestion{Code: AskPeriod, Text: "Hangi ay?", Options: []Option{}}
	}
	return nil
}

func questionNote(q *FileQuestion) string {
	if q == nil {
		return ""
	}
	switch q.Code {
	case AskKind:
		return "Türünü anlayamadım."
	case AskTaxpayer:
		return "Dosyada mükellefi bulamadım."
	}
	return "Dönemi dosyadan okuyamadım."
}

var monthNames = []string{"", "Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}

// MonthLabel turns "2026-10" into "Ekim 2026".
func MonthLabel(p string) string {
	if len(p) != 7 {
		return p
	}
	m, err := strconv.Atoi(p[5:])
	if err != nil || m < 1 || m > 12 {
		return p
	}
	return monthNames[m] + " " + p[:4]
}

// shortTitle drops the company form ("Atlas Gıda Ticaret A.Ş." → "Atlas
// Gıda") for a card line.
func shortTitle(t string) string {
	ws := strings.Fields(t)
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		f := strings.ToLower(strings.Trim(w, ".,"))
		switch f {
		case "ticaret", "tic", "sanayi", "san", "ve", "a.ş", "aş", "ltd", "şti", "limited", "şirketi", "anonim", "a.s", "ltd.şti":
			continue
		}
		out = append(out, w)
	}
	if len(out) == 0 {
		return t
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return strings.Join(out, " ")
}

// fileCard turns a routed document into its chat card.
func fileCard(d documents.Document, batch string) FileCard {
	c := FileCard{
		UUID: d.UUID, FileName: d.FileName, Size: d.SizeBytes, Kind: d.Kind, State: d.Status,
		EngagementUUID: d.EngagementUUID, TaxpayerTitle: d.TaxpayerTitle, Period: d.Period,
		ResultUUID: d.ResultUUID, Detail: d.Detail, Batch: batch,
	}
	if d.Replayed || alreadyThere(d) {
		c.State = FileDuplicate
	}
	c.Category = category(d.Kind, d.Detail)
	parts := []string{CategoryLabel(c.Category)}
	if d.TaxpayerTitle != "" {
		parts = append(parts, shortTitle(d.TaxpayerTitle))
	}
	if d.Period != nil {
		parts = append(parts, MonthLabel(*d.Period))
	}
	c.Title = strings.Join(parts, " · ")
	if d.Detail != nil {
		c.Count = d.Detail.BankInserted + d.Detail.InvoiceAdded
		if d.Kind == documents.KindBankStatement && c.Count == 0 {
			c.Count = d.Detail.BankLines
		}
	}
	switch c.State {
	case FileDuplicate:
		if d.Replayed {
			c.Note = "Bu dosya zaten yüklenmiş (" + d.CreatedAt.Format("02.01.2006") + "); yeniden aktarılmadı."
		} else {
			c.Note = "Bu belge zaten yüklenmiş; yeniden aktarılmadı."
		}
	case FileImported:
		c.Note = importedNote(d)
	case FileNeedsMatch:
		c.Question = question(d.Kind, d.EngagementUUID, d.Reason)
		c.Note = d.Reason
		if c.Question != nil && c.Note == "" {
			c.Note = questionNote(c.Question)
		}
	default:
		c.Note = d.Reason
	}
	c.Link = cardLink(c)
	return c
}

// alreadyThere reports an imported file that added nothing because all of
// it was already in the books (an e-invoice imported before, a statement
// whose every line exists): the chat shows it as "zaten yüklenmiş".
func alreadyThere(d documents.Document) bool {
	det := d.Detail
	if d.Status != FileImported || det == nil {
		return false
	}
	switch d.Kind {
	case documents.KindEInvoice:
		return det.InvoiceDuplicate > 0 && det.InvoiceAdded == 0 && det.InvoiceFailed == 0
	case documents.KindBankStatement:
		return det.BankStatus == statement.IntakeReplayed || (det.BankLines > 0 && det.BankInserted == 0 && det.BankStatus != statement.IntakePending)
	}
	return false
}

func importedNote(d documents.Document) string {
	det := d.Detail
	if det == nil {
		switch d.Kind {
		case documents.KindPayroll, documents.KindTrialBalance, documents.KindAccountPlan:
			return "İçe aktarıldı."
		case documents.KindForeignInvoice:
			return "KDV2 taslağı açıldı; kontrol edip onaylayın."
		}
		return "Kaydedildi."
	}
	switch d.Kind {
	case documents.KindReceipt:
		switch det.ReceiptStatus {
		case "draft":
			return "Okundu; onayınızı bekliyor."
		case "processing":
			return "Okunuyor; birkaç saniye içinde listede."
		case "duplicate":
			return "Aynı fiş daha önce okunmuş."
		case "failed":
			return "Kaydedildi; fotoğraf otomatik okunamadı, alanları elle doldurun."
		}
		return "Kaydedildi."
	case documents.KindBankStatement:
		switch det.BankStatus {
		case statement.IntakePending:
			return "Kontrol bekliyor: " + bankReason(det.BankReason)
		case statement.IntakeReplayed:
			return "Bu ekstre daha önce gelmiş; yeni hareket yok."
		}
		if det.BankInserted == 0 && det.BankLines > 0 {
			return fmt.Sprintf("%d hareketin hepsi zaten vardı.", det.BankLines)
		}
		return fmt.Sprintf("%d hareket aktarıldı.", det.BankInserted)
	case documents.KindEInvoice:
		if det.InvoiceTotal > 0 {
			n := fmt.Sprintf("%d fatura eklendi", det.InvoiceAdded)
			if det.InvoiceDuplicate > 0 {
				n += fmt.Sprintf(", %d zaten vardı", det.InvoiceDuplicate)
			}
			if det.InvoiceFailed > 0 {
				n += fmt.Sprintf(", %d okunamadı", det.InvoiceFailed)
			}
			return n + "."
		}
		return "Sıraya alındı; faturalar birazdan listede."
	}
	return "İçe aktarıldı."
}

func bankReason(r string) string {
	switch r {
	case statement.ReasonBalanceBreak:
		return "bakiyeler tutmuyor."
	case statement.ReasonNoBalance:
		return "bakiye bilgisi yok."
	case statement.ReasonNoAccount:
		return "hesap kayıtlı değil; Banka sayfasında hesabı seçin."
	case statement.ReasonUnreadable:
		return "dosya okunamadı."
	case statement.ReasonRowErrors:
		return "bazı satırlar okunamadı."
	}
	return "Banka sayfasında bakın."
}

// cardLink: where the file landed ("Ay ekranında aç").
func cardLink(c FileCard) *Link {
	if c.EngagementUUID == nil || (c.State != FileImported && c.State != FileDuplicate) {
		if c.State == FileNeedsMatch || c.State == FileFailed {
			return &Link{Screen: ScreenAgentDocs, Label: "Bekleyen dosyalar"}
		}
		return nil
	}
	period := ""
	if c.Period != nil {
		period = *c.Period
	}
	l := &Link{EngagementUUID: c.EngagementUUID, Period: period, Screen: ScreenMonth, Label: "Ay ekranında aç"}
	switch c.Category {
	case CatZReport:
		l.Screen, l.Label = ScreenZReports, "Z raporlarında aç"
	case CatExpense, CatFuel, CatPurchase, CatReceipt:
		l.Screen, l.Label = ScreenExpenses, "Masraflarda aç"
	case CatBank:
		l.Screen, l.Label = ScreenBank, "Bankada aç"
	case CatEInvoice:
		l.Screen, l.Label = ScreenInvoices, "Faturalarda aç"
	case CatPayroll:
		l.Screen, l.Label = ScreenPayroll, "Bordroda aç"
	case CatTrialBalance:
		l.Screen, l.Label = ScreenTrialBalance, "Mizanda aç"
	case CatAccountPlan:
		l.Screen, l.Label = ScreenAccountPlan, "Hesap planında aç"
	case CatForeign:
		l.Screen, l.Label = ScreenForeign, "Yabancı faturalarda aç"
	}
	if period != "" && l.Screen != ScreenAccountPlan {
		l.Screen, l.Label = ScreenMonth, "Ay ekranında aç"
	}
	return l
}

// BatchSummary is the line after a drop: "12 dosya: 5 masraf, 3 Z raporu,
// 1 banka ekstresi (48 hareket), 2 e-Fatura, 1 tanınmadı".
func BatchSummary(cards []FileCard) string {
	if len(cards) == 0 {
		return ""
	}
	order := []string{CatExpense, CatFuel, CatReceipt, CatPurchase, CatZReport, CatBank, CatEInvoice, CatPayroll, CatTrialBalance, CatAccountPlan, CatForeign}
	words := map[string]string{
		CatExpense: "masraf", CatFuel: "akaryakıt fişi", CatReceipt: "fiş", CatPurchase: "alış faturası",
		CatZReport: "Z raporu", CatBank: "banka ekstresi", CatEInvoice: "e-Fatura", CatPayroll: "bordro",
		CatTrialBalance: "mizan", CatAccountPlan: "hesap planı", CatForeign: "yabancı fatura",
	}
	count := map[string]int{}
	moves := 0
	unknown, waiting, dup := 0, 0, 0
	for _, c := range cards {
		switch {
		case c.State == FileDuplicate:
			dup++
		case c.Category == CatUnknown:
			unknown++
		case c.State == FileNeedsMatch || c.State == FileFailed:
			waiting++
			count[c.Category]++
		default:
			count[c.Category]++
		}
		if c.Category == CatBank && c.Detail != nil {
			moves += c.Detail.BankInserted
		}
	}
	var parts []string
	for _, k := range order {
		if n := count[k]; n > 0 {
			p := fmt.Sprintf("%d %s", n, words[k])
			if k == CatBank && moves > 0 {
				p += fmt.Sprintf(" (%d hareket)", moves)
			}
			parts = append(parts, p)
		}
	}
	if unknown > 0 {
		parts = append(parts, fmt.Sprintf("%d tanınmadı", unknown))
	}
	if dup > 0 {
		parts = append(parts, fmt.Sprintf("%d zaten yüklü", dup))
	}
	s := fmt.Sprintf("%d dosya: %s", len(cards), strings.Join(parts, ", "))
	if waiting > 0 {
		s += fmt.Sprintf(" · %d dosya sizi bekliyor", waiting)
	}
	return s
}
