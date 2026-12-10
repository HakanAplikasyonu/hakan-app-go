package lucalists

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	invoiceposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/posting"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
)

// #1165: gelir ve gider aynı fişte olmayacak. Luca aynı Fiş No ve Fiş
// Tarihi taşıyan satırları tek fiş sayar; her liste kendi dosyasına yazılır
// ve her fiş tek bir belgedir. Alış fişinde satış hesabı (120, 391, 600,
// 601), satış fişinde alış hesabı (153, 191, 320, 7xx) bulunmaz; banka ve
// Z fişleri de birbirine ya da faturalara karışmaz. Bütün belgeler aynı
// gündedir: tarih farkı ayrımı tesadüfen sağlamasın.

// purchaseSide / salesSide: the accounts the issue names for each side.
var (
	purchaseSide = []string{"153", "191", "320", "7"}
	salesSide    = []string{"120", "391", "600", "601"}
)

func onSide(account string, side []string) bool {
	for _, p := range side {
		if strings.HasPrefix(account, p) {
			return true
		}
	}
	return false
}

type fis struct{ no, date string }

func TestNoFisMixesDirectionsOrKinds(t *testing.T) {
	same := day(14)
	invoice := func(in func() invoiceposting.Input, number string) Doc {
		t.Helper()
		x := in()
		x.Invoice.Number, x.Invoice.IssueDate = number, same
		id := uuid.New()
		d, reason := InvoiceDoc(InvoiceKey(id, nil), id, "", x, nil)
		if reason != "" {
			t.Fatal(reason)
		}
		return d
	}
	purchases := []Doc{invoice(purchaseInput, "ALS2026000000001"), invoice(purchaseInput, "ALS2026000000002")}
	sales := []Doc{invoice(salesInput, "SAT2026000000001"), invoice(salesInput, "SAT2026000000002")}
	bankIn, _ := BankDoc(Movement{UUID: uuid.New(), ID: 11, Date: same, In: true, Amount: dd("2300"), Currency: "TRY",
		Account: "120.01.002", BankAccount: "102.01"})
	bankOut, _ := BankDoc(Movement{UUID: uuid.New(), ID: 12, Date: same, Amount: dd("1750"), Currency: "TRY",
		Account: "320.01.005", BankAccount: "102.01"})
	z, reason := ZDoc(ZReport{UUID: uuid.New(), Date: same, ZNumber: "0007", Currency: "TRY", Total: dd("120"), Tax: dd("20"),
		Lines: []receiptposting.ZVatLine{{Rate: dd("20"), Base: dd("100"), Tax: dd("20")}}}, plan)
	if reason != "" {
		t.Fatal(reason)
	}

	cases := []struct {
		list List
		docs []Doc
		// forbidden: accounts that must never be on a fiş of this file.
		forbidden []string
	}{
		{IncomingInvoices, purchases, salesSide},
		{OutgoingInvoices, sales, purchaseSide},
		{BankTransactions, []Doc{bankIn, bankOut}, nil},
		{ZReports, []Doc{z}, purchaseSide},
	}
	names := map[string]List{}
	for _, tc := range cases {
		es, kept, _, skipped := Entries(tc.docs)
		if len(skipped) > 0 || len(kept) != len(tc.docs) {
			t.Fatalf("%s: skipped %+v", tc.list, skipped)
		}
		f, err := WriteFile(tc.list, "2026-10", es, nil)
		if err != nil {
			t.Fatal(err)
		}
		if other, dup := names[f.Name]; dup {
			t.Fatalf("%s and %s share the file %q", tc.list, other, f.Name)
		}
		names[f.Name] = tc.list

		rows, _ := fileRows(t, tc.list, tc.docs)
		evrak := map[fis]map[string]bool{}
		for i, r := range rows[1:] {
			for len(r) < len(lucaHeader) {
				r = append(r, "")
			}
			key := fis{r[0], r[1]}
			if evrak[key] == nil {
				evrak[key] = map[string]bool{}
			}
			evrak[key][r[4]] = true
			if onSide(r[3], tc.forbidden) {
				t.Errorf("%s row %d: account %s does not belong in this file's fiş", tc.list, i+1, r[3])
			}
		}
		// One document per fiş: no two documents (an income and an
		// expense, two kinds) ever share a Fiş No and Fiş Tarihi.
		if len(evrak) != len(tc.docs) {
			t.Errorf("%s: %d fiş for %d documents", tc.list, len(evrak), len(tc.docs))
		}
		for k, docs := range evrak {
			if len(docs) != 1 {
				t.Errorf("%s fiş %s / %s carries %d documents: %v", tc.list, k.no, k.date, len(docs), docs)
			}
		}
	}
}
