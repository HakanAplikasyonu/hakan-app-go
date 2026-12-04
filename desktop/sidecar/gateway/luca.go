package gateway

// Luca'nın okuma işlemleri. Adresler, alan adları ve yanıt biçimleri gerçek
// Luca'da doğrulandı (docs/luca/README.md).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	typeJSON = "application/json"
	typeForm = "application/x-www-form-urlencoded; charset=UTF-8"
	// lucaDate Luca'nın tarih biçimi.
	lucaDate = "02/01/2006"
	// IdentityPath seçili şirketi, dönemi ve vergi numarasını yazan sayfa.
	IdentityPath = "musteriBilgileri.do"
	// voucherPages fiş listesinde en çok sayfa (sonsuz döngü koruması).
	voucherPages = 2000
)

// Client Luca oturumu üzerinde adlı işlemler. Aynı anda tek iş yapar: Luca'da
// bir oturumun tek etkin şirketi vardır.
type Client struct {
	Page Page
	// Wait rapor yoklama aralığı, ReportTimeout raporun üst süresi.
	Wait          time.Duration
	ReportTimeout time.Duration

	mu sync.Mutex
}

// Period bir şirketin Luca'daki dönemi.
type Period struct {
	ID    string `json:"id"`
	Start string `json:"start"`
	End   string `json:"end"`
	// Ledger: bilanco | isletme
	Ledger string `json:"ledger,omitempty"`
}

// Company Luca hesabının görebildiği şirket.
type Company struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Periods []Period `json:"periods"`
}

