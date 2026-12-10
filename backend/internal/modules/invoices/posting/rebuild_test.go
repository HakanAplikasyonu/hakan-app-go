package posting

import (
	"testing"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
)

// draftLines is what a draft holds after the entry was written.
func draftLines(e Entry) []db.JournalDraftLine {
	out := make([]db.JournalDraftLine, 0, len(e.Lines))
	for i, l := range e.Lines {
		out = append(out, db.JournalDraftLine{
			LineNo: int32(i + 1), AccountCode: l.Account, Description: l.Description, //nolint:gosec // small
			Debit: repository.Num(l.Debit), Credit: repository.Num(l.Credit), Quantity: repository.NumPtr(l.Quantity),
		})
	}
	return out
}

func build(t *testing.T, in Input, m ae.InvoiceLineMode) Entry {
	t.Helper()
	in.Mode = m
	e, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// A draft built in either layout (or with the descriptions before #1160)
// still looks like a build of its invoice; another account, other totals
// or a description written by hand do not.
func TestBuiltFromInvoice(t *testing.T) {
	for name, in := range map[string]Input{"sales": sales(), "purchase": purchase()} {
		vat := build(t, in, ae.InvoiceLinesByVATRate)
		item := build(t, in, ae.InvoiceLinesByItem)
		if !builtFromInvoice(draftLines(vat), in) || !builtFromInvoice(draftLines(item), in) {
			t.Fatalf("%s: a build is not recognised", name)
		}

		// Before #1160: the base line had the entry's description and the
		// KDV line "<KDV text> <number>".
		legacy := draftLines(vat)
		for i := range legacy {
			if vat.Lines[i].VAT {
				legacy[i].Description = vatText(name == "purchase") + " " + in.Invoice.Number
			} else {
				legacy[i].Description = vat.Description
			}
		}
		if !builtFromInvoice(legacy, in) {
			t.Fatalf("%s: legacy descriptions not recognised: %+v", name, legacy)
		}

		other := draftLines(vat)
		other[1].AccountCode = "600.99"
		if builtFromInvoice(other, in) {
			t.Fatalf("%s: another account passed", name)
		}
		text := draftLines(vat)
		text[1].Description = "Elle yazılan açıklama"
		if builtFromInvoice(text, in) {
			t.Fatalf("%s: a hand-written description passed", name)
		}
		amount := draftLines(vat)
		amount[1].Debit, amount[1].Credit = repository.Num(d("1")), repository.Num(d("0"))
		if builtFromInvoice(amount, in) {
			t.Fatalf("%s: other totals passed", name)
		}
		if builtFromInvoice(draftLines(vat)[:1], in) {
			t.Fatalf("%s: a missing account passed", name)
		}
	}
}

// sameLines compares account, description, amounts and quantity in order.
func TestSameLines(t *testing.T) {
	in := sales()
	vat := build(t, in, ae.InvoiceLinesByVATRate)
	item := build(t, in, ae.InvoiceLinesByItem)
	if !sameLines(draftLines(vat), vat.Lines) || !sameLines(draftLines(item), item.Lines) {
		t.Fatal("same lines differ")
	}
	if sameLines(draftLines(vat), item.Lines) || sameLines(draftLines(item), vat.Lines) {
		t.Fatal("layouts compare equal")
	}
	noQty := draftLines(vat)
	noQty[1].Quantity = repository.NumPtr(nil)
	if sameLines(noQty, vat.Lines) {
		t.Fatal("a missing quantity compares equal")
	}
}

// SkipReason: approved, exported (now or once) and edited drafts stay.
func TestSkipReason(t *testing.T) {
	cases := []struct {
		status   string
		exported bool
		edited   bool
		want     string
	}{
		{"draft", false, false, ""},
		{"draft", false, true, journals.SkipEdited},
		{"draft", true, false, journals.SkipExported},
		{"approved", false, true, journals.SkipApproved},
		{"exported", true, false, journals.SkipExported},
	}
	for _, c := range cases {
		if got := journals.SkipReason(c.status, c.exported, c.edited); got != c.want {
			t.Fatalf("%+v: %q", c, got)
		}
	}
}
