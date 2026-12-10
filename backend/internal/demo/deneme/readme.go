package deneme

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// RateTotal is the base and VAT of one rate.
type RateTotal struct {
	Rate int
	Base decimal.Decimal
	VAT  decimal.Decimal
}

// InvoiceTotals sums the sales (sales=true) or purchase invoices.
type InvoiceTotals struct {
	Count     int
	Items     int
	RateLines int // Σ distinct VAT rates per invoice (Luca "KDV oranına göre" base lines, one account)
	ByRate    []RateTotal
	Base      decimal.Decimal
	VAT       decimal.Decimal
	Total     decimal.Decimal
}

// InvoiceSummary returns the totals of one direction.
func (p *Package) InvoiceSummary(sales bool) InvoiceTotals {
	var t InvoiceTotals
	by := map[int]*RateTotal{}
	for _, inv := range p.Invoices {
		if inv.Sales != sales {
			continue
		}
		t.Count++
		t.Items += len(inv.Lines)
		t.RateLines += len(inv.Rates())
		t.Base, t.VAT, t.Total = t.Base.Add(inv.Base), t.VAT.Add(inv.VAT), t.Total.Add(inv.Total)
		for _, l := range inv.Lines {
			if by[l.Rate] == nil {
				by[l.Rate] = &RateTotal{Rate: l.Rate}
			}
			by[l.Rate].Base, by[l.Rate].VAT = by[l.Rate].Base.Add(l.Base), by[l.Rate].VAT.Add(l.VAT)
		}
	}
	t.ByRate = ordered(by)
	return t
}

func ordered(by map[int]*RateTotal) []RateTotal {
	var out []RateTotal
	for _, r := range []int{0, 1, 10, 20} {
		if v := by[r]; v != nil {
			out = append(out, *v)
		}
	}
	return out
}

// ExpenseTotals sums the expense receipts.
type ExpenseTotals struct {
	Count  int
	ByRate []RateTotal
	Base   decimal.Decimal
	VAT    decimal.Decimal
	Total  decimal.Decimal
}

// ExpenseSummary returns the expense totals.
func (p *Package) ExpenseSummary() ExpenseTotals {
	var t ExpenseTotals
	by := map[int]*RateTotal{}
	for _, e := range p.Expenses {
		t.Count++
		t.Base, t.VAT, t.Total = t.Base.Add(e.Base), t.VAT.Add(e.VAT), t.Total.Add(e.Total)
		if by[e.Rate] == nil {
			by[e.Rate] = &RateTotal{Rate: e.Rate}
		}
		by[e.Rate].Base, by[e.Rate].VAT = by[e.Rate].Base.Add(e.Base), by[e.Rate].VAT.Add(e.VAT)
	}
	t.ByRate = ordered(by)
	return t
}

// ZTotals sums the Z reports.
type ZTotals struct {
	Count     int
	RateLines int // Σ rates per report (Luca: one 600 line per rate)
	ByRate    []RateTotal
	VAT       decimal.Decimal
	Cash      decimal.Decimal
	Card      decimal.Decimal
	Total     decimal.Decimal
}

// ZSummary returns the Z report totals.
func (p *Package) ZSummary() ZTotals {
	var t ZTotals
	by := map[int]*RateTotal{}
	for _, z := range p.ZReports {
		t.Count++
		t.RateLines += len(z.Base)
		t.VAT, t.Cash, t.Card, t.Total = t.VAT.Add(z.TaxTotal()), t.Cash.Add(z.Cash), t.Card.Add(z.Card), t.Total.Add(z.Total)
		for r, b := range z.Base {
			if by[r] == nil {
				by[r] = &RateTotal{Rate: r}
			}
			by[r].Base, by[r].VAT = by[r].Base.Add(b), by[r].VAT.Add(z.VAT[r])
		}
	}
	t.ByRate = ordered(by)
	return t
}

// KindTotal is the count and sum of one kind of bank movement.
type KindTotal struct {
	Kind   string
	Count  int
	Amount decimal.Decimal
}

