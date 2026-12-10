package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/demo/deneme"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
)

// Invented test taxpayer: a 93… prefix with the check digit, a made-up unvan.
var (
	testVKN   = deneme.FakeVKN("930000001")
	testUnvan = "Deneme Test Firması A.Ş."
)

func generate(t *testing.T, seed string) (string, *deneme.Package) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "paket")
	if err := run([]string{"-out", dir, "-vkn", testVKN, "-unvan", testUnvan, "-ay", "2026-11", "-seed", seed}); err != nil {
		t.Fatal(err)
	}
	p, err := deneme.Generate(deneme.Options{VKN: testVKN, Unvan: testUnvan, Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Seed: mustInt(seed)})
	if err != nil {
		t.Fatal(err)
	}
	return dir, p
}

func mustInt(s string) int64 {
	var n int64
	for _, r := range s {
		n = n*10 + int64(r-'0')
	}
	return n
}

func read(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRunNeedsFlagsAndAValidVKN(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"-vkn", testVKN, "-unvan", testUnvan},
		{"-out", dir, "-unvan", testUnvan},
		{"-out", dir, "-vkn", testVKN},
		{"-out", dir, "-vkn", "1234567891", "-unvan", testUnvan},
		{"-out", dir, "-vkn", testVKN, "-unvan", testUnvan, "-ay", "2026/11"},
	} {
		if err := run(args); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
	// A second run never overwrites.
	out := filepath.Join(dir, "p")
	args := []string{"-out", out, "-vkn", testVKN, "-unvan", testUnvan}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	if err := run(args); err == nil {
		t.Error("second run into the same folder must refuse")
	}
}

func TestSameSeedSameFiles(t *testing.T) {
	a, pa := generate(t, "42")
	b, _ := generate(t, "42")
	c, _ := generate(t, "43")
	for _, f := range pa.Files {
		if !bytes.Equal(read(t, a, f.Name), read(t, b, f.Name)) {
			t.Errorf("%s: same seed, different bytes", f.Name)
		}
	}
	for _, name := range []string{deneme.FileInvoicesZip, deneme.FileExpenses, deneme.FileZReports, deneme.FileBank} {
		if bytes.Equal(read(t, a, name), read(t, c, name)) {
			t.Errorf("%s: another seed gave the same file", name)
		}
	}
}

func TestFakeIdentifiersPassChecks(t *testing.T) {
	_, p := generate(t, "1")
	if banking.NormalizeIBAN(p.IBAN) != p.IBAN || statement.BankFromIBAN(p.IBAN) == "" {
		t.Errorf("IBAN %s: invalid check digits or unknown bank code", p.IBAN)
	}
	for _, c := range append(append([]deneme.Party{}, p.Customers...), p.Suppliers...) {
		if _, _, ok := model.ClassifyTaxID(c.VKN); !ok {
			t.Errorf("%s: VKN %s fails the checksum", c.Name, c.VKN)
		}
	}
}

