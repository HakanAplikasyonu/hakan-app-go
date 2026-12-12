package statement

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// Uydurma ekstre sayfaları (#1167): gerçek kişi, banka müşterisi ya da
// tutar değildir. Hesap satırı da uydurmadır.
var (
	revHdr   = []string{"Tarih", "Açıklama", "Borç", "Alacak", "Bakiye"}
	revPage1 = [][]string{
		{"Hesap", "örnek hesap"},
		revHdr,
		{"", "DEVREDEN BAKIYE", "", "", "1.000,00"},
		{"01.10.2026", "EFT GELEN ORNEK TIC", "", "500,00", "1.500,00"},
		{"02.10.2026", "KIRA ODEMESI", "200,00", "", "1.300,00"},
		{"", "SAYFA TOPLAMI", "200,00", "500,00", ""},
	}
	revPage2 = [][]string{
		revHdr,
		{"", "ONCEKI SAYFADAN DEVREDEN", "", "", "1.300,00"},
		{"03.10.2026", "POS ORNEK MARKET", "50,00", "", "1.250,00"},
		{"", "KAPANIS BAKIYESI", "", "", "1.250,00"},
	}
)

func clonePages(pp ...[][]string) [][][]string {
	out := make([][][]string, len(pp))
	for i, p := range pp {
		out[i] = make([][]string, len(p))
		for j, r := range p {
			out[i][j] = append([]string(nil), r...)
		}
	}
	return out
}

