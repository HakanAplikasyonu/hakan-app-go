package lucalists

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	invoiceposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/posting"
)

// groupInvoice is a made-up invoice of the grouped tests: one item at
// %20, the given currency (a foreign one carries its rate).
func groupInvoice(no string, dir model.Direction, typ, cur, net, cari string, issue int) invoiceposting.Input {
	in := e2eInvoice(no, dir, typ, net, dd(net).Mul(dd("0.2")).String(), "", cari)
	if dir == model.DirectionOutgoing {
		in.Items[0].Account = "600.01"
	} else {
		in.Items[0].Account = "153.01"
	}
	in.Invoice.IssueDate = time.Date(2026, 11, issue, 0, 0, 0, 0, time.UTC)
	in.Invoice.Currency = cur
	if cur != "TRY" {
		in.Invoice.ExchangeRate = dd("35")
	}
	if typ == model.TypeIstisna {
		in.Items[0].VAT, in.Invoice.Tax = decimal.Zero, decimal.Zero
		in.Items[0].Rate = rate("0")
		in.Items[0].ExemptionCode = "301"
		in.Invoice.GlobalExemptionCode = "301"
		in.Invoice.Payable = in.Invoice.TaxExclusive
	}
	return in
}

func groupDocs(t *testing.T, ins ...invoiceposting.Input) []Doc {
	t.Helper()
	var docs []Doc
	for _, in := range ins {
		id := uuid.New()
		d, reason := InvoiceDoc(InvoiceKey(id, nil), id, "", in, nil)
		if reason != "" {
			t.Fatalf("%s: %s", in.Invoice.Number, reason)
		}
		docs = append(docs, d)
	}
	return docs
}

// Aylık toplu fiş (#1167): Kasım'ın faturaları yön + tür + para birimi
// grubuna göre ay sonu tarihli tek fişte; her grupta borç = alacak, tutar
// faturaların toplamı; satırlar hesap (ve KDV oranı) başına toplanır, cari
// satırları karşı taraf hesabı başına ayrı kalır; açıklamada fatura sayısı
// ve numara aralığı. Alış ve satış, TL ve EUR, istisna ve normal aynı fişe
// girmez.
func TestGroupDocsByKindAndCurrency(t *testing.T) {
	out := model.DirectionOutgoing
	docs := groupDocs(t,
		groupInvoice("SAT2026000000003", out, model.TypeSatis, "TRY", "300", "120.01", 9),
		groupInvoice("SAT2026000000001", out, model.TypeSatis, "TRY", "100", "120.01", 2),
		groupInvoice("SAT2026000000002", out, model.TypeSatis, "TRY", "200", "120.02", 5),
		groupInvoice("IHR2026000000001", out, model.TypeIstisna, "EUR", "10", "120.03", 4),
		groupInvoice("IHR2026000000002", out, model.TypeIstisna, "EUR", "20", "120.03", 20),
		groupInvoice("ALS2026000000001", model.DirectionIncoming, model.TypeSatis, "TRY", "50", "320.01", 7),
	)
	var total decimal.Decimal
	for _, d := range docs {
		for _, l := range d.Lines {
			total = total.Add(l.Debit)
		}
	}
	grouped := GroupDocs("2026-11", docs)
	if len(grouped) != 3 {
		t.Fatalf("%d grouped fişler, want 3: %+v", len(grouped), grouped)
	}
	end := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	byLabel := map[string]Doc{}
	var sum decimal.Decimal
	for _, g := range grouped {
		byLabel[g.Group.Label] = g
		if !g.Date.Equal(end) || !g.DocDate.Equal(end) {
			t.Errorf("%s dated %s / %s", g.Group.Label, g.Date, g.DocDate)
		}
		var debit, credit decimal.Decimal
		for _, l := range g.Lines {
			debit, credit = debit.Add(l.Debit), credit.Add(l.Credit)
		}
		if !debit.Equal(credit) || !debit.IsPositive() {
			t.Errorf("%s unbalanced %s / %s", g.Group.Label, debit, credit)
		}
		sum = sum.Add(debit)
		v := viewOf(OutgoingInvoices, g)
		if !v.Balanced || v.Date != "2026-11-30" || v.Invoices != len(g.Members) {
			t.Errorf("view %+v", v)
		}
	}
	if !sum.Equal(total) {
		t.Fatalf("groups add up to %s, the invoices to %s", sum, total)
	}

	sales := byLabel["Giden faturalar"]
	if len(sales.Members) != 3 || sales.No != "SAT2026000000001" {
		t.Fatalf("sales group %+v", sales)
	}
	if want := "Kasım 2026 Giden faturalar: 3 fatura, SAT2026000000001 – SAT2026000000003"; sales.Description != want {
		t.Errorf("description %q, want %q", sales.Description, want)
	}
	// 120.01 (two invoices) and 120.02 on their own, debit; 600.01 and the
	// %20 KDV once each, credit.
	got := map[string]string{}
	for _, l := range sales.Lines {
		got[l.Account] = l.Debit.String() + "/" + l.Credit.String()
	}
	want := map[string]string{"120.01": "480/0", "120.02": "240/0", "600.01": "0/600", "391.20": "0/120"}
	if len(got) != len(want) {
		t.Fatalf("sales lines %v, want %v", got, want)
	}
	for a, w := range want {
		if got[a] != w {
			t.Errorf("%s = %s, want %s", a, got[a], w)
		}
	}
	if !sales.Lines[0].Debit.IsPositive() || !sales.Lines[len(sales.Lines)-1].Credit.IsPositive() {
		t.Errorf("debit lines first: %+v", sales.Lines)
	}

	exempt, ok := byLabel["Giden ihracat faturalar (EUR)"]
	if !ok {
		for l := range byLabel {
			if strings.Contains(l, "EUR") {
				exempt, ok = byLabel[l], true
			}
		}
	}
	if !ok || len(exempt.Members) != 2 || !strings.Contains(exempt.Description, "IHR2026000000001 – IHR2026000000002") {
		t.Fatalf("EUR exempt group %+v", byLabel)
	}
	for _, l := range exempt.Lines {
		if strings.HasPrefix(l.Account, "391") {
			t.Errorf("exempt group has KDV line %+v", l)
		}
	}
	purchase := byLabel["Gelen faturalar"]
	if len(purchase.Members) != 1 || !strings.HasSuffix(purchase.Description, ": 1 fatura, ALS2026000000001") {
		t.Fatalf("purchase group %+v", purchase)
	}
	for _, l := range purchase.Lines {
		if strings.HasPrefix(l.Account, "120") || strings.HasPrefix(l.Account, "600") {
			t.Errorf("purchase group carries a sales account %+v", l)
		}
	}
}

