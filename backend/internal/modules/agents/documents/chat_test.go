package documents

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/upload"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// HAKAN Asistan (#1167): files dropped into the chat are recognised by
// content and routed to the existing intakes. Synthetic fixtures only.

const chatMT940 = ":20:ASISTAN1\n:25:TR760001000519786457841326\n:60F:C250301TRY1000,00\n" +
	":61:2503050305C250,00NTRFNONREF//AS1\n:86:EFT GELEN TEST\n" +
	":61:2503060306D10,00NCOMNONREF//AS2\n:86:EFT UCRETI\n:62F:C250306TRY1240,00\n"

func demoUBL(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "demo", "ubl", "atlas-01-temel-satis.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestClassifyChat(t *testing.T) {
	ubl := demoUBL(t)
	for _, tc := range []struct {
		name        string
		data        []byte
		kind        string
		receiptKind string
		period      string
	}{
		{"fatura.xml", ubl, KindEInvoice, "", "2026-10"},
		{"ekstre.sta", []byte(chatMT940), KindBankStatement, "", "2025-03"},
		{"z_raporu_0412.jpg", jpeg, KindReceipt, "z_report", ""},
		{"akaryakit-fisi.jpg", jpeg, KindReceipt, "fuel_receipt", ""},
		{"masraf.jpg", jpeg, KindReceipt, "expense_receipt", ""},
		{"IMG_0001.HEIC", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00"), KindReceipt, "", ""},
		{"bordro_dokumu.csv", []byte(lucaPayrollCSV), KindPayroll, "", "2026-10"},
		{"mizan.csv", []byte(lucaMizanCSV), KindTrialBalance, "", "2026-10"},
		{"not.txt", []byte("merhaba\n"), KindUnknown, "", ""},
	} {
		c := ClassifyChat(tc.name, tc.data)
		if c.Kind != tc.kind || c.ReceiptKind != tc.receiptKind || (tc.period != "" && c.Period != tc.period) {
			t.Errorf("%s: got kind %q receipt %q period %q", tc.name, c.Kind, c.ReceiptKind, c.Period)
		}
	}
	if c := ClassifyChat("fatura.xml", ubl); len(c.TaxIDs) == 0 || c.TaxIDs[0] != "9000000017" {
		t.Errorf("UBL tax ids %v", c.TaxIDs)
	}
	if c := ClassifyChat("ekstre.sta", []byte(chatMT940)); c.Lines != 2 {
		t.Errorf("MT940 lines %d, want 2", c.Lines)
	}
}

func TestUnzipSkipsJunk(t *testing.T) {
	z := zipOf(t, map[string][]byte{
		"fis.jpg": jpeg, "__MACOSX/._fis.jpg": []byte("x"), ".DS_Store": []byte("x"), "alt/ekstre.sta": []byte(chatMT940),
	})
	if !IsArchive(z) {
		t.Fatal("a zip is an archive")
	}
	entries, err := Unzip(z)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	// An XLSX is a zip too, but not an archive to unpack.
	if IsArchive(zipOf(t, map[string][]byte{"[Content_Types].xml": []byte("<Types/>")})) {
		t.Fatal("an office file must not be unpacked")
	}
}

type fakeBank struct {
	reqs []statement.IntakeRequest
}

func (b *fakeBank) Intake(_ context.Context, req statement.IntakeRequest) (statement.IntakeResult, error) {
	b.reqs = append(b.reqs, req)
	return statement.IntakeResult{Status: statement.IntakeImported, Report: &statement.Report{
		ImportID: uuid.New(), Accounts: []statement.AccountResult{{Lines: 2, Inserted: 2, To: "2025-03-06"}},
	}}, nil
}

type fakeFollow struct{ n int }

func (f *fakeFollow) AfterImport(context.Context, engagementctx.Scope, []string) { f.n++ }

type fakeInvoices struct{ n int }

func (f *fakeInvoices) Upload(_ context.Context, _ engagementctx.Scope, _ int64, _ string, _ []byte) (upload.Job, error) {
	f.n++
	return upload.Job{UUID: uuid.New(), Status: "queued"}, nil
}

func chatFixture(t *testing.T) (fixture, *fakeBank, *fakeFollow, *fakeInvoices) {
	f := newFixture(t)
	// Atlas (VKN 9000000017) is engagement 3.
	atlas := uuid.New()
	f.q.cands = append(f.q.cands, db.ListAgentDocumentCandidatesRow{EngagementID: 3, EngagementUuid: atlas, TaxID: "9000000017", Title: "Atlas Gıda Ticaret A.Ş."})
	f.q.byEng[3] = atlas
	res := fakeResolver{ids: map[uuid.UUID]int64{f.ornek: 1, f.deniz: 2, atlas: 3}}
	bank, follow, inv := &fakeBank{}, &fakeFollow{}, &fakeInvoices{}
	f.svc = New(nil, f.q, &memStore{}, res, nil, nil, nil, nil).WithReceipts(f.capture).WithBank(bank, follow).WithInvoices(inv)
	f.deniz = atlas // the tests below use deniz as "the Atlas engagement"
	return f, bank, follow, inv
}

func allActor() Actor {
	return Actor{OrganizationID: orgID, UserID: 3, Has: func(string) bool { return true }}
}

func TestChatRoutesEachKind(t *testing.T) {
	f, bank, follow, inv := chatFixture(t)
	atlas := f.deniz
	ctx := context.Background()

	// UBL: the taxpayer comes from the VKN in the file.
	docs, err := f.svc.ChatUpload(ctx, allActor(), ChatInput{FileName: "fatura.xml", Data: demoUBL(t)})
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].Kind != KindEInvoice || docs[0].Status != StatusImported || inv.n != 1 ||
		docs[0].EngagementUUID == nil || *docs[0].EngagementUUID != atlas || docs[0].Folder != ChatFolder {
		t.Fatalf("UBL = %+v (uploads %d)", docs, inv.n)
	}

	// MT940: no VKN, the chat's taxpayer; the period is the last booking month.
	docs, err = f.svc.ChatUpload(ctx, allActor(), ChatInput{FileName: "ekstre.sta", Data: []byte(chatMT940), EngagementUUID: &atlas})
	if err != nil {
		t.Fatal(err)
	}
	d := docs[0]
	if d.Kind != KindBankStatement || d.Status != StatusImported || len(bank.reqs) != 1 || follow.n != 1 ||
		d.Detail == nil || d.Detail.BankInserted != 2 || bank.reqs[0].Source != statement.SourceAsistan {
		t.Fatalf("bank = %+v detail %+v", d, d.Detail)
	}

	// A ZIP of a Z report photo and an expense photo: two receipt captures with the hints.
	z := zipOf(t, map[string][]byte{"z_raporu.jpg": append([]byte{}, append(jpeg, 'z')...), "masraf.jpg": append([]byte{}, append(jpeg, 'm')...)})
	docs, err = f.svc.ChatUpload(ctx, allActor(), ChatInput{FileName: "fisler.zip", Data: z, EngagementUUID: &atlas})
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 || len(f.capture.calls) != 2 {
		t.Fatalf("zip = %+v calls %+v", docs, f.capture.calls)
	}
	hints := map[string]string{}
	for _, c := range f.capture.calls {
		hints[c.name] = c.kindHint
	}
	if hints["z_raporu.jpg"] != "z_report" || hints["masraf.jpg"] != "expense_receipt" {
		t.Fatalf("hints = %v", hints)
	}

	// The same statement again: a duplicate, not imported twice.
	docs, err = f.svc.ChatUpload(ctx, allActor(), ChatInput{FileName: "ekstre-kopya.sta", Data: []byte(chatMT940), EngagementUUID: &atlas})
	if err != nil {
		t.Fatal(err)
	}
	if !docs[0].Replayed || len(bank.reqs) != 1 {
		t.Fatalf("duplicate = %+v, intakes %d", docs[0], len(bank.reqs))
	}

	// Unknown and no taxpayer: waits.
	docs, err = f.svc.ChatUpload(ctx, allActor(), ChatInput{FileName: "not.txt", Data: []byte("merhaba\n")})
	if err != nil {
		t.Fatal(err)
	}
	if docs[0].Status != StatusNeedsMatch || docs[0].Kind != KindUnknown {
		t.Fatalf("unknown = %+v", docs[0])
	}
}

