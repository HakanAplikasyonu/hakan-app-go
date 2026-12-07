package agenttasks

// Ön kontrol (Luca aktarım akışı tasarımı, 1): "Luca'ya aktar"a basınca
// görev hemen açılmaz; önce yardımcının, ekran tanıtmanın, Luca firmasının,
// belge türü kodlarının, hesap planının ve belge sayısının durumu satır
// satır gösterilir. Kırmızı (error) satır varken aktarım başlamaz (409
// PRECHECK_FAILED); hesap planı sarı (warn) ise faturalar atlanarak
// (skip_invoices) başlar.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Preflight check keys, statuses and actions.
const (
	CheckHelper    = "helper"
	CheckDiscovery = "discovery"
	CheckFirm      = "firm"
	CheckDocTypes  = "doc_types"
	CheckAccounts  = "accounts"
	CheckDocCount  = "doc_count"

	CheckOK    = "ok"
	CheckWarn  = "warn"
	CheckError = "error"

	ActionOpenHelper      = "open_helper"
	ActionFinishDiscovery = "finish_discovery"
	ActionChooseFirm      = "choose_firm"
	ActionDocTypes        = "set_doc_types"
	ActionSkipInvoices    = "skip_invoices"
	ActionAccountPlan     = "introduce_account_plan"
	// ActionFirstImport: the auto export waits for the firm's first
	// export, started by hand and confirmed in the panel (auto.go).
	ActionFirstImport = "confirm_first_import"
)

// LocalText is a message in Turkish and English.
type LocalText struct {
	TR string `json:"tr"`
	EN string `json:"en"`
}

// PreflightCheck is one row of the pre-check window. EngagementUUID and
// TaxpayerTitle are set on the taxpayer's rows (firm, doc_types,
// doc_count); office rows (helper, discovery, accounts) have none.
type PreflightCheck struct {
	Key            string     `json:"key"`
	Status         string     `json:"status"`
	Message        LocalText  `json:"message"`
	Action         string     `json:"action"`
	EngagementUUID *uuid.UUID `json:"engagement_uuid"`
	TaxpayerTitle  string     `json:"taxpayer_title"`
}

// Preflight is the pre-check of a "Luca'ya aktar" run. CanStart: no error
// row except an empty taxpayer (doc_count; that taxpayer gets no task).
// SkipInvoices: the account plan cannot be read, invoices are left out.
type Preflight struct {
	Period       string           `json:"period"`
	Checks       []PreflightCheck `json:"checks"`
	CanStart     bool             `json:"can_start"`
	SkipInvoices bool             `json:"skip_invoices"`
}

// PreflightInput: the period, the taxpayers (none: office rows only) and
// the file kinds (empty: all).
type PreflightInput struct {
	Period          string
	EngagementUUIDs []uuid.UUID
	Kinds           []string
}

// strongFirmScore: a Luca company name this close to the taxpayer's title
// is the single candidate the helper would pick.
const strongFirmScore = 0.9

// docTypeOf is the document type a file kind writes (the Luca belge türü
// it needs); journals carry their own types and are not checked here.
var docTypeOf = map[string]string{
	FileBank: "bank_transaction", FileZ: "z_report", FileIncoming: "invoice", FileOutgoing: "invoice", FileExpenses: "receipt",
}