// BankTotals sums the statement.
type BankTotals struct {
	Count  int
	In     decimal.Decimal
	Out    decimal.Decimal
	InN    int
	OutN   int
	ByKind []KindTotal
}

// BankSummary returns the statement totals.
func (p *Package) BankSummary() BankTotals {
	var t BankTotals
	by := map[string]*KindTotal{}
	for _, l := range p.Bank {
		t.Count++
		if l.Out {
			t.Out, t.OutN = t.Out.Add(l.Amount), t.OutN+1
		} else {
			t.In, t.InN = t.In.Add(l.Amount), t.InN+1
		}
		if by[l.Kind] == nil {
			by[l.Kind] = &KindTotal{Kind: l.Kind}
		}
		by[l.Kind].Count++
		by[l.Kind].Amount = by[l.Kind].Amount.Add(l.Amount)
	}
	for _, k := range []string{BankCollection, BankPayment, BankPOS, BankFee, BankTax} {
		if v := by[k]; v != nil {
			t.ByKind = append(t.ByKind, *v)
		}
	}
	return t
}

// TL formats an amount the Turkish way: 1.234,56.
func TL(d decimal.Decimal) string {
	s := d.StringFixed(2)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := b.String() + "," + frac
	if neg {
		out = "-" + out
	}
	return out
}

var kindLabel = map[string]string{
	BankCollection: "Müşteriden tahsilat (giriş)",
	BankPayment:    "Tedarikçiye ödeme (çıkış)",
	BankPOS:        "POS gün sonu tahsilatı (giriş)",
	BankFee:        "Banka masrafı, BSMV, POS komisyonu (çıkış)",
	BankTax:        "Vergi ve SGK ödemesi (çıkış)",
}