// Pages join in order; opening and closing rows become balances, page
// totals and carry-over rows are dropped; everything adds up.
func TestReviewPhotoPagesBalanced(t *testing.T) {
	rev, err := ReviewPhotoPages(clonePages(revPage1, revPage2), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rev.Balanced || rev.Issue != nil || rev.Lines != 3 || !rev.HasBalance {
		t.Fatalf("review %+v issue %+v", rev, rev.Issue)
	}
	if rev.Opening == nil || *rev.Opening != "1000.00" || rev.Closing == nil || *rev.Closing != "1250.00" {
		t.Fatalf("balances %v %v", rev.Opening, rev.Closing)
	}
	if rev.TotalIn != "500.00" || rev.TotalOut != "250.00" || rev.From != "2026-10-01" || rev.To != "2026-10-03" {
		t.Fatalf("summary %+v", rev)
	}
	if len(rev.RowErrors) != 0 {
		t.Fatalf("row errors %+v", rev.RowErrors)
	}
}

// A misread amount on page 2 is reported with its page and row; the import
// of the same table is refused with the same row.
func TestReviewPhotoPagesBreak(t *testing.T) {
	pages := clonePages(revPage1, revPage2)
	pages[1][2][2] = "80,00" // okunan 80, bakiye 50 düşmüş
	rev, err := ReviewPhotoPages(pages, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Balanced || rev.Issue == nil {
		t.Fatalf("no issue: %+v", rev)
	}
	is := rev.Issue
	if is.Code != GapRunning || is.Page != 2 || is.Row != 3 || is.Expected != "1220.00" || is.Actual != "1250.00" || is.Amount != "80" || is.Direction != string(banking.DirOut) {
		t.Fatalf("issue %+v", is)
	}

	raw, _ := json.Marshal(PhotoTableDoc{Kind: PhotoTableKind, Pages: pages})
	doc, ok := photoTableOf(raw)
	if !ok {
		t.Fatal("table doc not recognised")
	}
	_, err = photoTableStatement(doc, nil)
	var be *BalanceBreakError
	if !errors.As(err, &be) || !errors.Is(err, ErrPDFBalance) || be.Origin == nil || be.Origin.Page != 2 || be.Origin.Row != 3 {
		t.Fatalf("import error %v %+v", err, be)
	}
	d := balanceDetails(err)
	got := map[string]string{}
	for _, x := range d {
		got[x.Field] = x.Message
	}
	if got["page"] != "2" || got["row"] != "3" || got["expected"] != "1220.00" || got["date"] != "2026-10-03" {
		t.Fatalf("details %v", got)
	}
}

// The opening balance must lead to the first line's balance; the last
// balance must equal the closing row.
func TestReviewPhotoPagesOpeningAndClosing(t *testing.T) {
	pages := clonePages(revPage1, revPage2)
	pages[0][2][4] = "900,00"
	rev, err := ReviewPhotoPages(pages, nil)
	if err != nil || rev.Issue == nil || rev.Issue.Page != 1 || rev.Issue.Row != 4 || rev.Issue.Expected != "1400.00" {
		t.Fatalf("opening: %v %+v", err, rev.Issue)
	}
	pages = clonePages(revPage1, revPage2)
	pages[1][3][4] = "1.200,00"
	rev, err = ReviewPhotoPages(pages, nil)
	if err != nil || rev.Issue == nil || rev.Issue.Code != GapClosing || rev.Issue.Page != 2 || rev.Issue.Row != 3 {
		t.Fatalf("closing: %v %+v", err, rev.Issue)
	}
}

// Without a balance column the opening and closing rows are the check; with
// neither the table cannot be verified and is never imported.
func TestReviewPhotoPagesWithoutBalanceColumn(t *testing.T) {
	hdr := []string{"Tarih", "Açıklama", "Tutar"}
	ok := [][][]string{{hdr,
		{"", "DEVREDEN BAKIYE", "1.000,00"},
		{"01.10.2026", "EFT GELEN", "500,00"},
		{"02.10.2026", "KIRA", "-200,00"},
		{"", "KAPANIS BAKIYESI", "1.300,00"},
	}}
	rev, err := ReviewPhotoPages(ok, nil)
	if err != nil || !rev.Balanced || rev.Lines != 2 {
		t.Fatalf("block check: %v %+v %+v", err, rev, rev.Issue)
	}
	ok[0][4][2] = "1.350,00"
	rev, err = ReviewPhotoPages(ok, nil)
	if err != nil || rev.Balanced || rev.Issue == nil || rev.Issue.Code != GapClosing {
		t.Fatalf("block mismatch: %v %+v", err, rev.Issue)
	}
	none := [][][]string{{hdr, {"01.10.2026", "EFT GELEN", "500,00"}}}
	rev, err = ReviewPhotoPages(none, nil)
	if err != nil || rev.Balanced || rev.Issue == nil || rev.Issue.Code != "NO_BALANCE" || rev.HasBalance {
		t.Fatalf("no balance: %v %+v", err, rev)
	}
	doc := PhotoTableDoc{Kind: PhotoTableKind, Pages: none}
	if _, err := photoTableStatement(doc, nil); !errors.Is(err, ErrPDFBalance) {
		t.Fatalf("unverifiable table imported: %v", err)
	}
	if _, err := ReviewPhotoPages([][][]string{{{"x"}, {"y"}}}, nil); err == nil {
		t.Fatal("table without header accepted")
	}
}

func TestPhotoTableDocLimits(t *testing.T) {
	if _, ok := photoTableOf([]byte(`{"kind":"other","pages":[]}`)); ok {
		t.Fatal("other JSON accepted")
	}
	if _, ok := photoTableOf([]byte("Tarih;Tutar\n")); ok {
		t.Fatal("CSV accepted")
	}
	many := make([][][]string, MaxPhotoPages+1)
	for i := range many {
		many[i] = revPage2
	}
	if err := ValidatePhotoPages(many); !errors.Is(err, ErrInvalidOverrides) {
		t.Fatalf("too many pages: %v", err)
	}
	if err := ValidatePhotoPages(nil); !errors.Is(err, ErrInvalidOverrides) {
		t.Fatalf("no pages: %v", err)
	}
}

// Photos are read one by one in the order sent; the account the model
// wrote goes above the header (IBAN redaction tokens are restored by the
// AI module before the answer is parsed).
func TestReadPhotoPagesOrderAndAccount(t *testing.T) {
	pr := &pageReader{pages: [][][]string{revPage1, revPage2}}
	im := (&Importer{}).WithPhotoReader(pr)
	pages, err := im.ReadPhotoPages(context.Background(), PhotoReadRequest{TaxpayerID: 3, Files: [][]byte{jpegPhoto, jpegPhoto}})
	if err != nil || len(pages) != 2 || pages[1][2][1] != "POS ORNEK MARKET" || pr.media[0] != "image/jpeg" {
		t.Fatalf("pages %v err %v", pages, err)
	}
	if _, err := im.ReadPhotoPages(context.Background(), PhotoReadRequest{Files: [][]byte{[]byte("x")}}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("not a photo: %v", err)
	}
	if _, err := (&Importer{}).ReadPhotoPages(context.Background(), PhotoReadRequest{Files: [][]byte{jpegPhoto}}); !errors.Is(err, ErrPhotoUnreadable) {
		t.Fatalf("no reader: %v", err)
	}

	rows, err := parsePhotoAnswer(`{"account":"ORNEK-HESAP","rows":[["Tarih","Açıklama","Tutar","Bakiye"],["01.10.2026","EFT",1000,1000]]}`)
	if err != nil || len(rows) != 3 || rows[0][0] != "Hesap" || rows[0][1] == "" {
		t.Fatalf("account row %q %v", rows, err)
	}
	if rows, _ := parsePhotoAnswer(`{"account":"","rows":[["Tarih"],["x"]]}`); len(rows) != 2 {
		t.Fatalf("empty account added a row: %q", rows)
	}
}

// The reviewed table goes through the same import as any statement: the
// account row finds the cash box, a second upload adds nothing and a table
// whose balance breaks writes nothing.
func TestImportPhotoTableDoc(t *testing.T) {
	f := setupImport(t)
	ctx := context.Background()
	pages := clonePages(revPage1, revPage2)
	pages[0][0][1] = ibanZiraat
	raw, _ := json.Marshal(PhotoTableDoc{Kind: PhotoTableKind, Pages: pages})
	req := Request{TaxpayerID: f.tp, OrganizationID: f.org, EngagementID: f.eng, FileName: "ekstre-foto.json", Data: raw}
	rep, err := f.im.Import(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format != FormatPhoto || len(rep.Accounts) != 1 || rep.Accounts[0].Inserted != 3 || f.count(t, f.box) != 3 {
		t.Fatalf("import %+v rows=%d", rep.Accounts, f.count(t, f.box))
	}
	a := rep.Accounts[0]
	if a.Opening == nil || *a.Opening != "1000.00" || a.Closing == nil || *a.Closing != "1250.00" || len(a.Gaps) != 0 {
		t.Fatalf("balances %+v", a)
	}
	if rep, err = f.im.Import(ctx, req); err != nil || rep.Accounts[0].Inserted != 0 {
		t.Fatalf("second upload %v %+v", err, rep.Accounts)
	}

	pages[1][2][2] = "80,00"
	raw, _ = json.Marshal(PhotoTableDoc{Kind: PhotoTableKind, Pages: pages})
	req.Data = raw
	var be *BalanceBreakError
	if _, err := f.im.Import(ctx, req); !errors.As(err, &be) || f.count(t, f.box) != 3 {
		t.Fatalf("broken table: %v rows=%d", err, f.count(t, f.box))
	}
}