// Active Luca'nın sunucusunda şu an seçili şirket ve dönem.
type Active struct {
	CompanyID   string `json:"company_id"`
	PeriodID    string `json:"period_id"`
	CompanyName string `json:"company_name"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Ledger      string `json:"ledger,omitempty"`
	VKN         string `json:"vkn,omitempty"`
	TCKN        string `json:"tckn,omitempty"`
}

// Account hesap planındaki hesap.
type Account struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	VKN        string `json:"vkn,omitempty"`
	TCKN       string `json:"tckn,omitempty"`
	TaxOffice  string `json:"tax_office,omitempty"`
	VATAccount string `json:"vat_account,omitempty"`
	VATRate    string `json:"vat_rate,omitempty"`
	// Leaf altında hesap yok: fiş satırı yalnız böyle bir hesaba yazılır.
	Leaf bool `json:"leaf"`
}

// BalanceRow mizan satırı. Tutarlar Luca'nın yazdığı ondalık değerdir.
type BalanceRow struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Debit         string `json:"debit"`
	Credit        string `json:"credit"`
	DebitBalance  string `json:"debit_balance"`
	CreditBalance string `json:"credit_balance"`
}

// Voucher fiş başlığı.
type Voucher struct {
	ID          string `json:"id"`
	No          string `json:"no"`
	Date        string `json:"date"`
	Type        string `json:"type"`
	Category    string `json:"category,omitempty"`
	Code        string `json:"code,omitempty"`
	Description string `json:"description,omitempty"`
	Balanced    bool   `json:"balanced"`
	Active      bool   `json:"active"`
}

// VoucherDetail fişin başlığı ve satırları, Luca'nın verdiği alanlarla.
type VoucherDetail struct {
	Header map[string]any   `json:"header"`
	Lines  []map[string]any `json:"lines"`
}

func (c *Client) wait() time.Duration {
	if c.Wait > 0 {
		return c.Wait
	}
	return time.Second
}

func (c *Client) reportTimeout() time.Duration {
	if c.ReportTimeout > 0 {
		return c.ReportTimeout
	}
	return 5 * time.Minute
}

// fetch isteği gönderir, HTTP hatasını ve Luca'nın "olmaz" sayfalarını ayırır.
func (c *Client) fetch(ctx context.Context, r Request) (Response, error) {
	res, err := c.Page.Fetch(ctx, r)
	if err != nil {
		return res, err
	}
	if res.Status != http.StatusOK {
		return res, fail(CodeUnexpected, "%s: HTTP %d", pathOnly(r.Path), res.Status)
	}
	if SessionEnded(res) {
		return res, fail(CodeLoginRequired, "")
	}
	return res, nil
}

// begin aynı anda tek işlem.
func (c *Client) begin(ctx context.Context) (func(), error) {
	c.mu.Lock()
	done, err := c.Page.Begin(ctx)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	return func() { done(); c.mu.Unlock() }, nil
}

func pathOnly(p string) string {
	p, _, _ = strings.Cut(p, "?")
	return p
}

// getHTML sayfayı metin olarak alır.
func (c *Client) html(ctx context.Context, r Request) (string, error) {
	res, err := c.fetch(ctx, r)
	if err != nil {
		return "", err
	}
	s, err := decodeText(res)
	if err != nil {
		return "", err
	}
	return s, screenProblem(s)
}

func decodeText(r Response) (string, error) {
	rd, err := charset.NewReader(strings.NewReader(string(r.Body)), r.ContentType)
	if err != nil {
		return "", fail(CodeUnexpected, "karakter kümesi")
	}
	var b strings.Builder
	if _, err := copyTo(&b, rd); err != nil {
		return "", fail(CodeUnexpected, "karakter kümesi")
	}
	return b.String(), nil
}

// jsonCall JSON servisini çağırır. Luca hatayı da 200 ile döner:
// {"error":"…"} ya da {"warning":"…"}.
func (c *Client) jsonCall(ctx context.Context, r Request, out any) error {
	res, err := c.fetch(ctx, r)
	if err != nil {
		return err
	}
	text, err := decodeText(res)
	if err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<") || text == "" {
		if err := screenProblem(text); err != nil {
			return err
		}
		return fail(CodeUnexpected, "%s", pathOnly(r.Path))
	}
	if strings.HasPrefix(text, "{") {
		var m struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal([]byte(text), &m) == nil && len(m.Error) > 0 {
			var msg string
			if json.Unmarshal(m.Error, &msg) == nil && strings.TrimSpace(msg) != "" {
				return fail(CodeRejected, "%s", clip(pageText(msg), 300))
			}
		}
	}
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if err := d.Decode(out); err != nil {
		return fail(CodeUnexpected, "%s: yanıt çözülemedi", pathOnly(r.Path))
	}
	return nil
}

func (c *Client) postJSON(ctx context.Context, path string, in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return c.jsonCall(ctx, Request{Method: http.MethodPost, Path: path, ContentType: typeJSON, Body: string(b)}, out)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// --- Şirket ve dönem --------------------------------------------------------

func ledgerOf(class string) string {
	switch strings.TrimSpace(class) {
	case "1":
		return "bilanco"
	case "2":
		return "isletme"
	}
	return ""
}

// Companies hesabın görebildiği bütün şirketler ve dönemleri.
func (c *Client) Companies(ctx context.Context) ([]Company, error) {
	done, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return c.companies(ctx)
}

func (c *Client) companies(ctx context.Context) ([]Company, error) {
	rows, err := c.Page.Firms(ctx)
	if err != nil {
		return nil, err
	}
	return parseFirms(rows)
}

// parseFirms üst çerçevedeki satırlar: 0 şirket no, 1 ad; 5'ten başlayarak
// dörtlü gruplar (dönem no, başlangıç, bitiş, sınıf).
func parseFirms(rows [][]string) ([]Company, error) {
	var out []Company
	for _, r := range rows {
		if len(r) < 2 || !isID(r[0]) {
			continue // boş seçenek
		}
		co := Company{ID: r[0], Name: strings.TrimSpace(r[1]), Periods: []Period{}}
		for i := 5; i+2 < len(r); i += 4 {
			if !isID(r[i]) {
				return nil, fail(CodeUnexpected, "dönem listesi")
			}
			start, err1 := isoDate(r[i+1])
			end, err2 := isoDate(r[i+2])
			if err1 != nil || err2 != nil {
				return nil, fail(CodeUnexpected, "dönem listesi")
			}
			p := Period{ID: r[i], Start: start, End: end}
			if i+3 < len(r) {
				p.Ledger = ledgerOf(r[i+3])
			}
			co.Periods = append(co.Periods, p)
		}
		out = append(out, co)
	}
	if len(out) == 0 {
		return nil, fail(CodeUnexpected, "şirket listesi")
	}
	return out, nil
}

// isID Luca numarası: yalnız rakam, sıfır değil.
func isID(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return err == nil && n > 0
}

func isoDate(s string) (string, error) {
	t, err := time.Parse(lucaDate, strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	return t.Format(time.DateOnly), nil
}

var (
	sessionRe  = regexp.MustCompile(`__SESSION\s*=\s*(\{[^}]*\})`)
	identityRe = regexp.MustCompile(`(?i)Şu\s*an (.+?) şirketinin (\d{2}/\d{2}/\d{4})\s*-\s*(\d{2}/\d{2}/\d{4}) döneminde çalışıyorsunuz`)
	vknRe      = regexp.MustCompile(`(?i)Vergi No\s*:?\s*(\d{10,11})(?:\D|$)`)
	tcknRe     = regexp.MustCompile(`(?i)Kimlik No\s*:?\s*(\d{11})(?:\D|$)`)
)

// Active seçili şirketi Luca'nın sunucusundan okur (ekrandaki kutudan değil).
func (c *Client) Active(ctx context.Context) (Active, error) {
	done, err := c.begin(ctx)
	if err != nil {
		return Active{}, err
	}
	defer done()
	return c.active(ctx)
}

func (c *Client) active(ctx context.Context) (Active, error) {
	res, err := c.fetch(ctx, Request{Method: http.MethodGet, Path: IdentityPath})
	if err != nil {
		return Active{}, err
	}
	return ParseIdentity(res)
}

// ParseIdentity IdentityPath yanıtından seçili şirketi ve dönemi okur.
func ParseIdentity(res Response) (Active, error) {
	page, err := decodeText(res)
	if err != nil {
		return Active{}, err
	}
	if err := screenProblem(page); err != nil {
		return Active{}, err
	}
	m := sessionRe.FindStringSubmatch(page)
	if m == nil {
		return Active{}, fail(CodeLoginRequired, "")
	}
	var s struct {
		Company string `json:"SIRKET_ID"`
		Period  string `json:"DONEM_ID"`
		Start   string `json:"DONEM_BAS"`
		End     string `json:"DONEM_BIT"`
		Class   string `json:"SINIF"`
	}
	if err := json.Unmarshal([]byte(m[1]), &s); err != nil || !isID(s.Company) || !isID(s.Period) {
		return Active{}, fail(CodeUnexpected, "oturum bilgisi")
	}
	a := Active{CompanyID: s.Company, PeriodID: s.Period, Ledger: ledgerOf(s.Class)}
	if a.Start, err = isoDate(s.Start); err != nil {
		return Active{}, fail(CodeUnexpected, "oturum dönemi")
	}
	if a.End, err = isoDate(s.End); err != nil {
		return Active{}, fail(CodeUnexpected, "oturum dönemi")
	}
	text := pageText(page)
	if loc := identityRe.FindStringSubmatchIndex(text); loc != nil {
		a.CompanyName = strings.TrimSpace(text[loc[2]:loc[3]])
		rest := clip(text[loc[1]:], 200)
		if v := vknRe.FindStringSubmatch(rest); v != nil {
			a.VKN = v[1]
		}
		if v := tcknRe.FindStringSubmatch(rest); v != nil {
			a.TCKN = v[1]
		}
	}
	return a, nil
}

// Target işlemin yapılacağı şirket ve dönem. TaxID verilirse seçili şirketin
// vergi ya da T.C. kimlik numarası onunla aynı olmak zorundadır.
type Target struct {
	CompanyID string `json:"company_id"`
	PeriodID  string `json:"period_id"`
	TaxID     string `json:"tax_id,omitempty"`
}

func (t Target) check() error {
	if !isID(t.CompanyID) || !isID(t.PeriodID) {
		return fail(CodeInvalidParams, "company_id, period_id")
	}
	if t.TaxID != "" && (len(t.TaxID) != 10 && len(t.TaxID) != 11 || !isID(strings.TrimLeft(t.TaxID, "0"))) {
		return fail(CodeInvalidParams, "tax_id")
	}
	return nil
}

func (a Active) job(t Target) error {
	if a.CompanyID != t.CompanyID || a.PeriodID != t.PeriodID {
		return fail(CodeCompanyMismatch, "")
	}
	if t.TaxID != "" && t.TaxID != a.VKN && t.TaxID != a.TCKN {
		return fail(CodeCompanyMismatch, "vergi no")
	}
	return nil
}

// with işi doğru şirkette yapar: gerekiyorsa geçer, sonra Luca'nın
// sunucusundan doğrular; iş bitince şirket hâlâ aynı mı diye yeniden bakar.
// Kullanıcı bu arada Luca'da şirket değiştirdiyse okunan veri kullanılmaz.
func (c *Client) with(ctx context.Context, t Target, fn func(Active) error) error {
	if err := t.check(); err != nil {
		return err
	}
	done, err := c.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	a, err := c.active(ctx)
	if err != nil {
		return err
	}
	if a.CompanyID != t.CompanyID || a.PeriodID != t.PeriodID {
		if err := c.known(ctx, t); err != nil {
			return err
		}
		if err := c.Page.Switch(ctx, t.CompanyID, t.PeriodID); err != nil {
			return err
		}
		if a, err = c.active(ctx); err != nil {
			return err
		}
	}
	if err := a.job(t); err != nil {
		return err
	}
	if err := fn(a); err != nil {
		return err
	}
	if a, err = c.active(ctx); err != nil {
		return err
	}
	return a.job(t)
}

func (c *Client) known(ctx context.Context, t Target) error {
	all, err := c.companies(ctx)
	if err != nil {
		return err
	}
	for _, co := range all {
		if co.ID != t.CompanyID {
			continue
		}
		for _, p := range co.Periods {
			if p.ID == t.PeriodID {
				return nil
			}
		}
		return fail(CodePeriodNotFound, "")
	}
	return fail(CodeCompanyNotFound, "")
}

// Range isteğe bağlı tarih aralığı (YYYY-MM-DD); boşsa dönemin tamamı.
type Range struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// in aralığı dönemle sınırlar ve Luca biçimine çevirir.
func (r Range) in(a Active) (from, to string, err error) {
	if r.From == "" {
		r.From = a.Start
	}
	if r.To == "" {
		r.To = a.End
	}
	f, err1 := time.Parse(time.DateOnly, r.From)
	t, err2 := time.Parse(time.DateOnly, r.To)
	if err1 != nil || err2 != nil || t.Before(f) || r.From < a.Start || r.To > a.End {
		return "", "", fail(CodeInvalidParams, "from, to")
	}
	return f.Format(lucaDate), t.Format(lucaDate), nil
}

// --- Raporlar ----------------------------------------------------------------

// report Luca'nın raporunu düz Excel listesi olarak alır: istek, yoklama,
// indirme. Ekran açılmaz.
func (c *Client) report(ctx context.Context, a Active, kind string, form map[string]any) ([][]string, error) {
	var period map[string]any
	if err := c.postJSON(ctx, "genel/donem_getir.jq", map[string]string{"donem_id": a.PeriodID, "sirket_id": a.CompanyID}, &period); err != nil {
		return nil, err
	}
	if fmt.Sprint(period["sirket_id"]) != a.CompanyID || fmt.Sprint(period["donem_id"]) != a.PeriodID {
		return nil, fail(CodeCompanyMismatch, "rapor dönemi")
	}
	period["donem"] = fmt.Sprint(period["donem"])
	f := map[string]any{
		"donem_id": a.PeriodID, "sirket_id": a.CompanyID, "tur": kind, "report_type": "LIST", "dil": "tr",
		"doviz": []string{"tl"}, "doviz_multiple": "tl", "sistem_doviz_sembol": "TL", "email_hesap": nil,
		"alanlar": "1", "font": "Times New Roman", "tarih_yazdir": "H", "sayfa_numarasi_yazdir": "H", "alt_bilgi_yazdir": "H",
	}
	for k, v := range form {
		f[k] = v
	}
	pj, err := json.Marshal(period)
	if err != nil {
		return nil, err
	}
	fj, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	var started struct {
		Success string `json:"success"`
	}
	if err := c.postJSON(ctx, "jasper.jq?rapor_tur="+url.QueryEscape(kind),
		map[string]string{"donem": string(pj), "form": string(fj), "donem_id": a.PeriodID}, &started); err != nil {
		return nil, err
	}
	if started.Success == "" {
		return nil, fail(CodeReportFailed, "%s", kind)
	}
	if err := c.waitReport(ctx, a, kind); err != nil {
		return nil, err
	}
	q := url.Values{"donem_id": {a.PeriodID}, "raporTur": {kind}, "filename": {"hakan"}}
	res, err := c.fetch(ctx, Request{Method: http.MethodPost, Path: "genel/rapor_indir.jq", ContentType: typeForm, Body: q.Encode()})
	if err != nil {
		return nil, err
	}
	rows, err := readXLSX(res.Body)
	if err != nil {
		return nil, fail(CodeReportFailed, "%s: dosya okunamadı", kind)
	}
	return rows, nil
}

// Rapor durumları (genel/rapor_takip.jq).
const (
	reportWorking = 100
	reportReady   = 150
)

func (c *Client) waitReport(ctx context.Context, a Active, kind string) error {
	deadline := time.Now().Add(c.reportTimeout())
	for {
		var st struct {
			State  json.Number `json:"durum"`
			Detail string      `json:"durumAciklama"`
		}
		if err := c.postJSON(ctx, "genel/rapor_takip.jq",
			map[string]any{"donem_id": a.PeriodID, "params": map[string]string{"raporTur": kind}}, &st); err != nil {
			return err
		}
		n, err := st.State.Int64()
		switch {
		case err == nil && n == reportReady:
			return nil
		case err != nil || n > reportReady || n < 0:
			return fail(CodeReportFailed, "%s: durum %s", kind, st.State)
		}
		if time.Now().After(deadline) {
			return fail(CodeReportTimeout, "%s", kind)
		}
		if err := sleep(ctx, c.wait()); err != nil {
			return err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// table başlık satırını bulur; sonraki satırları sütun adına göre verir.
func table(rows [][]string, want ...string) ([]map[string]string, error) {
	for i, r := range rows {
		idx := map[string]int{}
		for j, cell := range r {
			if k := strings.TrimSpace(cell); k != "" {
				if _, dup := idx[k]; !dup {
					idx[k] = j
				}
			}
		}
		ok := true
		for _, w := range want {
			if _, has := idx[w]; !has {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		var out []map[string]string
		for _, d := range rows[i+1:] {
			m := map[string]string{}
			for k, j := range idx {
				if j < len(d) {
					m[k] = strings.TrimSpace(d[j])
				}
			}
			out = append(out, m)
		}
		return out, nil
	}
	return nil, fail(CodeUnexpected, "rapor başlığı: %s", strings.Join(want, ", "))
}

// Accounts hesap planının tamamı: ad ve tür hesap planı raporundan, vergi
// numaraları cari raporundan.
func (c *Client) Accounts(ctx context.Context, t Target) ([]Account, error) {
	var out []Account
	err := c.with(ctx, t, func(a Active) error {
		rows, err := c.report(ctx, a, "hesap_plani_listesi", map[string]any{"hesap_tipi": nil})
		if err != nil {
			return err
		}
		plan, err := table(rows, "HESAP KODU", "HESAP ADI", "HESAP TİPİ")
		if err != nil {
			return err
		}
		at := map[string]int{}
		classes := map[byte]bool{}
		for _, m := range plan {
			code := m["HESAP KODU"]
			if !isAccount(code) {
				continue
			}
			at[code] = len(out)
			classes[code[0]] = true
			out = append(out, Account{Code: code, Name: m["HESAP ADI"], Leaf: m["HESAP TİPİ"] == "Alt"})
		}
		// Luca'nın saydığı hesapla karşılaştırılır: eksik liste tam sanılmasın.
		var total struct {
			Total int `json:"totalRecords"`
		}
		if err := c.postJSON(ctx, "muhasebe/hesap_plani_listesi.jq", map[string]string{"donem_id": a.PeriodID}, &total); err != nil {
			return err
		}
		if len(at) != total.Total || len(at) != len(out) {
			return fail(CodeIncomplete, "%d / %d hesap", len(at), total.Total)
		}
		// Cari raporu hesap sınıfı başına alınır (boş seçim boş liste döner).
		for class := byte('1'); class <= '9'; class++ {
			if !classes[class] {
				continue
			}
			rows, err := c.report(ctx, a, "cari_hesap_plani_listesi", map[string]any{"HKTEKSECILI": string(class)})
			if err != nil {
				return err
			}
			items, err := table(rows, "HESAP KODU", "VERGİ NO", "T.C KİMLİK NUMARASI")
			if err != nil {
				return err
			}
			for _, m := range items {
				code := m["HESAP KODU"]
				if !isAccount(code) {
					continue
				}
				i, ok := at[code]
				if !ok || code[0] != class {
					return fail(CodeUnexpected, "cari raporu başka sınıfın")
				}
				x := &out[i]
				x.VKN, x.TCKN, x.TaxOffice = m["VERGİ NO"], m["T.C KİMLİK NUMARASI"], m["VERGİ DAİRESİ"]
				x.VATAccount, x.VATRate = m["KDV HESAP KODU"], m["KDV ORANI"]
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// isAccount hesap kodu mu (başlık ve toplam satırı değil).
func isAccount(code string) bool { return code != "" && code[0] >= '1' && code[0] <= '9' }

// TrialBalance mizan (sıfır bakiyeli hesaplar dahil değil).
func (c *Client) TrialBalance(ctx context.Context, t Target, r Range) ([]BalanceRow, error) {
	var out []BalanceRow
	err := c.with(ctx, t, func(a Active) error {
		from, to, err := r.in(a)
		if err != nil {
			return err
		}
		rows, err := c.report(ctx, a, "mizan", map[string]any{
			"yil": a.Start[:4], "ay": "", "tarih_ilk": from, "tarih_son": to, "kurTarihYeni": "",
			"hesap_bas": "", "hesap_bit": "", "hesap_boyu_bas": "", "hesap_boyu_bit": "",
			"hesap_tipi": nil, "fis_tipi": nil, "fis_kodu": nil, "hesap_plani_dovizi_goster": "0",
			"bakiye_goster": "1", "bakiye_tipi": "1", "genel_toplam_goster": "0",
			"kurKodYeni": "0", "kurTypeYeni": "1", "tutarYeni": "",
		})
		if err != nil {
			return err
		}
		if !coversRange(rows, from, to) {
			return fail(CodeUnexpected, "mizan başka tarih aralığının")
		}
		items, err := table(rows, "HESAP KODU", "HESAP ADI", "BORÇ", "ALACAK", "BORÇ BAKİYESİ", "ALACAK BAKİYESİ")
		if err != nil {
			return err
		}
		for _, m := range items {
			if !isAccount(m["HESAP KODU"]) {
				continue // toplam satırı
			}
			row := BalanceRow{Code: m["HESAP KODU"], Name: m["HESAP ADI"]}
			for _, x := range []struct {
				col string
				to  *string
			}{{"BORÇ", &row.Debit}, {"ALACAK", &row.Credit}, {"BORÇ BAKİYESİ", &row.DebitBalance}, {"ALACAK BAKİYESİ", &row.CreditBalance}} {
				if *x.to, err = amount(m[x.col]); err != nil {
					return err
				}
			}
			out = append(out, row)
		}
		return nil
	})
	return out, err
}

// coversRange raporun başındaki "Tarih Aralığı" istenen aralık mı (Luca önceki
// raporu vermesin).
func coversRange(rows [][]string, from, to string) bool {
	for _, r := range rows {
		for i, cell := range r {
			if strings.HasPrefix(strings.TrimSpace(cell), "Tarih Aralığı") && i+1 < len(r) {
				return strings.ReplaceAll(r[i+1], " ", "") == from+"-"+to
			}
		}
	}
	return false
}

// amount Excel hücresindeki tutar, iki haneli ondalık. Boş hücre sıfırdır;
// okunamayan tutar sıfır sayılmaz, hata olur.
func amount(s string) (string, error) {
	if s = strings.TrimSpace(s); s == "" {
		return "0.00", nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return "", fail(CodeUnexpected, "tutar")
	}
	return d.StringFixed(2), nil
}

// --- Fişler ------------------------------------------------------------------

// VoucherQuery fiş listesi süzgeci. Category 10: Excel Veri Aktarımı.
type VoucherQuery struct {
	Range
	Category string `json:"category,omitempty"`
}

// Vouchers dönemin fiş başlıkları.
func (c *Client) Vouchers(ctx context.Context, t Target, q VoucherQuery) ([]Voucher, error) {
	if q.Category != "" {
		if _, err := strconv.ParseUint(q.Category, 10, 16); err != nil {
			return nil, fail(CodeInvalidParams, "category")
		}
	}
	var out []Voucher
	err := c.with(ctx, t, func(a Active) error {
		from, to, err := q.in(a)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for p := 1; p <= voucherPages; p++ {
			f := url.Values{
				"ilkFisNo": {""}, "sonFisNo": {""}, "ilkFisTarihi": {from}, "sonFisTarihi": {to}, "fisTipi": {""},
				"fisKategori": {q.Category}, "fisDenge": {""}, "fisDurum": {""}, "sayfaNo": {strconv.Itoa(p)},
			}
			page, err := c.html(ctx, Request{Method: http.MethodPost, Path: "listFisParametreAction.do", ContentType: typeForm, Body: f.Encode()})
			if err != nil {
				return err
			}
			l, err := parseVouchers(page)
			if err != nil {
				return err
			}
			for _, v := range l.items {
				if seen[v.ID] {
					return fail(CodeIncomplete, "fiş listesi okunurken değişti")
				}
				seen[v.ID] = true
				out = append(out, v)
			}
			if l.count < l.size {
				return nil // son sayfa
			}
		}
		return fail(CodeIncomplete, "çok fazla sayfa")
	})
	return out, err
}

// voucherPage fiş listesinin bir sayfası. count sayfadaki, size bir sayfaya
// sığan kayıt sayısı (Luca'nın gizli alanları).
type voucherPage struct {
	items       []Voucher
	count, size int
}

// parseVouchers satır kutularını (input.fis-sec-check) ve sayfa bilgisini okur.
// Okunan satır Luca'nın saydığından farklıysa liste eksik sayılır.
func parseVouchers(page string) (voucherPage, error) {
	p := voucherPage{count: -1, size: -1}
	z := html.NewTokenizer(strings.NewReader(page))
	for {
		switch z.Next() {
		case html.ErrorToken:
			if p.count < 0 || p.size <= 0 {
				return p, fail(CodeUnexpected, "fiş listesi")
			}
			if p.count != len(p.items) {
				return p, fail(CodeIncomplete, "%d / %d fiş", len(p.items), p.count)
			}
			return p, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			if tok.Data != "input" {
				continue
			}
			at := map[string]string{}
			for _, a := range tok.Attr {
				at[a.Key] = strings.TrimSpace(a.Val)
			}
			switch at["name"] {
			case "sayfadakiKayitSayisi":
				p.count = number(at["value"])
			case "sayfaBasinaKayitSayisi":
				p.size = number(at["value"])
			case "C_FIS_ID":
				if strings.Contains(" "+at["class"]+" ", " fis-sec-check ") && isID(at["fis_id"]) {
					p.items = append(p.items, voucherOf(at))
				}
			}
		}
	}
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

func voucherOf(at map[string]string) Voucher {
	date, err := isoDate(at["fis_tarihi"])
	if err != nil {
		date = ""
	}
	return Voucher{
		ID: at["fis_id"], No: at["fis_no"], Date: date, Type: at["fis_tipi"], Category: at["fis_kategori"],
		Code: at["fis_kodu"], Description: at["fis_aciklama"], Balanced: at["dengeli"] == "1", Active: at["fis_durum"] == "1",
	}
}

// Voucher bir fişin başlığı ve satırları.
func (c *Client) Voucher(ctx context.Context, t Target, id string) (VoucherDetail, error) {
	if !isID(id) {
		return VoucherDetail{}, fail(CodeInvalidParams, "id")
	}
	var d VoucherDetail
	err := c.with(ctx, t, func(a Active) error {
		var err error
		d, err = c.voucher(ctx, a, id)
		return err
	})
	return d, err
}

func (c *Client) voucher(ctx context.Context, a Active, id string) (VoucherDetail, error) {
	d := VoucherDetail{Lines: []map[string]any{}}
	q := url.Values{"sirket_id": {a.CompanyID}, "donem_id": {a.PeriodID}, "fis_id": {id}}.Encode()
	if err := c.jsonCall(ctx, Request{Method: http.MethodGet, Path: "muhasebe/fis_getir.jq?" + q}, &d.Header); err != nil {
		return d, err
	}
	if fmt.Sprint(d.Header["fis_id"]) != id {
		return d, fail(CodeUnexpected, "fiş başlığı")
	}
	err := c.jsonCall(ctx, Request{Method: http.MethodPost, Path: "muhasebe/fis_detay_listesi.jq", ContentType: typeForm, Body: q}, &d.Lines)
	return d, err
}

// EachVoucher fişlerin ayrıntısını sırayla verir; şirket baştan ve sondan
// doğrulanır (geçmiş veri aktarımı).
func (c *Client) EachVoucher(ctx context.Context, t Target, ids []string, fn func(id string, d VoucherDetail) error) error {
	return c.with(ctx, t, func(a Active) error {
		for _, id := range ids {
			if !isID(id) {
				return fail(CodeInvalidParams, "id")
			}
			d, err := c.voucher(ctx, a, id)
			if err != nil {
				return err
			}
			if err := fn(id, d); err != nil {
				return err
			}
		}
		return nil
	})
}
