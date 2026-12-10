package lucalists

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	invoiceposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/posting"
)

// Faturaları Luca'ya aktarma düzeni (#1160): KDV oranına göre tek satırda
// her oranın matrahı tek satır, Miktar 1; kalem kalemde her kalem ayrı satır,
// Miktar kalemin miktarı, açıklamada birim ve birim fiyat. İki düzende de fiş
// dengede ve aynı tutarda; KDV ve cari satırlarında Miktar boş.
func TestInvoiceLineModesInFile(t *testing.T) {
	in := salesInput()
	in.Items = []invoiceposting.Item{
		{LineNo: 1, Name: "Masa", Net: dd("600"), VAT: dd("120"), Rate: rate("20"), Account: "600.01", Quantity: dd("2"), Unit: "C62", UnitPrice: dd("300")},
		{LineNo: 2, Name: "Sandalye", Net: dd("400"), VAT: dd("80"), Rate: rate("20"), Account: "600.01", Quantity: dd("4"), Unit: "C62", UnitPrice: dd("100")},
		{LineNo: 3, Name: "Kitap", Net: dd("1000"), VAT: dd("100"), Rate: rate("10"), Account: "600.01", Quantity: dd("2.5"), Unit: "KGM", UnitPrice: dd("400")},
	}
	cases := []struct {
		mode  ae.InvoiceLineMode
		bases []string // 600.01 rows: Miktar | start of Detay Açıklama
	}{
		{ae.InvoiceLinesByVATRate, []string{"1|Satış faturası SAT2026000000007 (03.10.2026) Örnek Müşteri Ltd. (KDV %20)", "1|Satış faturası SAT2026000000007 (03.10.2026) Örnek Müşteri Ltd. (KDV %10)"}},
		{ae.InvoiceLinesByItem, []string{"2|Masa 2 adet x 300,00", "4|Sandalye 4 adet x 100,00", "2.5|Kitap 2,5 kg x 400,00"}},
	}
	for _, c := range cases {
		t.Run(string(c.mode), func(t *testing.T) {
			x := in
			x.Mode = c.mode
			id := uuid.New()
			d, reason := InvoiceDoc(InvoiceKey(id, nil), id, "", x, nil)
			if reason != "" {
				t.Fatal(reason)
			}
			rows, _ := fileRows(t, OutgoingInvoices, []Doc{d})
			var bases []string
			var debit, credit decimal.Decimal
			for _, r := range rows[1:] {
				for len(r) < len(lucaHeader) {
					r = append(r, "")
				}
				if r[3] == "600.01" {
					bases = append(bases, r[9]+"|"+r[6])
				} else if r[9] != "" {
					t.Errorf("Miktar on %s: %q", r[3], r[9])
				}
				debit, credit = debit.Add(amtCell(r[7])), credit.Add(amtCell(r[8]))
			}
			if len(bases) != len(c.bases) {
				t.Fatalf("base rows %v", bases)
			}
			for i, w := range c.bases {
				if !strings.HasPrefix(bases[i], w) {
					t.Errorf("base row %d = %q, want %q…", i, bases[i], w)
				}
			}
			if !debit.Equal(credit) || !debit.Equal(dd("2300")) {
				t.Fatalf("unbalanced %s / %s", debit, credit)
			}
		})
	}
}
