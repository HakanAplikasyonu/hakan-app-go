package taxreturns

import (
	"fmt"
	"sort"

	"github.com/shopspring/decimal"
)

// KDV2Input is everything ComputeKDV2 needs: the period's grouped invoice
// lines (the same rows as KDV1).
type KDV2Input struct {
	Invoices     []InvoiceLine
	InvoiceStats InvoiceStats
	// Foreign: the period's foreign service invoices (#780 C).
	Foreign []ForeignServiceLine
}

// KDV2Row is one row of "Tevkifat uygulanan işlemler": alışlarda tevkif
// edilen KDV, işlem türü (tevkifat kodu) ve oranına göre.
type KDV2Row struct {
	Code string `json:"code"`
	Rate string `json:"rate"`
	// Ratio is the tevkifat oranı ("9/10").
	Ratio        string `json:"ratio"`
	InvoiceCount int64  `json:"invoice_count"`
	Base         Money  `json:"base"`
	VAT          Money  `json:"vat"`
	Withheld     Money  `json:"withheld"`
	// Source is "foreign_service" for "sorumlu sıfatıyla KDV (yurt dışı
	// hizmet)" rows built from foreign invoices; Code is then the service
	// kind (reklam, bulut ...). Empty for domestic withholding rows.
	Source string `json:"source,omitempty"`
}

// KDV2Totals are the declaration totals.
type KDV2Totals struct {
	Base Money `json:"base"`
	VAT  Money `json:"vat"`
	// Payable is the tevkif edilen KDV: ödenecek KDV of the 2 No.lu beyan.
	Payable Money `json:"payable"`
}

// KDV2 is the 2 No.lu KDV beyannamesi preview (#575).
type KDV2 struct {
	Rows   []KDV2Row  `json:"rows"`
	Totals KDV2Totals `json:"totals"`
}

