// Package deneme builds the "deneme veri paketi" (issue #1160, #1145): one
// month of invented data for ONE test taxpayer, written as the files HAKAN's
// own importers take (UBL-TR e-invoices, the expense and Z report Excel
// templates, a bank statement in a supported layout) plus a README.txt that
// says where each file goes and what Luca must show afterwards.
//
// It touches no database or server: cmd/deneme-veri writes the files to a
// folder and the office uploads them through the normal panel.
//
// Every counterparty, VKN, IBAN, ÖKC serial and amount here is invented.
// VKNs are 9-digit prefixes 91000000x / 92000000x with the GİB check digit;
// the IBAN carries a 9999… account number. Only the taxpayer's own VKN and
// unvan come from the caller (flags), never from the code.
package deneme

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxid"
)

// Options select the taxpayer, month and seed.
type Options struct {
	// VKN and Unvan are the test taxpayer's own (the office opens the same
	// company in HAKAN and Luca).
	VKN   string
	Unvan string
	// Month is any day of the month to generate (only year and month count).
	Month time.Time
	// Seed makes the package reproducible: same options, same bytes.
	Seed int64
}

// File is one output file (Name may contain a "/" for a sub folder).
type File struct {
	Name string
	Data []byte
}

// Party is an invoice side or a receipt vendor.
type Party struct {
	Name       string
	VKN        string
	TaxOffice  string
	Street     string
	Building   string
	District   string
	City       string
	PostalZone string
	// EArsiv: the party is not an e-Fatura user, invoices to / from it are
	// e-Arşiv.
	EArsiv bool
	// Series is the 3-letter invoice number prefix of a supplier.
	Series string
}

// Line is one invoice line.
type Line struct {
	Name  string
	Unit  string // UN/ECE code: C62 adet, KGM kg, LTR litre, BX koli
	Qty   int
	Price decimal.Decimal
	Rate  int // KDV %
	Base  decimal.Decimal
	VAT   decimal.Decimal
}

// Invoice is one generated e-invoice.
type Invoice struct {
	FileName string
	Number   string
	UUID     string
	Date     time.Time
	Time     string
	Sales    bool
	Profile  string // TEMELFATURA | EARSIVFATURA
	Counter  Party
	Lines    []Line
	Base     decimal.Decimal
	VAT      decimal.Decimal
	Total    decimal.Decimal
}