func TestChatRoutingKeepsPermissions(t *testing.T) {
	f, bank, _, _ := chatFixture(t)
	atlas := f.deniz
	ctx := context.Background()
	onlyReceipts := Actor{OrganizationID: orgID, UserID: 3, Has: func(p string) bool { return p == rbac.PermTenantReceiptsWrite }}
	noReceipts := Actor{OrganizationID: orgID, UserID: 4, Has: func(p string) bool { return p == rbac.PermTenantBankWrite }}

	// Without receipt write a receipt photo waits; nothing is captured.
	docs, err := f.svc.ChatUpload(ctx, noReceipts, ChatInput{FileName: "masraf.jpg", Data: jpeg, EngagementUUID: &atlas})
	if err != nil {
		t.Fatal(err)
	}
	if docs[0].Status != StatusNeedsMatch || docs[0].Reason != reasonNoPerm || len(f.capture.calls) != 0 {
		t.Fatalf("receipt without permission = %+v calls %d", docs[0], len(f.capture.calls))
	}
	// Without bank write a statement waits too.
	docs, err = f.svc.ChatUpload(ctx, onlyReceipts, ChatInput{FileName: "ekstre.sta", Data: []byte(chatMT940), EngagementUUID: &atlas})
	if err != nil {
		t.Fatal(err)
	}
	if docs[0].Status != StatusNeedsMatch || docs[0].Reason != reasonNoPerm || len(bank.reqs) != 0 {
		t.Fatalf("bank without permission = %+v", docs[0])
	}
}