// The grouped file: one fiş (one Fiş No) per group, the month's last day
// as Fiş Tarihi and Evrak Tarihi, the first invoice number as Evrak No,
// debit = credit per fiş; no TC/Vergi No on a fiş of many parties.
func TestGroupedFile(t *testing.T) {
	out := model.DirectionOutgoing
	docs := GroupDocs("2026-11", groupDocs(t,
		groupInvoice("SAT2026000000001", out, model.TypeSatis, "TRY", "100", "120.01", 2),
		groupInvoice("SAT2026000000002", out, model.TypeSatis, "TRY", "200", "120.02", 5),
		groupInvoice("IHR2026000000001", out, model.TypeIstisna, "EUR", "10", "120.03", 4),
	))
	es, kept, _, skipped := Entries(docs)
	if len(es) != 2 || len(kept) != 2 || len(skipped) != 0 {
		t.Fatalf("entries %d, skipped %+v", len(es), skipped)
	}
	f, err := WriteFile(OutgoingInvoices, "2026-11", es, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(f.Name, ".xlsx") {
		t.Fatalf("file %q", f.Name)
	}
	debit, credit := map[string]decimal.Decimal{}, map[string]decimal.Decimal{}
	for _, e := range es {
		for _, l := range e.Lines {
			debit[e.No], credit[e.No] = debit[e.No].Add(l.Debit), credit[e.No].Add(l.Credit)
			if l.DocDate == nil || l.DocDate.Format(time.DateOnly) != "2026-11-30" || l.TaxID != "" {
				t.Errorf("fiş %s line %+v", e.No, l)
			}
			if e.Date.Format(time.DateOnly) != "2026-11-30" {
				t.Errorf("fiş %s dated %s", e.No, e.Date)
			}
		}
	}
	for no := range debit {
		if !debit[no].Equal(credit[no]) {
			t.Errorf("fiş %s unbalanced %s / %s", no, debit[no], credit[no])
		}
	}
	if es[1].Lines[0].DocNo != "SAT2026000000001" && es[0].Lines[0].DocNo != "SAT2026000000001" {
		t.Errorf("Evrak No: %q / %q", es[0].Lines[0].DocNo, es[1].Lines[0].DocNo)
	}
}

// One invoice whose account the plan refuses stays out alone: the rest of
// its group still goes as one fiş, and Luca's chart moves reach the group.
func TestGroupLeavesOutOnlyTheRefusedInvoice(t *testing.T) {
	out := model.DirectionOutgoing
	docs := groupDocs(t,
		groupInvoice("SAT2026000000001", out, model.TypeSatis, "TRY", "100", "120.01", 2),
		groupInvoice("SAT2026000000002", out, model.TypeSatis, "TRY", "200", "120.09", 5),
		groupInvoice("SAT2026000000003", out, model.TypeSatis, "TRY", "300", "120.02", 8),
	)
	entries, kept, _, _ := Entries(docs)
	// Luca's chart moved 600.01 to 600.01.001 on every fiş.
	for i := range entries {
		for j := range entries[i].Lines {
			if entries[i].Lines[j].Account == "600.01" {
				entries[i].Lines[j].Account = "600.01.001"
			}
		}
	}
	var refused string
	for _, e := range entries {
		for _, l := range e.Lines {
			if l.Account == "120.09" {
				refused = e.No
			}
		}
	}
	issues := []ae.Issue{{Code: SkipNotInPlan, Severity: ae.SeverityBlocker, EntryNo: refused, Params: map[string]any{"account": "120.09"}}}
	entries, kept, dropped, _ := applyPlan(entries, kept, issues)
	if len(dropped) != 1 || dropped[0].DocumentNo != "SAT2026000000002" {
		t.Fatalf("dropped %+v", dropped)
	}
	es, groups, _, bad := Entries(GroupDocs("2026-11", WithEntryAccounts(kept, entries)))
	if len(es) != 1 || len(bad) != 0 || len(groups[0].Members) != 2 {
		t.Fatalf("grouped %d fişler, %+v, bad %+v", len(es), groups, bad)
	}
	if !strings.HasSuffix(groups[0].Description, ": 2 fatura, SAT2026000000001 – SAT2026000000003") {
		t.Errorf("description %q", groups[0].Description)
	}
	var debit, credit decimal.Decimal
	for _, l := range es[0].Lines {
		if l.Account == "600.01" || l.Account == "120.09" {
			t.Errorf("line %+v", l)
		}
		debit, credit = debit.Add(l.Debit), credit.Add(l.Credit)
	}
	if !debit.Equal(credit) || !debit.Equal(dd("480")) {
		t.Fatalf("group %s / %s", debit, credit)
	}
	if row := rowOf(groups[0], SkipUnbalanced, ""); row.DocumentNo != "SAT2026000000001 – SAT2026000000003" {
		t.Errorf("row %+v", row)
	}
}

func TestMonthEnd(t *testing.T) {
	for p, want := range map[string]string{"2026-11": "2026-11-30", "2028-02": "2028-02-29", "2026-12": "2026-12-31"} {
		if got := MonthEnd(p).Format(time.DateOnly); got != want {
			t.Errorf("%s: %s, want %s", p, got, want)
		}
	}
	if !MonthEnd("2026-13").IsZero() || !MonthEnd("").IsZero() {
		t.Error("invalid period")
	}
}

// The setting: monthly is valid, opt-in (not the default) and lays each
// invoice out by VAT rate.
func TestMonthlySetting(t *testing.T) {
	m := ae.InvoiceLinesMonthly
	if !m.Valid() || !m.Grouped() || m.Layout() != ae.InvoiceLinesByVATRate || m.OrDefault() != m {
		t.Fatalf("monthly %v %v %v", m.Valid(), m.Grouped(), m.Layout())
	}
	if ae.InvoiceLineMode("").OrDefault() != ae.InvoiceLinesByVATRate || ae.InvoiceLinesByVATRate.Grouped() || ae.InvoiceLinesByItem.Grouped() {
		t.Fatal("default must stay one fiş per invoice")
	}
}

// A grouped fiş's key and UUID come from its invoices: the same invoices
// give the same key; a later transfer of the same month and group with
// other invoices gets another key and UUID (no clash in the file or the
// export records).
func TestGroupKeyFollowsMembers(t *testing.T) {
	out := model.DirectionOutgoing
	first := groupDocs(t,
		groupInvoice("SAT2026000000001", out, model.TypeSatis, "TRY", "100", "120.01", 2),
		groupInvoice("SAT2026000000002", out, model.TypeSatis, "TRY", "200", "120.02", 5),
	)
	later := groupDocs(t, groupInvoice("SAT2026000000003", out, model.TypeSatis, "TRY", "300", "120.01", 20))
	a := GroupDocs("2026-11", first)
	b := GroupDocs("2026-11", later)
	if len(a) != 1 || len(b) != 1 || a[0].Group.Key != b[0].Group.Key {
		t.Fatalf("groups %+v / %+v", a, b)
	}
	if a[0].Key == b[0].Key || a[0].UUID == b[0].UUID {
		t.Fatalf("disjoint transfers share a key %q / %s", a[0].Key, a[0].UUID)
	}
	if !strings.HasPrefix(a[0].Key, "group:2026-11:"+a[0].Group.Key+":") || len(a[0].Key) != len("group:2026-11:"+a[0].Group.Key+":")+8 {
		t.Errorf("key %q", a[0].Key)
	}
	// The same invoices, in another order: the same key and UUID.
	again := GroupDocs("2026-11", []Doc{first[1], first[0]})
	if again[0].Key != a[0].Key || again[0].UUID != a[0].UUID {
		t.Fatalf("same members, other key %q / %q", again[0].Key, a[0].Key)
	}
	// Another month: another key.
	if GroupDocs("2026-12", first)[0].Key == a[0].Key {
		t.Fatal("period not in the key")
	}
}