// TestInvoicesImport runs the e-Fatura upload's own steps over the ZIP:
// ublmap.Extract, XSD, ublmap.MapXML with the taxpayer's VKN, GİB Schematron.
func TestInvoicesImport(t *testing.T) {
	dir, p := generate(t, "1")
	items, err := ublmap.Extract(deneme.FileInvoicesZip, read(t, dir, deneme.FileInvoicesZip), ublmap.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 16 {
		t.Fatalf("zip items = %d, want 16", len(items))
	}
	want := map[string]deneme.Invoice{}
	for _, inv := range p.Invoices {
		want[inv.Number] = inv
		// The loose copies are the same documents.
		if !bytes.Equal(read(t, dir, deneme.InvoiceDir+"/"+inv.FileName), deneme.UBL(inv, p.Own)) {
			t.Errorf("%s: loose XML differs from the zip entry", inv.FileName)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	type sum struct {
		n, items         int
		base, vat, total decimal.Decimal
	}
	got := map[model.Direction]*sum{model.DirectionOutgoing: {}, model.DirectionIncoming: {}}
	rates := map[int]bool{}
	ettn := map[string]bool{}
	for _, it := range items {
		if it.Err != nil || it.Kind != ubltr.KindInvoice {
			t.Fatalf("%s: err %v kind %s", it.Name, it.Err, it.Kind)
		}
		res, err := ublmap.MapXML(it.XML, ublmap.Options{OwnTaxID: testVKN})
		if err != nil {
			t.Fatalf("%s: map: %v", it.Name, err)
		}
		for _, w := range res.Warnings {
			t.Errorf("%s: warning %s %v", it.Name, w.Code, w.Params)
		}
		inv := res.Invoice
		exp, ok := want[inv.InvoiceNumber]
		if !ok {
			t.Fatalf("%s: unexpected number %s", it.Name, inv.InvoiceNumber)
		}
		wantDir, wantType := model.DirectionIncoming, model.TypeAlis
		if exp.Sales {
			wantDir, wantType = model.DirectionOutgoing, model.TypeSatis
		}
		if inv.Direction != wantDir || inv.Type != wantType || inv.Currency != "TRY" || inv.Period != "2026-11" || inv.ExchangeRate != nil {
			t.Errorf("%s: %s/%s/%s/%s", it.Name, inv.Direction, inv.Type, inv.Currency, inv.Period)
		}
		wantProfile := model.ProfileTemel
		if exp.Profile == "EARSIVFATURA" {
			wantProfile = model.ProfileEArsiv
		}
		if inv.Profile == nil || *inv.Profile != wantProfile {
			t.Errorf("%s: profile %v", it.Name, inv.Profile)
		}
		if !inv.IssueDate.Equal(exp.Date) || inv.Counterparty.TaxNumber != exp.Counter.VKN || inv.Counterparty.Name != exp.Counter.Name {
			t.Errorf("%s: date %v cari %s %s", it.Name, inv.IssueDate, inv.Counterparty.TaxNumber, inv.Counterparty.Name)
		}
		if !inv.Amounts.PayableAmount.Equal(exp.Total) || !inv.Amounts.TaxAmount.Equal(exp.VAT) || !inv.Amounts.TaxExclusiveAmount.Equal(exp.Base) {
			t.Errorf("%s: amounts %v", it.Name, inv.Amounts)
		}
		if inv.Amounts.WithholdingAmount.IsPositive() || inv.GlobalTaxExemptionCode != "" || inv.Type == model.TypeIade {
			t.Errorf("%s: only plain invoices belong in the package", it.Name)
		}
		if len(inv.Items) != len(exp.Lines) {
			t.Fatalf("%s: items %d, want %d", it.Name, len(inv.Items), len(exp.Lines))
		}
		for i, l := range inv.Items {
			e := exp.Lines[i]
			if l.Name != e.Name || !l.Quantity.Equal(decimal.NewFromInt(int64(e.Qty))) || l.UnitCode != e.Unit ||
				!l.UnitPrice.Equal(e.Price) || !l.TaxRate.Equal(decimal.NewFromInt(int64(e.Rate))) || !l.TotalTaxAmount.Equal(e.VAT) {
				t.Errorf("%s line %d: %s %s %s x %s %%%s", it.Name, i+1, l.Name, l.Quantity, l.UnitCode, l.UnitPrice, l.TaxRate)
			}
			rates[e.Rate] = true
		}
		if ettn[inv.UUID] {
			t.Errorf("%s: ETTN %s twice", it.Name, inv.UUID)
		}
		ettn[inv.UUID] = true
		s := got[inv.Direction]
		s.n, s.items = s.n+1, s.items+len(inv.Items)
		s.base, s.vat, s.total = s.base.Add(inv.Amounts.TaxExclusiveAmount), s.vat.Add(inv.Amounts.TaxAmount), s.total.Add(inv.Amounts.PayableAmount)

		if testing.Short() {
			continue
		}
		if err := ubltr.ValidateXSD(ctx, it.XML); err != nil {
			t.Errorf("%s: xsd: %v", it.Name, err)
		}
		docType := ubltr.TypeEFatura
		if exp.Profile == "EARSIVFATURA" {
			docType = ubltr.TypeEArchive
		}
		if err := ubltr.ValidateSchematronType(ctx, it.XML, docType); err != nil {
			t.Errorf("%s: schematron: %v", it.Name, err)
		}
	}
	for _, sales := range []bool{true, false} {
		d := model.DirectionIncoming
		if sales {
			d = model.DirectionOutgoing
		}
		w, g := p.InvoiceSummary(sales), got[d]
		if g.n != 8 || w.Count != 8 || g.items != w.Items || !g.base.Equal(w.Base) || !g.vat.Equal(w.VAT) || !g.total.Equal(w.Total) {
			t.Errorf("sales=%v: parsed %+v, summary %+v", sales, *g, w)
		}
		// Both Luca line modes must differ: more items than rate lines.
		if w.Items <= w.RateLines {
			t.Errorf("sales=%v: items %d, rate lines %d: the line modes would look the same", sales, w.Items, w.RateLines)
		}
	}
	for _, r := range []int{1, 10, 20} {
		if !rates[r] {
			t.Errorf("no invoice line at %%%d", r)
		}
	}
}

// TestExpensesImport reads the expense sheet as the Masraflar "Excel'den
// yükle" import does (sheet.Read + the cell readers expenseRow uses).
func TestExpensesImport(t *testing.T) {
	dir, p := generate(t, "1")
	rows, err := sheet.Read(deneme.FileExpenses, read(t, dir, deneme.FileExpenses), sheet.ExpenseColumns)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(p.Expenses) || len(rows) != 10 {
		t.Fatalf("rows %d, want %d", len(rows), len(p.Expenses))
	}
	keys := map[string]bool{}
	var total, vat decimal.Decimal
	for i, pr := range rows {
		r, e := pr.Row, p.Expenses[i]
		date, ok := sheet.Date(r["date"])
		if !ok || !date.Equal(e.Date) {
			t.Errorf("line %d: date %q", pr.Line, r["date"])
		}
		tot, ok := sheet.Amount(r["total"])
		if !ok || !tot.Equal(e.Total) {
			t.Errorf("line %d: total %q, want %s", pr.Line, r["total"], e.Total)
		}
		tax, ok := sheet.Amount(r["tax_amount"])
		if !ok || !tax.Equal(e.VAT) || tax.GreaterThan(tot) {
			t.Errorf("line %d: KDV %q", pr.Line, r["tax_amount"])
		}
		rate, ok := sheet.Rate(r["tax_rate"])
		if !ok || !rate.Equal(decimal.NewFromInt(int64(e.Rate))) {
			t.Errorf("line %d: rate %q", pr.Line, r["tax_rate"])
		}
		if id, ok := sheet.TaxID(r["vendor_tax_number"]); !ok || id != e.Vendor.VKN {
			t.Errorf("line %d: VKN %q", pr.Line, r["vendor_tax_number"])
		}
		if m, ok := sheet.PaymentMethod(r["payment_method"]); !ok || m != "cash" {
			t.Errorf("line %d: payment %q", pr.Line, r["payment_method"])
		}
		if _, ok := posting.Find(posting.DefaultCategories, r["category"]); !ok {
			t.Errorf("line %d: category %q is not a default category", pr.Line, r["category"])
		}
		if keys[pr.Key] {
			t.Errorf("line %d: same row key as another row (would be skipped)", pr.Line)
		}
		keys[pr.Key] = true
		total, vat = total.Add(tot), vat.Add(tax)
	}
	s := p.ExpenseSummary()
	if !total.Equal(s.Total) || !vat.Equal(s.VAT) {
		t.Errorf("totals %s / %s, summary %s / %s", total, vat, s.Total, s.VAT)
	}
}

// TestZReportsImport reads the Z sheet as the Z raporları "Excel'den
// yükle" import does and runs the continuity check over the device.
func TestZReportsImport(t *testing.T) {
	dir, p := generate(t, "1")
	rows, err := sheet.Read(deneme.FileZReports, read(t, dir, deneme.FileZReports), sheet.ZColumns)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(p.ZReports) || len(rows) != 30 {
		t.Fatalf("rows %d, want %d (every day of 2026-11)", len(rows), len(p.ZReports))
	}
	var days []posting.ZDay
	var total, cardSum decimal.Decimal
	for i, pr := range rows {
		r, z := pr.Row, p.ZReports[i]
		date, ok := sheet.Date(r["date"])
		if !ok || !date.Equal(z.Date) || r["okc"] != p.OKC {
			t.Errorf("line %d: date %q okc %q", pr.Line, r["date"], r["okc"])
		}
		tot, _ := sheet.Amount(r["total"])
		cash, _ := sheet.Amount(r["cash"])
		card, _ := sheet.Amount(r["card"])
		taxAll, _ := sheet.Amount(r["tax_amount"])
		var sum, vat decimal.Decimal
		for _, rate := range sheet.ZRates {
			b, okB := sheet.Amount(r["base_"+rate])
			v, okT := sheet.Amount(r["vat_"+rate])
			if okT && !okB {
				t.Errorf("line %d: %%%s KDV without matrah", pr.Line, rate)
			}
			sum, vat = sum.Add(b).Add(v), vat.Add(v)
		}
		if !tot.Equal(z.Total) || !sum.Equal(tot) || !cash.Add(card).Equal(tot) || !vat.Equal(taxAll) || !taxAll.Equal(z.TaxTotal()) {
			t.Errorf("line %d: total %s rates %s cash+card %s vat %s/%s", pr.Line, tot, sum, cash.Add(card), vat, taxAll)
		}
		days = append(days, posting.ZDay{ID: int64(i + 1), Date: date, Number: r["z_number"]})
		total, cardSum = total.Add(tot), cardSum.Add(card)
	}
	if f := posting.Continuity(days, posting.MaxGapDays); len(f) != 0 {
		t.Errorf("continuity findings: %v", f)
	}
	s := p.ZSummary()
	if !total.Equal(s.Total) || !cardSum.Equal(s.Card) {
		t.Errorf("totals %s card %s, summary %s / %s", total, cardSum, s.Total, s.Card)
	}
}

// TestBankStatementImport parses the statement with the Banka "Ekstre
// yükle" parser and checks account, running balance and the movements that
// settle invoices and Z reports.
func TestBankStatementImport(t *testing.T) {
	dir, p := generate(t, "1")
	sts, format, err := statement.Parse(deneme.FileBank, read(t, dir, deneme.FileBank))
	if err != nil {
		t.Fatal(err)
	}
	if format != "excel" || len(sts) != 1 {
		t.Fatalf("format %s statements %d", format, len(sts))
	}
	st := sts[0]
	if st.AccountIBAN != p.IBAN || st.BankID != "halkbank" || st.Template == nil || st.Template.Source != statement.SourceBuiltin {
		t.Errorf("account %q bank %q template %+v", st.AccountIBAN, st.BankID, st.Template)
	}
	if len(st.Errors) != 0 || len(st.Lines) != len(p.Bank) {
		t.Fatalf("lines %d (want %d), errors %v", len(st.Lines), len(p.Bank), st.Errors)
	}
	if g := statement.CheckRunning(st.Lines); g != nil {
		t.Errorf("running balance: %s", g.Reason)
	}
	bal := p.Opening
	var in, out decimal.Decimal
	for i, l := range st.Lines {
		e := p.Bank[i]
		a := decimal.RequireFromString(l.Amount)
		if !a.Equal(e.Amount) || (l.Direction == banking.DirOut) != e.Out || !l.TransactionDate.Equal(e.Date) {
			t.Errorf("line %d: %s %s %s, want %s out=%v", i+1, l.TransactionDate.Format("2006-01-02"), l.Direction, l.Amount, e.Amount, e.Out)
		}
		if e.Out {
			bal, out = bal.Sub(a), out.Add(a)
		} else {
			bal, in = bal.Add(a), in.Add(a)
		}
		if l.BalanceAfter == nil || !decimal.RequireFromString(*l.BalanceAfter).Equal(bal) {
			t.Errorf("line %d: balance %v, want %s", i+1, l.BalanceAfter, bal)
		}
		if e.Invoice != "" {
			if !strings.EqualFold(banking.NormalizeDescription(l.CounterpartyName), banking.NormalizeDescription(e.Counter)) {
				t.Errorf("line %d: counterparty %q, want %q", i+1, l.CounterpartyName, e.Counter)
			}
			if !strings.Contains(l.Description, e.Invoice) {
				t.Errorf("line %d: description lacks invoice %s", i+1, e.Invoice)
			}
		}
	}
	if !bal.Equal(p.Closing) {
		t.Errorf("closing %s, want %s", bal, p.Closing)
	}
	s := p.BankSummary()
	if !in.Equal(s.In) || !out.Equal(s.Out) || !p.Opening.Add(in).Sub(out).Equal(p.Closing) {
		t.Errorf("in %s out %s, summary %s / %s", in, out, s.In, s.Out)
	}

	// Settlements: every transfer matches an invoice's total and cari; the
	// POS lines equal the Z reports' card totals.
	totals := map[string]deneme.Invoice{}
	for _, inv := range p.Invoices {
		totals[inv.Number] = inv
	}
	var pos decimal.Decimal
	n := 0
	for _, l := range p.Bank {
		switch l.Kind {
		case deneme.BankCollection, deneme.BankPayment:
			inv := totals[l.Invoice]
			if !inv.Total.Equal(l.Amount) || inv.Counter.Name != l.Counter || inv.Sales == l.Out || l.Date.Before(inv.Date) {
				t.Errorf("%s: transfer %s does not settle the invoice", l.Invoice, l.Amount)
			}
			n++
		case deneme.BankPOS:
			pos = pos.Add(l.Amount)
		}
	}
	if n != 10 || !pos.Equal(p.ZSummary().Card) {
		t.Errorf("settlements %d, POS %s vs Z card %s", n, pos, p.ZSummary().Card)
	}
}

func TestReadmeNamesEveryFileAndTotal(t *testing.T) {
	dir, p := generate(t, "1")
	txt := string(read(t, dir, deneme.FileReadme))
	for _, want := range []string{deneme.FileInvoicesZip, deneme.FileExpenses, deneme.FileZReports, deneme.FileBank,
		"e-Fatura yükle", "Excel'den yükle", "Ekstre yükle", testUnvan, testVKN,
		deneme.TL(p.InvoiceSummary(true).Total), deneme.TL(p.InvoiceSummary(false).Total), deneme.TL(p.ExpenseSummary().Total),
		deneme.TL(p.ZSummary().Total), deneme.TL(p.Closing)} {
		if !strings.Contains(txt, want) {
			t.Errorf("README lacks %q", want)
		}
	}
}