// Preflight runs the pre-check. The helper row reads the office's runner
// (polled within HelperOnlineWithin) and its heartbeat; the firm row the
// confirmed or learned Luca name, else the single close name of the Luca
// company list; the account plan row the served Luca map.
func (s *Service) Preflight(ctx context.Context, sc Scope, in PreflightInput) (Preflight, error) {
	period := strings.TrimSpace(in.Period)
	if !periodq.Valid(period) {
		return Preflight{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	if len(in.EngagementUUIDs) > maxRunEngagements {
		return Preflight{}, fmt.Errorf("%w: choose at most %d taxpayers", ErrInvalid, maxRunEngagements)
	}
	kinds, err := NormalizeKinds(in.Kinds)
	if err != nil {
		return Preflight{}, err
	}
	out := Preflight{Period: period, Checks: []PreflightCheck{}}
	now := s.clock()

	// Yardımcı ve ekran tanıtma.
	var runner *db.GetHelperRunnerStateRow
	if st, err := s.q.GetHelperRunnerState(ctx, sc.OrganizationID); err == nil {
		runner = &st
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Preflight{}, err
	}
	out.Checks = append(out.Checks, helperCheck(runner, now), discoveryCheck(runner))

	// Hesap planı: yalnız fatura seçildiyse önemli.
	invoices := hasKind(kinds, FileIncoming) || hasKind(kinds, FileOutgoing)
	accounts := PreflightCheck{Key: CheckAccounts, Status: CheckOK, Message: LocalText{
		TR: "Hesap planı okunabiliyor.", EN: "The account plan can be read.",
	}}
	if invoices && !s.lucaAccountsKnown() {
		out.SkipInvoices = true
		accounts = PreflightCheck{Key: CheckAccounts, Status: CheckWarn, Action: ActionSkipInvoices, Message: LocalText{
			TR: "Hesap planı tanıtılmadı. Faturalar atlanır; masraf, Z ve banka aktarılır.",
			EN: "The account plan is not introduced. Invoices are skipped; expenses, Z reports and bank go.",
		}}
	}
	out.Checks = append(out.Checks, accounts)

	if len(in.EngagementUUIDs) > 0 {
		engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
			OrganizationID: sc.OrganizationID, Uuids: in.EngagementUUIDs, AllEngagements: sc.ReadAll, UserID: sc.UserID,
		})
		if err != nil {
			return Preflight{}, err
		}
		if len(engs) == 0 {
			return Preflight{}, ErrNotFound
		}
		list, err := s.lucaCompanyList(ctx, sc)
		if err != nil {
			return Preflight{}, err
		}
		org, err := s.q.GetOrganizationByID(ctx, sc.OrganizationID)
		if err != nil {
			return Preflight{}, err
		}
		codes := accountingexport.LucaDocTypes(org.Settings)
		effective := kinds
		if out.SkipInvoices {
			effective = withoutInvoices(kinds)
		}
		for _, e := range engs {
			rows, err := s.taxpayerChecks(ctx, sc, e, period, effective, list.Names, codes)
			if err != nil {
				return Preflight{}, err
			}
			out.Checks = append(out.Checks, rows...)
		}
	}
	out.CanStart = !blocking(out.Checks) && !allEmpty(out.Checks, len(in.EngagementUUIDs) > 0)
	return out, nil
}