// ComputeKDV2 builds the 2 No.lu KDV beyannamesi: the taxpayer, as the
// buyer, withheld part of the seller's VAT (KDV tevkifatı) and declares it
// "sorumlu sıfatıyla". Rules:
//
//   - Incoming invoices with a withholding amount, except returns (an
//     incoming IADE is a sales return), grouped by withholding code and
//     VAT rate.
//   - Payable = the withheld VAT. The same amount is deducted in KDV1
//     ("sorumlu sıfatıyla beyan edilen KDV"), so both returns are filed
//     together.
func ComputeKDV2(in KDV2Input) (KDV2, []CheckItem) {
	type acc struct {
		code                string
		rate                decimal.Decimal
		count               int64
		base, vat, withheld decimal.Decimal
	}
	groups := map[string]*acc{}
	var missingCode int64
	for _, l := range in.Invoices {
		if l.Direction != dirIncoming || l.Type == typeReturn || !l.Withholding.IsPositive() {
			continue
		}
		if l.WithholdingCode == "" {
			missingCode += l.Count
		}
		k := l.WithholdingCode + "|" + rateString(l.Rate)
		a := groups[k]
		if a == nil {
			a = &acc{code: l.WithholdingCode, rate: l.Rate}
			groups[k] = a
		}
		a.count += l.Count
		a.base, a.vat, a.withheld = a.base.Add(l.Base), a.vat.Add(l.VAT), a.withheld.Add(l.Withholding)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	// İşlem türü koduna, sonra orana göre; kodsuz satırlar en sonda
	// ("|" rakamlardan büyük).
	sort.Strings(keys)
	out := KDV2{Rows: []KDV2Row{}}
	var base, vat, withheld decimal.Decimal
	for _, k := range keys {
		a := groups[k]
		out.Rows = append(out.Rows, KDV2Row{
			Code: a.code, Rate: rateString(a.rate), Ratio: ratio(a.withheld, a.vat), InvoiceCount: a.count,
			Base: M(a.base), VAT: M(a.vat), Withheld: M(a.withheld),
		})
		base, vat, withheld = base.Add(a.base), vat.Add(a.vat), withheld.Add(a.withheld)
	}
	// Yurt dışından alınan hizmet: KDV'nin tamamı sorumlu sıfatıyla
	// beyan edilir (KDVK 9/1); işlem türüne (hizmet türü) ve orana göre.
	fg, fst := groupForeign(in.Foreign, func(ForeignServiceLine) bool { return true },
		func(l ForeignServiceLine) (string, string, decimal.Decimal) {
			return l.Kind + "|" + rateString(l.VATRate), l.Kind, l.VATRate
		},
		func(l ForeignServiceLine) *decimal.Decimal { return l.KDV2TRY })
	var foreignVAT decimal.Decimal
	var foreignCount int64
	for _, g := range fg {
		out.Rows = append(out.Rows, KDV2Row{
			Code: g.kind, Rate: rateString(g.rate), Ratio: "10/10", InvoiceCount: g.count,
			Base: M(g.base), VAT: M(g.tax), Withheld: M(g.tax), Source: SourceForeignService,
		})
		base, vat, withheld = base.Add(g.base), vat.Add(g.tax), withheld.Add(g.tax)
		foreignVAT, foreignCount = foreignVAT.Add(g.tax), foreignCount+g.count
	}
	out.Totals = KDV2Totals{Base: M(base), VAT: M(vat), Payable: M(withheld)}

	var c []CheckItem
	if len(out.Rows) == 0 {
		c = append(c, item("NO_WITHHOLDING", SeverityInfo,
			"Bu dönem tevkifatlı alış faturası ya da onaylı yabancı hizmet faturası yok; 2 No.lu KDV beyannamesi verilmez.", 0))
	} else {
		c = append(c, itemAmount("KDV1_RESPONSIBLE", SeverityInfo,
			"Tevkif edilen KDV, 1 No.lu beyanda \"sorumlu sıfatıyla beyan edilen KDV\" olarak indirilir; iki beyanı birlikte verin.", 0, withheld))
	}
	if foreignVAT.IsPositive() {
		c = append(c, itemAmount("FOREIGN_SERVICE_KDV2", SeverityInfo,
			"Onaylı yabancı hizmet faturalarının KDV'si \"sorumlu sıfatıyla KDV (yurt dışı hizmet)\" olarak beyana eklendi.", foreignCount, foreignVAT))
	}
	if fst.missingRate > 0 {
		c = append(c, item("FOREIGN_MISSING_RATE", SeverityWarning,
			fmt.Sprintf("%d onaylı yabancı hizmet faturasında kur yok; beyana alınmadı. Yabancı faturalar sekmesinde kuru girin.", fst.missingRate), fst.missingRate))
	}
	if fst.draft > 0 {
		c = append(c, item("FOREIGN_UNCONFIRMED", SeverityWarning,
			fmt.Sprintf("%d yabancı hizmet faturası onaylanmadı; beyana alınmadı. Yabancı faturalar sekmesinde kontrol edip onaylayın.", fst.draft), fst.draft))
	}
	if missingCode > 0 {
		c = append(c, item("MISSING_WITHHOLDING_CODE", SeverityWarning,
			fmt.Sprintf("%d tevkifatlı alış faturasında tevkifat kodu (işlem türü) yok; beyanda işlem türünü elle seçin.", missingCode), missingCode))
	}
	if n := in.InvoiceStats.MissingExchangeRate; n > 0 {
		c = append(c, item("MISSING_EXCHANGE_RATE", SeverityWarning,
			fmt.Sprintf("%d döviz faturasında kur yok; beyana alınmadı.", n), n))
	}
	if n := in.InvoiceStats.Draft; n > 0 {
		c = append(c, item("DRAFT_INVOICES", SeverityInfo, fmt.Sprintf("%d taslak fatura beyana alınmadı.", n), n))
	}
	c = append(c, excludedInvoices(in.InvoiceStats)...)
	return out, c
}
