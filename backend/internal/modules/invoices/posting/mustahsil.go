package posting

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

// e-Müstahsil makbuzu (#1167): the crop bought from a producer, with the
// deductions the buyer withholds and pays on the producer's behalf.
//
//	153 / 150 / 7xx (satır hesabı)  B  brüt tutar
//	  360 gelir vergisi stopajı       A  stopaj (0003 / 0011)
//	  361 SGK / Bağ-Kur prim kesintisi A  prim kesintisi
//	  360 diğer kesintiler            A  borsa tescil ücreti, mera fonu …
//	  320 üretici cari (ya da 100 / 102) A  net ödenen
//
// Every account comes from the taxpayer's invoice tax accounts
// (TaxAccounts.Producer*) when set, else from the plan. The line accounts
// are the approved ones, like any purchase.

// DocumentClassMustahsil is invoices.document_class of a makbuz.
const DocumentClassMustahsil = "mustahsil"

// Deduction kinds of a makbuz.
const (
	DeductionStopaj = "stopaj"
	DeductionSocial = "social_security"
	DeductionOther  = "other"
)

// DeductionKind classifies a makbuz deduction by its UBL tax type code and
// name: gelir vergisi stopajı, SGK / Bağ-Kur prim kesintisi, or another
// deduction (borsa tescil ücreti, mera fonu …).
func DeductionKind(code, name string) string {
	if stopaj(code) {
		return DeductionStopaj
	}
	up := strings.ToUpper(strings.NewReplacer("ğ", "G", "Ğ", "G", "ı", "I", "İ", "I", "ş", "S", "Ş", "S", "ü", "U", "Ü", "U", "ö", "O", "Ö", "O", "ç", "C", "Ç", "C").Replace(code + " " + name))
	for _, w := range []string{"SGK", "BAG-KUR", "BAGKUR", "BAG KUR", "SOSYAL GUVENLIK", "PRIM"} {
		if strings.Contains(up, w) {
			return DeductionSocial
		}
	}
	return DeductionOther
}

// deductionName is a deduction line's description.
func deductionName(kind, code, name string) string {
	if n := strings.TrimSpace(name); n != "" {
		return n
	}
	switch kind {
	case DeductionStopaj:
		return "Gelir vergisi stopajı"
	case DeductionSocial:
		return "SGK prim kesintisi"
	}
	if code == "8001" {
		return "Borsa tescil ücreti"
	}
	if code == "9040" {
		return "Mera fonu"
	}
	return "Kesinti " + code
}

// ProducerAccounts are the accounts a makbuz is booked to.
type ProducerAccounts struct {
	Stopaj, Social, Other string
	// Payment is the account of the net paid ("" = the producer's cari).
	Payment string
}

// ProducerAccountsOf resolves the makbuz accounts: the taxpayer's setting,
// else the plan (360: the only leaf named stopaj / gelir vergisi, else the
// only leaf; 361 the same way), else the main account.
func ProducerAccountsOf(t TaxAccounts, plan []engine.PlanAccount) ProducerAccounts {
	named := func(main string, words ...string) string {
		var found []string
		for _, a := range plan {
			if !a.IsLeaf || !strings.HasPrefix(a.Code, main+".") {
				continue
			}
			up := strings.ToUpper(a.Name)
			for _, w := range words {
				if strings.Contains(up, w) {
					found = append(found, a.Code)
					break
				}
			}
		}
		if len(found) == 1 {
			return found[0]
		}
		return leaf(main, plan)
	}
	return ProducerAccounts{
		Stopaj:  firstOf(t.ProducerWithholding, named("360", "STOPAJ", "GELİR VERG", "GELIR VERG", "MÜSTAHSİL", "MUSTAHSIL")),
		Social:  firstOf(t.ProducerSocialSecurity, leaf("361", plan)),
		Other:   firstOf(t.ProducerOtherDeductions, leaf("360", plan)),
		Payment: strings.TrimSpace(t.ProducerPayment),
	}
}

// IsMustahsil reports whether the invoice is an e-Müstahsil makbuzu.
func IsMustahsil(inv Invoice) bool { return inv.DocumentClass == DocumentClassMustahsil }