// Readme is the README.txt of the package (Turkish, for the office).
func (p *Package) Readme() string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	month := trMonths[p.First.Month()-1] + " " + fmt.Sprint(p.First.Year())
	w("HAKAN DENEME VERİ PAKETİ - %s", month)
	w("=================================================")
	w("")
	w("Bu klasördeki her şey uydurmadır: cariler, VKN'ler, IBAN, yazarkasa seri numarası ve")
	w("tutarlar gerçek kişi ya da firmalara ait değildir. Yalnızca deneme mükellefinin")
	w("VKN'si ve unvanı sizin verdiğiniz değerdir.")
	w("")
	w("Deneme mükellefi : %s", p.Own.Name)
	w("VKN              : %s", p.Own.VKN)
	w("Dönem            : %s - %s", p.First.Format("02.01.2006"), p.Last.Format("02.01.2006"))
	w("Seed             : %d (aynı seed aynı dosyaları üretir)", p.Opt.Seed)
	w("")
	w("YÜKLEME SIRASI")
	w("--------------")
	w("Dosyaları HAKAN'da deneme mükellefinin sayfasında, aşağıdaki sırayla yükleyin.")
	w("Faturalar önce gelsin: cariler faturalardan açılır, banka hareketleri de")
	w("faturalarla eşleşir.")
	w("")
	w("1) %s", FileInvoicesZip)
	w("   Sayfa : Faturalar > \"e-Fatura yükle\"")
	w("   İçerik: %d fatura (%d satış, %d alış), e-Fatura (TEMELFATURA) ve e-Arşiv.", len(p.Invoices), p.InvoiceSummary(true).Count, p.InvoiceSummary(false).Count)
	w("   ZIP'i tek seferde yükleyin. Aynı faturalar \"%s\" klasöründe tek tek de var;", InvoiceDir)
	w("   ZIP'i yüklediyseniz onları ayrıca yüklemeyin (aynı ETTN ikinci kez eklenmez).")
	w("2) %s", FileExpenses)
	w("   Sayfa : Masraflar > \"Excel'den yükle\"")
	w("   İçerik: %d masraf fişi (akaryakıt, kırtasiye, yemek). Kategori sütunu dolu.", len(p.Expenses))
	w("3) %s", FileZReports)
	w("   Sayfa : Z raporları > \"Excel'den yükle\"")
	w("   İçerik: %d Z raporu, tek yazarkasa (ÖKC seri no %s), ayın her günü (dükkan her gün açık).", len(p.ZReports), p.OKC)
	w("4) %s", FileBank)
	w("   Sayfa : Banka hareketleri > \"Ekstre yükle\"")
	w("   İçerik: %d hareket, IBAN %s (Halkbank ekstre düzeni, hesap uydurma).", len(p.Bank), spacedIBAN(p.IBAN))
	w("   Hesap listede yoksa HAKAN \"Bu hesap listede yok\" der: \"Listeye ekle\" ile ekleyin.")
	w("")
	w("Masrafları ve Z raporlarını yükledikten sonra \"Bekliyor\" durumundakileri onaylayın;")
	w("Luca'ya onaylı kayıtlar gider.")
	w("")
	w("CARİLER (6)")
	w("-----------")
	for _, c := range p.Customers {
		w("  Müşteri    %s  VKN %s  (%s)", c.Name, c.VKN, profileName(c.EArsiv))
	}
	for _, c := range p.Suppliers {
		w("  Tedarikçi  %s  VKN %s  (%s)", c.Name, c.VKN, profileName(c.EArsiv))
	}
	w("")
	for _, sales := range []bool{true, false} {
		t := p.InvoiceSummary(sales)
		title := "SATIŞ FATURALARI"
		if !sales {
			title = "ALIŞ FATURALARI"
		}
		w("%s (%d adet)", title, t.Count)
		w(strings.Repeat("-", len([]rune(title))+10))
		w("  %-16s %-10s %-38s %5s %-10s %14s %12s %14s", "Fatura no", "Tarih", "Cari", "Kalem", "KDV %", "Matrah", "KDV", "Toplam")
		for _, inv := range p.Invoices {
			if inv.Sales != sales {
				continue
			}
			w("  %-16s %-10s %-38s %5d %-10s %14s %12s %14s", inv.Number, inv.Date.Format("02.01.2006"), cut(inv.Counter.Name, 38),
				len(inv.Lines), rateList(inv.Rates()), TL(inv.Base), TL(inv.VAT), TL(inv.Total))
			for _, l := range inv.Lines {
				w("      - %s: %d %s x %s TL = %s TL, KDV %%%d %s TL", l.Name, l.Qty, unitName(l.Unit), TL(l.Price), TL(l.Base), l.Rate, TL(l.VAT))
			}
		}
		for _, r := range t.ByRate {
			w("  KDV %%%-3d matrah %14s   KDV %12s", r.Rate, TL(r.Base), TL(r.VAT))
		}
		w("  TOPLAM     matrah %14s   KDV %12s   genel toplam %14s", TL(t.Base), TL(t.VAT), TL(t.Total))
		w("  Kalem sayısı %d. Luca fişinde matrah satırı: \"KDV oranına göre tek satır\" düzeninde %d,", t.Items, t.RateLines)
		w("  \"kalem kalem\" düzeninde %d (her faturada tek gelir/gider hesabı kullanıldıysa).", t.Items)
		w("")
	}
	e := p.ExpenseSummary()
	w("MASRAF FİŞLERİ (%d adet)", e.Count)
	w("------------------------")
	for _, x := range p.Expenses {
		w("  %s  %-32s fiş %s  %-26s %%%-2d KDV %10s  toplam %10s", x.Date.Format("02.01.2006"), cut(x.Vendor.Name, 32), x.No, cut(x.Desc, 26), x.Rate, TL(x.VAT), TL(x.Total))
	}
	for _, r := range e.ByRate {
		w("  KDV %%%-3d matrah %12s   KDV %10s", r.Rate, TL(r.Base), TL(r.VAT))
	}
	w("  TOPLAM     matrah %12s   KDV %10s   genel toplam %12s", TL(e.Base), TL(e.VAT), TL(e.Total))
	w("  Hepsi nakit ödendi: bankada görünmezler.")
	w("")
	z := p.ZSummary()
	w("Z RAPORLARI (%d adet, ÖKC %s, Z no %d - %d)", z.Count, p.OKC, p.ZReports[0].No, p.ZReports[len(p.ZReports)-1].No)
	w("-------------------------------------------")
	for _, r := range z.ByRate {
		w("  KDV %%%-3d matrah %14s   KDV %12s", r.Rate, TL(r.Base), TL(r.VAT))
	}
	w("  Nakit %s, kart %s, toplam KDV %s, genel toplam %s", TL(z.Cash), TL(z.Card), TL(z.VAT), TL(z.Total))
	w("  Pazar günleri %%10 satış yok. Luca'da her Z raporu bir fiş, oran başına bir satış (600) satırı:")
	w("  toplam %d satış satırı.", z.RateLines)
	w("")
	bt := p.BankSummary()
	w("BANKA EKSTRESİ (%d hareket)", bt.Count)
	w("--------------------------")
	w("  Devreden bakiye  : %s", TL(p.Opening))
	w("  Toplam giriş     : %s (%d hareket)", TL(bt.In), bt.InN)
	w("  Toplam çıkış     : %s (%d hareket)", TL(bt.Out), bt.OutN)
	w("  Dönem sonu bakiye: %s", TL(p.Closing))
	for _, k := range bt.ByKind {
		w("  %-46s %3d hareket %14s", kindLabel[k.Kind], k.Count, TL(k.Amount))
	}
	w("  Faturayla eşleşen hareketler (açıklamada cari adı, VKN ve fatura no var):")
	for _, l := range p.Bank {
		if l.Invoice == "" {
			continue
		}
		yon := "tahsilat"
		if l.Out {
			yon = "ödeme   "
		}
		w("    %s  %s  %-38s %s  %14s", l.Date.Format("02.01.2006"), yon, cut(l.Counter, 38), l.Invoice, TL(l.Amount))
	}
	w("  Her Z raporunun kart tutarı aynı gün \"POS GÜN SONU TAHSİLATI\" olarak bankaya girer.")
	w("")
	w("LUCA'DA NE GÖRMELİSİNİZ")
	w("-----------------------")
	w("- Cari kartlar: yukarıdaki 6 cari, VKN'leriyle.")
	si, al := p.InvoiceSummary(true), p.InvoiceSummary(false)
	w("- Satış faturaları: %d fiş, matrah %s, KDV %s, toplam %s.", si.Count, TL(si.Base), TL(si.VAT), TL(si.Total))
	w("- Alış faturaları : %d fiş, matrah %s, KDV %s, toplam %s.", al.Count, TL(al.Base), TL(al.VAT), TL(al.Total))
	w("  Tarihler fatura tarihleri; \"kalem kalem\" düzeninde miktarlar yukarıdaki listeyle aynı olmalı.")
	w("  Düzeni \"Fişler ve aktarım\" sayfasındaki \"Faturaları Luca'ya aktarma düzeni\" bölümünden seçin.")
	w("- Masraflar: %d fiş, KDV (191) toplamı %s, genel toplam %s.", e.Count, TL(e.VAT), TL(e.Total))
	w("- Z raporları: %d rapor (gün başına bir fiş), KDV (391) toplamı %s, genel toplam %s.", z.Count, TL(z.VAT), TL(z.Total))
	w("- Banka: %d hareket, giriş %s, çıkış %s, dönem sonu bakiye %s.", bt.Count, TL(bt.In), TL(bt.Out), TL(p.Closing))
	w("")
	w("Bu pakete bilerek konmayanlar: döviz, iade, tevkifat, istisna ve özel matrahlı faturalar")
	w("(fatura fişi bunları henüz kesmiyor). Hepsi TL ve düz satış/alış faturasıdır.")
	return b.String()
}

func profileName(earsiv bool) string {
	if earsiv {
		return "e-Arşiv"
	}
	return "e-Fatura"
}

func rateList(rates []int) string {
	parts := make([]string, len(rates))
	for i, r := range rates {
		parts[i] = fmt.Sprint(r)
	}
	return strings.Join(parts, "/")
}

func unitName(code string) string {
	switch code {
	case "KGM":
		return "kg"
	case "LTR":
		return "lt"
	case "BX":
		return "koli"
	}
	return "adet"
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