func (s *Service) taxpayerChecks(ctx context.Context, sc Scope, e db.ListHelperEngagementsRow, period string,
	kinds []string, names []string, codes map[string]string) ([]PreflightCheck, error) {
	eng := e.Uuid
	row := func(key, status, action string, m LocalText) PreflightCheck {
		return PreflightCheck{Key: key, Status: status, Action: action, Message: m, EngagementUUID: &eng, TaxpayerTitle: e.TaxpayerTitle}
	}
	var out []PreflightCheck

	// Luca firması.
	label := ""
	if m, err := s.q.GetLucaCompanyLabel(ctx, db.GetLucaCompanyLabelParams{OrganizationID: sc.OrganizationID, EngagementID: e.ID}); err == nil {
		label = m.LucaCompanyLabel
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	verified, err := s.q.HasLucaImportBefore(ctx, db.HasLucaImportBeforeParams{OrganizationID: sc.OrganizationID, EngagementID: e.ID, TaskID: 0})
	if err != nil {
		return nil, err
	}
	out = append(out, firmCheck(row, e.TaxpayerTitle, label, names, verified))

	// Belge sayısı ve belge türü kodları.
	c, err := s.q.LucaExportCandidateCounts(ctx, db.LucaExportCandidateCountsParams{
		TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID,
	})
	if err != nil {
		return nil, err
	}
	counts := map[string]int64{
		FileBank: c.Bank, FileZ: c.Z, FileIncoming: c.IncomingInvoices, FileOutgoing: c.OutgoingInvoices,
		FileExpenses: c.Expenses, FileJournals: c.Journals,
	}
	out = append(out, docTypesCheck(row, kinds, counts, codes), docCountCheck(row, kinds, counts))
	return out, nil
}

func helperCheck(r *db.GetHelperRunnerStateRow, now time.Time) PreflightCheck {
	ck := PreflightCheck{Key: CheckHelper}
	if r == nil || !r.HelperSeenAt.Valid {
		ck.Status, ck.Action = CheckError, ActionOpenHelper
		ck.Message = LocalText{
			TR: "Aktarıcı bilgisayar yok. Masaüstü uygulamasında Ayarlar → “Bu bilgisayar aktarıcı olsun”u seçin.",
			EN: "No transfer computer. In the desktop app choose Settings → “Use this computer for transfers”.",
		}
		return ck
	}
	since := now.Sub(r.HelperSeenAt.Time)
	if since <= HelperOnlineWithin*time.Second {
		ck.Status = CheckOK
		ck.Message = LocalText{
			TR: fmt.Sprintf("Yardımcı çalışıyor (son görülme %d sn önce).", int(since.Seconds())),
			EN: fmt.Sprintf("The helper is working (last seen %d s ago).", int(since.Seconds())),
		}
		return ck
	}
	if r.Busy > 0 {
		// Yardımcı görev sürerken yeni görev yoklamaz: "kapalı" değil, meşgul.
		// En sık neden Luca'da Fiş Kes'i müşavirin tamamlamasını beklemesi.
		ck.Status = CheckError
		ck.Message = LocalText{
			TR: "Yardımcı başka bir aktarımı sürdürüyor. Luca'da Fiş Kes bekleyen dosya varsa tamamlayıp Luca'da başka bir ekrana geçin; o görev kapanınca “Yeniden kontrol et”e basın.",
			EN: "The helper is busy with another transfer. If a file is waiting for Fiş Kes in Luca, finish it and move to another Luca screen; press “Check again” once that task closes.",
		}
		return ck
	}
	hb := helperBeatOf(r.LastHeartbeat)
	whyTR, whyEN := "", ""
	if hb.BrowserOpen != nil && !*hb.BrowserOpen {
		whyTR, whyEN = " Sebep: Edge penceresi kapatıldı.", " Reason: the Edge window was closed."
	} else if hb.Enabled != nil && !*hb.Enabled {
		whyTR, whyEN = " Sebep: “Yardımcıyı aç” kapalı.", " Reason: “Start helper” is off."
	} else if hb.LastError != "" {
		whyTR, whyEN = " Son hata: "+hb.LastError+".", " Last error: "+hb.LastError+"."
	}
	ck.Status, ck.Action = CheckError, ActionOpenHelper
	ck.Message = LocalText{
		TR: fmt.Sprintf("Yardımcı çalışmıyor (son görülme %s önce). Müşavirin bilgisayarında HAKAN'ı açıp “Yardımcıyı aç”a basın.%s", ago(since), whyTR),
		EN: fmt.Sprintf("The helper is not running (last seen %s ago). Open HAKAN on the accountant's computer and press “Start helper”.%s", agoEN(since), whyEN),
	}
	return ck
}

func discoveryCheck(r *db.GetHelperRunnerStateRow) PreflightCheck {
	if r != nil && helperBeatOf(r.LastHeartbeat).DiscoveryActive {
		return PreflightCheck{Key: CheckDiscovery, Status: CheckError, Action: ActionFinishDiscovery, Message: LocalText{
			TR: "Ekran tanıtma açık. Masaüstünde ekran tanıtmada “Bitir”e basın.",
			EN: "Screen discovery is on. Press “Finish” in screen discovery on the desktop.",
		}}
	}
	return PreflightCheck{Key: CheckDiscovery, Status: CheckOK, Message: LocalText{
		TR: "Ekran tanıtma kapalı.", EN: "Screen discovery is off.",
	}}
}

func firmCheck(row func(key, status, action string, m LocalText) PreflightCheck, title, label string, names []string, verified bool) PreflightCheck {
	if label != "" {
		if verified {
			return row(CheckFirm, CheckOK, "", LocalText{
				TR: "Luca firması: " + label + " (VKN daha önce doğrulandı).",
				EN: "Luca company: " + label + " (tax ID verified before).",
			})
		}
		return row(CheckFirm, CheckOK, "", LocalText{
			TR: "Luca firması: " + label + ". Yardımcı VKN'yi yazmadan önce doğrular.",
			EN: "Luca company: " + label + ". The helper checks the tax ID before writing.",
		})
	}
	if len(names) == 0 {
		return row(CheckFirm, CheckWarn, ActionChooseFirm, LocalText{
			TR: "Luca firma listesi henüz okunmadı. Yardımcı firmayı ünvanla arar ve VKN'yi yazmadan önce doğrular.",
			EN: "Luca's company list was not read yet. The helper looks the company up by title and checks the tax ID before writing.",
		})
	}
	sugg := SuggestLucaCompanies(title, names)
	strong := 0
	for _, x := range sugg {
		if x.Score >= strongFirmScore {
			strong++
		}
	}
	switch {
	case strong == 1:
		msgTR, msgEN := "ünvan tek bir firmaya uyuyor; VKN ilk aktarımda doğrulanır.", "the title matches one company; the tax ID is checked on the first transfer."
		status := CheckWarn
		if verified {
			status, msgTR, msgEN = CheckOK, "VKN daha önce doğrulandı.", "tax ID verified before."
		}
		return row(CheckFirm, status, ActionChooseFirm, LocalText{
			TR: "Luca firması: " + sugg[0].Label + " (" + msgTR + ")",
			EN: "Luca company: " + sugg[0].Label + " (" + msgEN + ")",
		})
	case len(sugg) == 0:
		return row(CheckFirm, CheckError, ActionChooseFirm, LocalText{
			TR: "Bu mükellef Luca kayıtlarında görünmüyor. Luca'daki firmayı seçin.",
			EN: "This taxpayer does not appear in Luca. Choose the company in Luca.",
		})
	}
	return row(CheckFirm, CheckError, ActionChooseFirm, LocalText{
		TR: "Luca'daki firmayı seçin: ünvan birden çok firmaya uyuyor.",
		EN: "Choose the company in Luca: the title matches more than one company.",
	})
}

func docTypesCheck(row func(key, status, action string, m LocalText) PreflightCheck, kinds []string, counts map[string]int64, codes map[string]string) PreflightCheck {
	var missing []string
	var n int64
	seen := map[string]bool{}
	for _, k := range kinds {
		t, ok := docTypeOf[k]
		if !ok || counts[k] == 0 || accountingexport.LucaDocType(t, codes) != "" {
			continue
		}
		n += counts[k]
		if label := docTypeLabel(t); !seen[label] {
			seen[label] = true
			missing = append(missing, label)
		}
	}
	if len(missing) == 0 {
		return row(CheckDocTypes, CheckOK, "", LocalText{TR: "Belge türü kodları tamam.", EN: "Document type codes are set."})
	}
	return row(CheckDocTypes, CheckError, ActionDocTypes, LocalText{
		TR: fmt.Sprintf("%d belgenin Luca belge türü kodu eksik (%s). Ofis ayarlarında tamamlayın.", n, strings.Join(missing, ", ")),
		EN: fmt.Sprintf("%d documents have no Luca document type code (%s). Complete them in the office settings.", n, strings.Join(missing, ", ")),
	})
}

// docTypeLabel is the settings screen's name of a document type.
func docTypeLabel(t string) string {
	switch t {
	case "bank_transaction":
		return accountingexport.KindBankSlip.Label
	case "z_report":
		return accountingexport.KindZReport.Label
	case "invoice":
		return accountingexport.KindInvoice.Label
	}
	return accountingexport.KindOKC.Label
}

// kindLabels names the file kinds in the doc_count row.
var kindLabels = map[string][2]string{
	FileBank: {"banka hareketi", "bank movements"}, FileZ: {"Z raporu", "Z reports"},
	FileIncoming: {"gelen fatura", "incoming invoices"}, FileOutgoing: {"giden fatura", "outgoing invoices"},
	FileExpenses: {"masraf", "expenses"}, FileJournals: {"onaylı fiş", "approved entries"},
}

func docCountCheck(row func(key, status, action string, m LocalText) PreflightCheck, kinds []string, counts map[string]int64) PreflightCheck {
	var tr, en []string
	var total int64
	for _, k := range kinds {
		if n := counts[k]; n > 0 {
			total += n
			tr = append(tr, fmt.Sprintf("%d %s", n, kindLabels[k][0]))
			en = append(en, fmt.Sprintf("%d %s", n, kindLabels[k][1]))
		}
	}
	if total == 0 {
		return row(CheckDocCount, CheckError, "", LocalText{
			TR: "Bu dönemde aktarılacak onaylı belge yok.",
			EN: "The period has no approved document to transfer.",
		})
	}
	return row(CheckDocCount, CheckOK, "", LocalText{
		TR: "Dönemdeki belgeler: " + strings.Join(tr, ", ") + ".",
		EN: "Documents of the period: " + strings.Join(en, ", ") + ".",
	})
}

// blocking: an error row other than an empty taxpayer (doc_count: that
// taxpayer is skipped, the others still go).
func blocking(cs []PreflightCheck) bool {
	for _, c := range cs {
		if c.Status == CheckError && c.Key != CheckDocCount {
			return true
		}
	}
	return false
}

// allEmpty: taxpayers were chosen and none has a document.
func allEmpty(cs []PreflightCheck, chosen bool) bool {
	if !chosen {
		return false
	}
	for _, c := range cs {
		if c.Key == CheckDocCount && c.Status != CheckError {
			return false
		}
	}
	return true
}

// PrecheckError: the pre-check has rows that stop the run (409
// PRECHECK_FAILED with one detail per row).
type PrecheckError struct{ Checks []PreflightCheck }

func (e *PrecheckError) Error() string {
	keys := make([]string, 0, len(e.Checks))
	for _, c := range e.Checks {
		keys = append(keys, c.Key)
	}
	return "agenttasks: pre-check failed: " + strings.Join(keys, ", ")
}

// StartCheckedExport is "Luca'ya aktar" behind the pre-check: an error row
// (helper, discovery, firm, document type codes) stops it with a
// *PrecheckError; an unreadable account plan (warning) starts it without
// the invoices; an empty taxpayer is skipped by startExport.
func (s *Service) StartCheckedExport(ctx context.Context, sc Scope, in ExportInput) (Run, error) {
	in.auto = false
	return s.checkedExport(ctx, sc, in)
}

// checkedExport is the only caller of startExport: the panel's "Luca'ya
// aktar" and the background auto export (auto.go) both pass the pre-check.
func (s *Service) checkedExport(ctx context.Context, sc Scope, in ExportInput) (Run, error) {
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Run{}, err
	}
	if len(in.EngagementUUIDs) > 0 && len(in.EngagementUUIDs) <= maxRunEngagements {
		pf, err := s.Preflight(ctx, sc, PreflightInput{Period: in.Period, EngagementUUIDs: in.EngagementUUIDs, Kinds: in.Kinds})
		if err != nil {
			return Run{}, err
		}
		if failed := failedChecks(pf.Checks); len(failed) > 0 {
			return Run{}, &PrecheckError{Checks: failed}
		}
		if pf.SkipInvoices {
			in.SkipInvoices = true
		}
	}
	return s.startExport(ctx, sc, in)
}

// failedChecks are the rows that stop a run (409 PRECHECK_FAILED).
func failedChecks(cs []PreflightCheck) []PreflightCheck {
	var out []PreflightCheck
	for _, c := range cs {
		if c.Status == CheckError && c.Key != CheckDocCount {
			out = append(out, c)
		}
	}
	return out
}

func hasKind(kinds []string, k string) bool {
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}

// withoutInvoices drops the invoice kinds (skip_invoices).
func withoutInvoices(kinds []string) []string {
	out := make([]string, 0, len(kinds))
	for _, k := range kinds {
		if k != FileIncoming && k != FileOutgoing {
			out = append(out, k)
		}
	}
	return out
}

// agoEN writes a duration as "N min" or "N h".
func agoEN(d time.Duration) string {
	if d < time.Hour {
		m := int(d / time.Minute)
		if m < 1 {
			m = 1
		}
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h", int(d/time.Hour))
}