// buildMustahsil books a makbuz (Build calls it for document class
// mustahsil).
func buildMustahsil(in Input) (Entry, error) {
	inv := in.Invoice
	if inv.Excluded {
		return Entry{}, refuse(ReasonExcluded, "")
	}
	if inv.Status != "active" {
		return Entry{}, refuse(ReasonNotActive, inv.Status)
	}
	if inv.Direction != string(model.DirectionIncoming) || inv.Type != model.TypeAlis {
		return Entry{}, refuse(ReasonUnsupportedType, inv.Type)
	}
	if foreign(inv.Currency) {
		return Entry{}, refuse(ReasonForeignCurrency, inv.Currency)
	}
	if len(in.Items) == 0 {
		return Entry{}, refuse(ReasonNoItems, "")
	}
	acc := ProducerAccountsOf(in.Accounts, in.Plan)

	items := make([]Item, len(in.Items))
	copy(items, in.Items)
	type ded struct {
		kind, code, name string
		amount           decimal.Decimal
	}
	var deds []ded
	var gross, lineDed, lineStopaj decimal.Decimal
	for i := range items {
		it := &items[i]
		if strings.TrimSpace(it.Account) == "" {
			return Entry{}, &Refusal{Code: ReasonItemAccount, LineNo: it.LineNo}
		}
		// No KDV on a makbuz: the base lines carry no rate.
		it.Rate, it.VAT = nil, decimal.Zero
		gross = gross.Add(it.Net)
		for _, t := range it.Taxes {
			if t.Kind != "tax" || t.Amount.IsZero() || t.TypeCode == vatTypeCode {
				continue
			}
			k := DeductionKind(t.TypeCode, t.Name)
			deds = append(deds, ded{kind: k, code: t.TypeCode, name: t.Name, amount: t.Amount})
			lineDed = lineDed.Add(t.Amount)
			if k == DeductionStopaj {
				lineStopaj = lineStopaj.Add(t.Amount)
			}
		}
	}
	grossT := inv.TaxExclusive.Round(2)
	netT := inv.Net.Round(2)
	dedT := grossT.Sub(netT)
	if !gross.Round(2).Equal(grossT) || netT.IsNegative() || dedT.IsNegative() {
		return Entry{}, refuse(ReasonTotalsMismatch, fmt.Sprintf("satırlar %s, makbuz brüt %s, net %s",
			gross.StringFixed(2), grossT.StringFixed(2), netT.StringFixed(2)))
	}
	switch {
	case len(deds) == 0:
		// Deductions only on the header: stopaj, the rest as other.
		if inv.IncomeTax.IsPositive() {
			deds = append(deds, ded{kind: DeductionStopaj, code: "0003", amount: inv.IncomeTax})
		}
		if rest := dedT.Sub(inv.IncomeTax.Round(2)); rest.IsPositive() {
			deds = append(deds, ded{kind: DeductionOther, amount: rest})
		} else if rest.IsNegative() {
			return Entry{}, refuse(ReasonTotalsMismatch, fmt.Sprintf("stopaj %s, kesintiler %s", inv.IncomeTax.StringFixed(2), dedT.StringFixed(2)))
		}
	case !lineDed.Round(2).Equal(dedT):
		return Entry{}, refuse(ReasonTotalsMismatch, fmt.Sprintf("satır kesintileri %s, brüt − net %s", lineDed.StringFixed(2), dedT.StringFixed(2)))
	case !lineStopaj.Round(2).Equal(inv.IncomeTax.Round(2)):
		return Entry{}, refuse(ReasonSpecialTax, fmt.Sprintf("satır stopajı %s, makbuz %s", lineStopaj.StringFixed(2), inv.IncomeTax.StringFixed(2)))
	}

	desc := strings.TrimSpace(fmt.Sprintf("Müstahsil makbuzu %s (%s) %s", inv.Number, inv.IssueDate.Format("02.01.2006"), inv.Counterpart))
	bases := fitTotal(baseLines(in.Mode, desc, items), grossT)

	// Deduction lines: one per account and code, in order of appearance.
	var dg []group
	idx := map[string]int{}
	for _, d := range deds {
		account := acc.Other
		switch d.kind {
		case DeductionStopaj:
			account = acc.Stopaj
		case DeductionSocial:
			account = acc.Social
		}
		key := account + "|" + d.kind + "|" + d.code
		if i, ok := idx[key]; ok {
			dg[i].Amount = dg[i].Amount.Add(d.amount)
			continue
		}
		idx[key] = len(dg)
		dg = append(dg, group{Line: Line{Account: account, Description: deductionName(d.kind, d.code, d.name) + " " + inv.Number}, Amount: d.amount})
	}
	dg = fitTotal(dg, dedT)

	payAccount := firstOf(acc.Payment, in.Cari, MainsOf(inv).Cari)
	var lines []Line
	for _, g := range bases {
		l := g.Line
		l.Debit = g.Amount
		lines = append(lines, l)
	}
	for _, g := range dg {
		l := g.Line
		l.Credit = g.Amount
		lines = append(lines, l)
	}
	lines = append(lines, Line{Account: payAccount, Description: desc, Credit: netT})
	e := Entry{
		Date: inv.IssueDate, Description: desc, DocumentType: "invoice_purchase", DocumentNo: inv.Number,
		DocumentDate: inv.IssueDate, SourceID: fmt.Sprint(inv.ID), Lines: round(lines), Group: GroupOf(inv, in.Items),
	}
	if !e.Balanced() {
		return Entry{}, refuse(ReasonTotalsMismatch, "borç ve alacak tutmuyor")
	}
	return e, nil
}