// Rates returns the invoice's distinct VAT rates, ascending.
func (inv Invoice) Rates() []int {
	seen := map[int]bool{}
	var out []int
	for _, r := range []int{0, 1, 10, 20} {
		for _, l := range inv.Lines {
			if l.Rate == r && !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	return out
}

// Expense is one row of the expense template.
type Expense struct {
	Date     time.Time
	Vendor   Party
	No       string
	Desc     string
	Category string // posting.DefaultCategories code
	Rate     int
	Base     decimal.Decimal
	VAT      decimal.Decimal
	Total    decimal.Decimal
	Payment  string
	Plate    string
}

// ZReport is one day's Z report of the ÖKC.
type ZReport struct {
	Date     time.Time
	No       int
	Receipts int
	Base     map[int]decimal.Decimal // by VAT rate
	VAT      map[int]decimal.Decimal
	Cash     decimal.Decimal
	Card     decimal.Decimal
	Total    decimal.Decimal
}

// TaxTotal is the Z report's total VAT.
func (z ZReport) TaxTotal() decimal.Decimal {
	var t decimal.Decimal
	for _, v := range z.VAT {
		t = t.Add(v)
	}
	return t
}

// Bank movement kinds (README groups by them).
const (
	BankCollection = "tahsilat"
	BankPayment    = "odeme"
	BankPOS        = "pos"
	BankFee        = "masraf"
	BankTax        = "vergi"
)

// BankLine is one statement movement.
type BankLine struct {
	Date    time.Time
	Desc    string
	Out     bool
	Amount  decimal.Decimal
	Balance decimal.Decimal
	Ref     string
	Kind    string
	// Counter / Invoice: the cari and invoice number a transfer settles.
	Counter string
	Invoice string
}

// Package is the generated month.
type Package struct {
	Opt       Options
	Own       Party
	First     time.Time
	Last      time.Time
	Customers []Party
	Suppliers []Party
	Invoices  []Invoice
	Expenses  []Expense
	OKC       string
	ZReports  []ZReport
	IBAN      string
	Opening   decimal.Decimal
	Closing   decimal.Decimal
	Bank      []BankLine
	Files     []File
}

// Output file names.
const (
	FileInvoicesZip = "1-faturalar.zip"
	InvoiceDir      = "faturalar"
	FileExpenses    = "2-masraf-fisleri.xlsx"
	FileZReports    = "3-z-raporlari.xlsx"
	FileBank        = "4-banka-ekstresi.xlsx"
	FileReadme      = "README.txt"
)

// Generate builds the package for opt.
func Generate(opt Options) (*Package, error) {
	opt.VKN = strings.TrimSpace(opt.VKN)
	opt.Unvan = strings.Join(strings.Fields(opt.Unvan), " ")
	if !taxid.ValidVKN(opt.VKN) {
		return nil, errors.New("deneme: -vkn must be a valid 10-digit VKN")
	}
	if opt.Unvan == "" {
		return nil, errors.New("deneme: -unvan is required")
	}
	if opt.Month.IsZero() {
		return nil, errors.New("deneme: month is required")
	}
	first := time.Date(opt.Month.Year(), opt.Month.Month(), 1, 0, 0, 0, 0, time.UTC)
	p := &Package{
		Opt:   opt,
		First: first,
		Last:  first.AddDate(0, 1, -1),
		Own: Party{Name: opt.Unvan, VKN: opt.VKN, TaxOffice: "Merkez", Street: "Deneme Caddesi", Building: "1",
			District: "Merkez", City: "İstanbul", PostalZone: "34000"},
	}
	g := &gen{p: p, rng: rand.New(rand.NewPCG(uint64(opt.Seed), 0x1160_1145))} //nolint:gosec // test data, not security
	g.parties()
	g.invoices()
	g.expenses()
	g.zReports()
	g.bank()
	if err := g.files(); err != nil {
		return nil, err
	}
	return p, nil
}

type gen struct {
	p   *Package
	rng *rand.Rand
}

// between returns a random integer in [lo, hi].
func (g *gen) between(lo, hi int) int { return lo + g.rng.IntN(hi-lo+1) }

// money returns a random amount in [lo, hi] TL with kuruş.
func (g *gen) money(lo, hi int) decimal.Decimal {
	return decimal.New(int64(g.between(lo*100, hi*100)), -2)
}

// day returns the month's day d (clamped to the month).
func (g *gen) day(d int) time.Time {
	if d < 1 {
		d = 1
	}
	if last := g.p.Last.Day(); d > last {
		d = last
	}
	return g.p.First.AddDate(0, 0, d-1)
}

func (g *gen) uuid() string {
	var b [16]byte
	binary.BigEndian.PutUint64(b[:8], g.rng.Uint64())
	binary.BigEndian.PutUint64(b[8:], g.rng.Uint64())
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
}

// FakeVKN appends the GİB check digit to a 9-digit prefix.
func FakeVKN(prefix string) string {
	if len(prefix) != 9 {
		panic("deneme: VKN prefix must be 9 digits")
	}
	sum := 0
	for i := 0; i < 9; i++ {
		d := int(prefix[i] - '0')
		tmp := (d + 10 - (i + 1)) % 10
		if tmp == 9 {
			sum += tmp
			continue
		}
		sum += (tmp * (1 << (9 - i))) % 9
	}
	return prefix + strconv.Itoa((10-sum%10)%10)
}

// FakeIBAN builds a TR IBAN with valid check digits for a 5-digit bank code
// and a 16-digit account number.
func FakeIBAN(bank, account string) string {
	bban := bank + "0" + account
	// Move "TR00" to the end, letters as numbers (T=29, R=27), mod 97.
	rem := 0
	for _, r := range bban + "292700" {
		rem = (rem*10 + int(r-'0')) % 97
	}
	return fmt.Sprintf("TR%02d%s", 98-rem, bban)
}

func (g *gen) parties() {
	addr := func(name, prefix, office, district, city, zone string, earsiv bool, series string) Party {
		return Party{Name: name, VKN: FakeVKN(prefix), TaxOffice: office, Street: "Örnek Sokak", Building: fmt.Sprint(g.between(1, 90)),
			District: district, City: city, PostalZone: zone, EArsiv: earsiv, Series: series}
	}
	g.p.Customers = []Party{
		addr("Deneme Müşteri Gıda A.Ş.", "910000001", "Kozyatağı", "Ataşehir", "İstanbul", "34750", false, ""),
		addr("Örnek Market Zinciri Ltd. Şti.", "910000002", "Çankaya", "Çankaya", "Ankara", "06690", false, ""),
		addr("Deneme Otel İşletmeleri A.Ş.", "910000003", "Konak", "Konak", "İzmir", "35250", true, ""),
	}
	g.p.Suppliers = []Party{
		addr("Deneme Tedarik A.Ş.", "910000004", "Kadıköy", "Kadıköy", "İstanbul", "34710", false, "DTA"),
		addr("Örnek Ambalaj San. ve Tic. Ltd. Şti.", "910000005", "Nilüfer", "Nilüfer", "Bursa", "16110", false, "ORA"),
		addr("Deneme Toptan Ticaret Ltd. Şti.", "910000006", "Bornova", "Bornova", "İzmir", "35040", true, "DKO"),
	}
}

// product is a catalogue entry: price range in TL, quantity range.
type product struct {
	name           string
	unit           string
	rate           int
	pLo, pHi       int
	qLo, qHi, qStp int
}

var salesCatalog = []product{
	{"Pirinç Baldo", "KGM", 1, 48, 62, 50, 400, 25},
	{"Kırmızı Mercimek", "KGM", 1, 38, 52, 50, 300, 25},
	{"Un Tip 550 (50 kg çuval)", "C62", 1, 1150, 1450, 5, 40, 1},
	{"Pamuklu Havlu 50x90", "C62", 10, 85, 140, 10, 120, 5},
	{"Penye Tişört", "C62", 10, 120, 220, 10, 80, 5},
	{"Bulaşık Deterjanı 5 L", "C62", 20, 160, 240, 6, 60, 2},
	{"Peçete (koli)", "BX", 20, 280, 420, 2, 30, 1},
	{"Sıvı Sabun", "LTR", 20, 30, 55, 20, 200, 10},
}

var purchaseCatalog = []product{
	{"Pirinç Baldo", "KGM", 1, 38, 48, 100, 500, 25},
	{"Nohut", "KGM", 1, 40, 55, 50, 300, 25},
	{"Pamuklu Havlu 50x90", "C62", 10, 60, 90, 20, 150, 10},
	{"Ofis Kağıdı A4 (koli)", "BX", 20, 600, 850, 2, 20, 1},
	{"Koli Bandı", "C62", 20, 25, 45, 12, 120, 12},
	{"Streç Film 50 cm", "C62", 20, 140, 210, 4, 40, 2},
	{"Sıvı Sabun", "LTR", 20, 22, 38, 20, 200, 10},
}

func (g *gen) pick(cat []product, rate int) product {
	var c []product
	for _, p := range cat {
		if p.rate == rate {
			c = append(c, p)
		}
	}
	return c[g.rng.IntN(len(c))]
}

func (g *gen) line(p product) Line {
	steps := (p.qHi - p.qLo) / p.qStp
	qty := p.qLo + g.rng.IntN(steps+1)*p.qStp
	price := g.money(p.pLo, p.pHi)
	base := price.Mul(decimal.NewFromInt(int64(qty))).Round(2)
	return Line{Name: p.name, Unit: p.unit, Qty: qty, Price: price, Rate: p.rate, Base: base, VAT: vatOf(base, p.rate)}
}

func vatOf(base decimal.Decimal, rate int) decimal.Decimal {
	return base.Mul(decimal.NewFromInt(int64(rate))).Div(decimal.NewFromInt(100)).Round(2)
}

// rateSets: which VAT rates each invoice carries, in order. Several invoices
// mix 1 / 10 / 20 % (and repeat a rate on two items) so the two Luca line
// modes (KDV oranına göre tek satır / kalem kalem) give different line counts.
var rateSets = [][]int{
	{1, 10, 20},
	{20, 20},
	{1, 1, 20},
	{10},
	{1, 10, 20, 20},
	{20},
	{1, 10},
	{10, 20, 20},
}

func (g *gen) invoices() {
	year := g.p.First.Year()
	salesFor := []int{0, 1, 2, 0, 1, 2, 0, 2}     // customer index per sales invoice
	purchaseFrom := []int{0, 1, 2, 0, 1, 0, 2, 1} // supplier index per purchase
	var efSeq, eaSeq int
	supSeq := map[string]int{}
	for i := 0; i < 8; i++ {
		for _, sales := range []bool{true, false} {
			inv := Invoice{Sales: sales, UUID: g.uuid(), Time: fmt.Sprintf("%02d:%02d:00", g.between(9, 17), g.between(0, 59))}
			if sales {
				inv.Date = g.day(1 + i*3 + g.between(0, 2))
				inv.Counter = g.p.Customers[salesFor[i]]
				if inv.Counter.EArsiv {
					eaSeq++
					inv.Profile, inv.Number = "EARSIVFATURA", fmt.Sprintf("DNA%d%09d", year, eaSeq)
				} else {
					efSeq++
					inv.Profile, inv.Number = "TEMELFATURA", fmt.Sprintf("DNM%d%09d", year, efSeq)
				}
			} else {
				inv.Date = g.day(1 + i*3 + g.between(0, 2))
				inv.Counter = g.p.Suppliers[purchaseFrom[i]]
				s := inv.Counter.Series
				if supSeq[s] == 0 {
					supSeq[s] = g.between(100, 900)
				}
				supSeq[s]++
				inv.Number = fmt.Sprintf("%s%d%09d", s, year, supSeq[s])
				inv.Profile = "TEMELFATURA"
				if inv.Counter.EArsiv {
					inv.Profile = "EARSIVFATURA"
				}
			}
			cat := purchaseCatalog
			set := rateSets[(i+4)%len(rateSets)]
			if sales {
				cat, set = salesCatalog, rateSets[i]
			}
			used := map[string]bool{}
			for _, r := range set {
				var l Line
				for try := 0; try < 10; try++ {
					l = g.line(g.pick(cat, r))
					if !used[l.Name] {
						break
					}
				}
				used[l.Name] = true
				inv.Lines = append(inv.Lines, l)
				inv.Base = inv.Base.Add(l.Base)
				inv.VAT = inv.VAT.Add(l.VAT)
			}
			inv.Total = inv.Base.Add(inv.VAT)
			dir := "alis"
			if sales {
				dir = "satis"
			}
			inv.FileName = fmt.Sprintf("%s-%s.xml", dir, inv.Number)
			g.p.Invoices = append(g.p.Invoices, inv)
		}
	}
}

func (g *gen) expenses() {
	fuel := Party{Name: "Deneme Akaryakıt Ltd. Şti.", VKN: FakeVKN("920000001")}
	stat := Party{Name: "Örnek Kırtasiye Evi Ltd. Şti.", VKN: FakeVKN("920000002")}
	food := Party{Name: "Deneme Lokanta Ltd. Şti.", VKN: FakeVKN("920000003")}
	bakery := Party{Name: "Örnek Fırın Gıda Ltd. Şti.", VKN: FakeVKN("920000004")}
	rows := []struct {
		v              Party
		desc, cat      string
		rate, lo, hi   int
		payment, plate string
	}{
		{fuel, "Motorin", "akaryakit", 20, 1200, 2800, "Nakit", "34 DNM 034"},
		{stat, "Toner ve kırtasiye", "kirtasiye", 20, 400, 1500, "Nakit", ""},
		{food, "Personel yemeği", "yemek", 10, 600, 2200, "Nakit", ""},
		{fuel, "Motorin", "akaryakit", 20, 1200, 2800, "Nakit", "34 DNM 034"},
		{bakery, "Ofis için ekmek ve simit", "yemek", 1, 150, 450, "Nakit", ""},
		{stat, "Dosya, klasör, kalem", "kirtasiye", 20, 300, 900, "Nakit", ""},
		{food, "Müşteri öğle yemeği", "yemek", 10, 800, 2500, "Nakit", ""},
		{fuel, "Kurşunsuz benzin 95", "akaryakit", 20, 900, 2200, "Nakit", "34 DNM 034"},
		{stat, "Fotokopi kâğıdı", "kirtasiye", 20, 350, 1100, "Nakit", ""},
		{food, "Personel yemeği", "yemek", 10, 600, 2200, "Nakit", ""},
	}
	for i, r := range rows {
		base := g.money(r.lo, r.hi)
		vat := vatOf(base, r.rate)
		g.p.Expenses = append(g.p.Expenses, Expense{
			Date: g.day(2 + i*3 + g.between(0, 1)), Vendor: r.v, No: fmt.Sprintf("%04d", g.between(100, 9999)),
			Desc: r.desc, Category: r.cat, Rate: r.rate, Base: base, VAT: vat, Total: base.Add(vat), Payment: r.payment, Plate: r.plate,
		})
	}
}

// ZRateOrder are the Z report rates written (sheet.ZRates minus 0).
var ZRateOrder = []int{1, 10, 20}

func (g *gen) zReports() {
	g.p.OKC = "DNM0001160"
	no := g.between(1000, 1500)
	for d := g.p.First; !d.After(g.p.Last); d = d.AddDate(0, 0, 1) {
		// The shop is open every day: a day without a report is a Z_DAY_GAP
		// finding (receipts posting.MaxGapDays = 1), so there is one each day.
		no++
		z := ZReport{Date: d, No: no, Receipts: g.between(40, 140), Base: map[int]decimal.Decimal{}, VAT: map[int]decimal.Decimal{}}
		ranges := map[int][2]int{1: {1500, 6000}, 10: {300, 2500}, 20: {1200, 5000}}
		for _, r := range ZRateOrder {
			if r == 10 && d.Weekday() == time.Sunday {
				continue // no 10 % sales on Sundays: a rate column left empty
			}
			b := g.money(ranges[r][0], ranges[r][1])
			z.Base[r], z.VAT[r] = b, vatOf(b, r)
			z.Total = z.Total.Add(b).Add(z.VAT[r])
		}
		share := decimal.New(int64(g.between(50, 75)), -2)
		z.Card = z.Total.Mul(share).Round(2)
		z.Cash = z.Total.Sub(z.Card)
		g.p.ZReports = append(g.p.ZReports, z)
	}
}

func (g *gen) bank() {
	p := g.p
	p.IBAN = FakeIBAN("00012", "9999000011601145")
	p.Opening = decimal.NewFromInt(int64(g.between(250, 400)) * 1000)
	ref := g.between(100000, 400000)
	add := func(l BankLine) {
		ref += g.between(1, 40)
		l.Ref = fmt.Sprintf("DNM%07d", ref)
		p.Bank = append(p.Bank, l)
	}
	fee := decimal.RequireFromString("12.50")
	bsmv := func(x decimal.Decimal) decimal.Decimal { return x.Mul(decimal.RequireFromString("0.05")).Round(2) }
	var sales, purchases []Invoice
	for _, inv := range p.Invoices {
		if inv.Sales {
			sales = append(sales, inv)
		} else {
			purchases = append(purchases, inv)
		}
	}
	// Collections: five sales invoices are paid in full a few days later.
	for _, i := range []int{0, 1, 3, 4, 6} {
		inv := sales[i]
		d := g.after(inv.Date, 2, 8)
		add(BankLine{Date: d, Amount: inv.Total, Kind: BankCollection, Counter: inv.Counter.Name, Invoice: inv.Number,
			Desc: fmt.Sprintf("FAST GELEN GÖNDEREN: %s VKN: %s FATURA %s", upper(inv.Counter.Name), inv.Counter.VKN, inv.Number)})
	}
	// Payments: five purchase invoices are paid in full, each EFT with its fee.
	for _, i := range []int{0, 1, 2, 4, 5} {
		inv := purchases[i]
		d := g.after(inv.Date, 3, 10)
		add(BankLine{Date: d, Out: true, Amount: inv.Total, Kind: BankPayment, Counter: inv.Counter.Name, Invoice: inv.Number,
			Desc: fmt.Sprintf("EFT GİDEN ALICI: %s VKN: %s FATURA %s", upper(inv.Counter.Name), inv.Counter.VKN, inv.Number)})
		add(BankLine{Date: d, Out: true, Amount: fee, Kind: BankFee, Desc: "EFT ÜCRETİ " + inv.Number})
		add(BankLine{Date: d, Out: true, Amount: bsmv(fee), Kind: BankFee, Desc: "EFT ÜCRETİ BSMV " + inv.Number})
	}
	// POS: each day's card total of the Z report is credited the same day.
	var card decimal.Decimal
	for _, z := range p.ZReports {
		card = card.Add(z.Card)
		add(BankLine{Date: z.Date, Amount: z.Card, Kind: BankPOS,
			Desc: fmt.Sprintf("POS GÜN SONU TAHSİLATI ÖKC %s Z NO %d %s", p.OKC, z.No, z.Date.Format("02.01.2006"))})
	}
	month := trMonths[p.First.Month()-1] + " " + fmt.Sprint(p.First.Year())
	commission := card.Mul(decimal.RequireFromString("0.0175")).Round(2)
	add(BankLine{Date: p.Last, Out: true, Amount: commission, Kind: BankFee, Desc: "POS KOMİSYONU " + upper(month)})
	opFee := decimal.RequireFromString("150.00")
	add(BankLine{Date: p.Last, Out: true, Amount: opFee, Kind: BankFee, Desc: "HESAP İŞLETİM ÜCRETİ " + upper(month)})
	add(BankLine{Date: p.Last, Out: true, Amount: bsmv(opFee), Kind: BankFee, Desc: "HESAP İŞLETİM ÜCRETİ BSMV " + upper(month)})
	// Taxes of the previous month, paid on the 26th.
	prev := p.First.AddDate(0, -1, 0).Format("2006/01")
	taxDay := g.day(26)
	add(BankLine{Date: taxDay, Out: true, Amount: g.money(8000, 25000), Kind: BankTax, Desc: "VERGİ ÖDEMESİ KDV " + prev})
	add(BankLine{Date: taxDay, Out: true, Amount: g.money(3000, 9000), Kind: BankTax, Desc: "VERGİ ÖDEMESİ MUHTASAR VE PRİM HİZMET " + prev})
	add(BankLine{Date: taxDay, Out: true, Amount: g.money(6000, 15000), Kind: BankTax, Desc: "SGK PRİM ÖDEMESİ " + prev})

	// Oldest first; the generation order breaks ties.
	slices.SortStableFunc(p.Bank, func(a, b BankLine) int { return a.Date.Compare(b.Date) })
	bal := p.Opening
	for i := range p.Bank {
		if p.Bank[i].Out {
			bal = bal.Sub(p.Bank[i].Amount)
		} else {
			bal = bal.Add(p.Bank[i].Amount)
		}
		p.Bank[i].Balance = bal
	}
	p.Closing = bal
}

// after returns d plus lo..hi days, kept inside the month.
func (g *gen) after(d time.Time, lo, hi int) time.Time {
	out := d.AddDate(0, 0, g.between(lo, hi))
	if out.After(g.p.Last) {
		return g.p.Last
	}
	return out
}

var trMonths = []string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}

// upper is Turkish upper case (i → İ).
func upper(s string) string {
	return strings.ToUpper(strings.NewReplacer("i", "İ", "ı", "I").Replace(s))
}
