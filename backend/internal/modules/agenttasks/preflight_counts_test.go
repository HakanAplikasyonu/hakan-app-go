package agenttasks

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
)

func plainRow(key, status, action string, m LocalText) PreflightCheck {
	return PreflightCheck{Key: key, Status: status, Action: action, Message: m}
}

// Belge sayısı satırı dosyanın sayısını söyler: tür başına kaç belge var,
// kaçı aktarılacak, kalanı neden girmeyecek (uydurma veriler).
func TestDocCountCheck(t *testing.T) {
	kinds := []string{FileBank, FileZ, FileIncoming, FileExpenses}
	rep := ServerReport{
		Counts: []KindCount{{Kind: FileBank, Total: 27, Going: 26}, {Kind: FileZ, Total: 1, Going: 1}, {Kind: FileExpenses, Total: 5, Going: 0}},
		Skipped: []ReportRow{
			{Kind: FileBank, DocumentNo: "BNK-1", Reason: lucalists.SkipGroupAccount, Account: "780"},
			{Kind: FileExpenses, DocumentNo: "ORN-1", Reason: receiptsusecase.LucaSkipNoAccount},
			{Kind: FileExpenses, DocumentNo: "ORN-2", Reason: receiptsusecase.LucaSkipNoAccount},
		},
		AlreadyExported: []ReportRow{
			{Kind: FileExpenses, DocumentNo: "ORN-3", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T08:00:00Z"},
			{Kind: FileExpenses, DocumentNo: "ORN-4", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T08:00:00Z"},
			{Kind: FileExpenses, DocumentNo: "ORN-5", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T08:00:00Z"},
		},
	}
	c := docCountCheck(plainRow, kinds, rep)
	want := "Dönemdeki belgeler: 27 banka hareketi (26 aktarılacak, 1 girmeyecek: alt hesap değil: 780 (1)), 1 Z raporu, " +
		"5 masraf (0 aktarılacak, 5 girmeyecek: hesap kodu yok (2), daha önce aktarıldı (3, son 07.12.2026))."
	if c.Status != CheckWarn || c.Message.TR != want {
		t.Fatalf("doc_count = %s\n got %q\nwant %q", c.Status, c.Message.TR, want)
	}
	if !strings.Contains(c.Message.EN, "5 expenses (0 will go, 5 will not: no account code (2), already exported (3, latest 07.12.2026))") {
		t.Fatalf("doc_count EN = %q", c.Message.EN)
	}

	// Yalnız daha önce aktarılanlar dışarıda: uyarı değil.
	ok := docCountCheck(plainRow, kinds, ServerReport{
		Counts:          []KindCount{{Kind: FileZ, Total: 2, Going: 1}},
		AlreadyExported: []ReportRow{{Kind: FileZ, DocumentNo: "Z-1", Reason: "DOCUMENT_ALREADY_EXPORTED"}},
	})
	if ok.Status != CheckOK || !strings.Contains(ok.Message.TR, "2 Z raporu (1 aktarılacak, 1 girmeyecek: daha önce aktarıldı (1))") {
		t.Fatalf("already exported only = %+v", ok)
	}

	// Belge var ama hiçbiri dosyaya girmiyor: kırmızı, nedeniyle.
	none := docCountCheck(plainRow, kinds, ServerReport{
		Counts:          []KindCount{{Kind: FileZ, Total: 1, Going: 0}},
		AlreadyExported: []ReportRow{{Kind: FileZ, DocumentNo: "Z-1", Reason: "DOCUMENT_ALREADY_EXPORTED"}},
	})
	if none.Status != CheckError || !strings.HasPrefix(none.Message.TR, "Bu dönemde dosyaya girecek belge yok. Dönemdeki belgeler: 1 Z raporu (0 aktarılacak") {
		t.Fatalf("nothing would go = %+v", none)
	}
	if empty := docCountCheck(plainRow, kinds, ServerReport{}); empty.Status != CheckError || empty.Message.TR != "Bu dönemde aktarılacak onaylı belge yok." {
		t.Fatalf("empty period = %+v", empty)
	}
	// Hesap kodu olmayan defter türü: tür sayısız, nedeniyle görünür.
	single := docCountCheck(plainRow, []string{FileExpenses}, ServerReport{Skipped: []ReportRow{{Kind: FileExpenses, Reason: ReasonNotExportable}}})
	if single.Status != CheckError || !strings.Contains(single.Message.TR, "masraf: bu defter türünde hesap kodu yok") {
		t.Fatalf("single-entry ledger = %+v", single)
	}
}

// Faturalar atlanıyorsa (hesap planı tanıtılmadı) sayıda kalır, "gitmez"
// diye görünür: ön kontrol faturayı hiç saymıyor sanılmaz.
func TestHoldInvoicesKeepsThemInTheCount(t *testing.T) {
	rep := holdInvoices(ServerReport{Counts: []KindCount{{Kind: FileIncoming, Total: 21, Going: 21}, {Kind: FileZ, Total: 1, Going: 1}}})
	c := docCountCheck(plainRow, []string{FileZ, FileIncoming}, rep)
	if c.Status != CheckWarn || !strings.Contains(c.Message.TR, "21 gelen fatura (0 aktarılacak, 21 girmeyecek: hesap planı tanıtılmadığı için bu aktarımda gitmez)") {
		t.Fatalf("held invoices = %+v", c)
	}
	n := newCariCheck(plainRow, 21, true)
	if n.Key != CheckNewCari || n.Status != CheckWarn || !strings.HasPrefix(n.Message.TR, "21 faturanın") || !strings.Contains(n.Message.TR, "gitmez") {
		t.Fatalf("new cari row = %+v", n)
	}
	if n = newCariCheck(plainRow, maxNewCariCount+1, false); !strings.HasPrefix(n.Message.TR, "500+ faturanın") || !strings.Contains(n.Message.TR, "ilk adımı") {
		t.Fatalf("new cari row (capped) = %+v", n)
	}
}

// Açık aktarımı olan mükellef kırmızı satırdır ama tek başına koşuyu
// durdurmaz (o mükellef atlanır); seçilenlerin hepsi atlanıyorsa başlamaz.
func TestOpenTaskRowSkipsItsTaxpayerOnly(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	open := PreflightCheck{Key: CheckOpenTask, Status: CheckError, EngagementUUID: &a}
	rows := []PreflightCheck{
		{Key: CheckHelper, Status: CheckOK},
		open,
		{Key: CheckDocCount, Status: CheckOK, EngagementUUID: &a},
		{Key: CheckDocCount, Status: CheckOK, EngagementUUID: &b},
	}
	if blocking(rows) || allEmpty(rows, true) || len(failedChecks(rows)) != 0 {
		t.Fatalf("one open taxpayer stopped the run: blocking=%v allEmpty=%v", blocking(rows), allEmpty(rows, true))
	}
	rows[3] = PreflightCheck{Key: CheckDocCount, Status: CheckError, EngagementUUID: &b}
	if !allEmpty(rows, true) {
		t.Fatal("every taxpayer is skipped: the run must not start")
	}
	rows = append(rows, PreflightCheck{Key: CheckFirm, Status: CheckError, EngagementUUID: &b})
	if !blocking(rows) || len(failedChecks(rows)) != 1 {
		t.Fatal("a firm error still blocks")
	}
}

// Yeni cari gerektiren fatura kuru çalıştırmada 120 / 320 ana hesabına
// düşüp elenir; aktarımın cari adımı cariyi açacağı için gidecek sayılır ve
// "Başlat" kapanmaz. Başka nedeni de olan ya da carisi belli fatura sayılmaz.
func TestCountCariWaiting(t *testing.T) {
	rep := ServerReport{
		Counts: []KindCount{{Kind: FileIncoming, Total: 3, Going: 0}, {Kind: FileOutgoing, Total: 2, Going: 0}, {Kind: FileBank, Total: 1, Going: 0}},
		Skipped: []ReportRow{
			{Kind: FileIncoming, DocumentNo: "ORN-1", Reason: lucalists.SkipGroupAccount, Account: "320"},
			// Gider hesabı da ana hesap: cari açılsa da gitmez.
			{Kind: FileIncoming, DocumentNo: "ORN-2", Reason: lucalists.SkipGroupAccount, Account: "320, 770"},
			// İki nedenli: plan dışı hesap da var.
			{Kind: FileIncoming, DocumentNo: "ORN-3", Reason: lucalists.SkipGroupAccount, Account: "320"},
			{Kind: FileIncoming, DocumentNo: "ORN-3", Reason: lucalists.SkipNotInPlan, Account: "153"},
			{Kind: FileOutgoing, DocumentNo: "ORN-4", Reason: lucalists.SkipGroupAccount, Account: "120"},
			// Yeni cari listesinde değil: 120 kendisi sorun.
			{Kind: FileOutgoing, DocumentNo: "ORN-5", Reason: lucalists.SkipGroupAccount, Account: "120"},
			// Fatura değil.
			{Kind: FileBank, DocumentNo: "ORN-1", Reason: lucalists.SkipGroupAccount, Account: "320"},
		},
	}
	need := map[string]bool{"ORN-1": true, "ORN-2": true, "ORN-3": true, "ORN-4": true}
	got := countCariWaiting(rep, need)
	want := []KindCount{{Kind: FileIncoming, Total: 3, Going: 1}, {Kind: FileOutgoing, Total: 2, Going: 1}, {Kind: FileBank, Total: 1, Going: 0}}
	for i, c := range got.Counts {
		if c != want[i] {
			t.Fatalf("counts[%d] = %+v, want %+v", i, c, want[i])
		}
	}
	if len(got.Skipped) != 5 {
		t.Fatalf("skipped = %+v", got.Skipped)
	}
	if rep.Counts[0].Going != 0 || len(rep.Skipped) != 7 {
		t.Fatal("the input report was changed")
	}
	row := func(key, status, action string, m LocalText) PreflightCheck {
		return PreflightCheck{Key: key, Status: status, Message: m}
	}
	kinds := []string{FileIncoming, FileOutgoing}
	if ck := docCountCheck(row, kinds, rep); ck.Status != CheckError {
		t.Fatalf("before: doc_count = %+v", ck)
	}
	ck := docCountCheck(row, kinds, got)
	if ck.Status != CheckWarn || !strings.Contains(ck.Message.TR, "3 gelen fatura (1 aktarılacak, 2 girmeyecek") {
		t.Fatalf("after: doc_count = %+v", ck)
	}
	// Yeni cari yoksa rapor aynen kalır.
	if same := countCariWaiting(rep, nil); len(same.Skipped) != 7 || same.Counts[0].Going != 0 {
		t.Fatalf("no new cari: %+v", same)
	}
}
