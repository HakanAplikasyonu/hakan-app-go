package helper

// Luca'da e-Defter uyumu kontrolü (salt okuma). Ofis bir mükellef ve ay için
// "e-Defter uyumu kontrol et" der. Yardımcı firmayı doğrular, haritadaki
// listeleme ekranını açar, ayı yazar, "Listele"ye basar ve e-Defter'e uyumsuz
// fiş sayısını okur; haritada mükerrer kayıt ekranı varsa onu da okur.
//
// Yardımcı bu ekranlarda Luca'da HİÇBİR şeyi yazmaz, kaydetmez, düzeltmez:
// yalnızca menü öğelerine, dönem alanlarına ve "Listele"ye dokunur. Bu
// ekranlardaki "Düzenle / Kaydet / Sil" düğmeleri haritada yoktur.
//
// Ekran haritasında "edefter_check" yoksa görev Luca'ya hiç gidilmeden
// MAP_UNSUPPORTED ile biter (takılmaz). Seçiciler ekran tanıtma ile
// doğrulanınca haritaya ayrı bir değişiklikle eklenir. Bilinen (doğrulanmamış)
// yollar: "E-DEFTER UYUMSUZ FİŞLERİ DÜZENLEME" (parameterBelgeTuruDuzenlemeAction
// → Listele → listBelgeTuruDuzenlemeAction) ve yedek olarak Fiş Listesi'ndeki
// "e-Defter kapsamında uyumsuz" süzgeci.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/chromedp/chromedp"
)

// KindEdefterCheck e-Defter uyumu kontrolü görevi.
const KindEdefterCheck = "luca_edefter_check"

// CodeMapUnsupported haritada bu görevin ekranı yok.
const CodeMapUnsupported = "MAP_UNSUPPORTED"

// Okuma sınırları (sunucuyla aynı).
const (
	maxEdefterDetails = 200
	maxEdefterCount   = 1_000_000
	maxEdefterText    = 200
)

// ErrMapUnsupported ekran haritasında e-Defter ekranı yok.
var ErrMapUnsupported = errors.New("ekran haritası e-Defter uyumu kontrolünü desteklemiyor")

// EdefterCheckMap e-Defter uyumu ekranları. Uncompliant zorunlu, Duplicate
// isteğe bağlı.
type EdefterCheckMap struct {
	Uncompliant CountScreenMap  `json:"uncompliant"`
	Duplicate   *CountScreenMap `json:"duplicate,omitempty"`
}

// CountScreenMap satır sayılan bir listeleme ekranı: dönem alanları
// doldurulur, Listele'ye basılır, satırlar (ya da toplam metni) okunur.
type CountScreenMap struct {
	// URL ekranın adresi (start_url'e göre).
	URL string `json:"url"`
	// Menu adrese gittikten sonra sırayla tıklanan menü öğeleri.
	Menu []string `json:"menu,omitempty"`
	// Open ekranı açma yolları (şema 2; varsa URL ve Menu yerine).
	Open []OpenStep `json:"open,omitempty"`
	// Ready süzgeç formunun işareti.
	Ready string `json:"ready"`
	// Fields dönem alanları (ReportMap ile aynı biçim).
	Fields []PeriodField `json:"fields,omitempty"`
	// Selects sabit seçimler (ör. süzgeç = "e-Defter kapsamında uyumsuz").
	Selects []SelectStep `json:"selects,omitempty"`
	// ListButton "Listele" düğmesi.
	ListButton string `json:"list_button"`
	// ListReady Listele'den sonra sonucun göründüğü öğe (isteğe bağlı).
	ListReady string `json:"list_ready,omitempty"`
	// Row sonuçtaki her satır (sayılır). Şema 2 seçici dili geçerlidir
	// (çerçeve içi ">>", yedek "||"); satır hücreleri satıra göre düz CSS.
	Row string `json:"row"`
	// Total toplam kayıt metni (sayfalı listede); TotalPattern ilk grubu
	// sayıdır. İkisi de isteğe bağlı; yoksa satırlar sayılır.
	Total        string `json:"total,omitempty"`
	TotalPattern string `json:"total_pattern,omitempty"`
	// Satır içindeki ayrıntı hücreleri (isteğe bağlı).
	DocumentNo   string `json:"document_no,omitempty"`
	DocumentDate string `json:"document_date,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// EdefterDetail ekranda görülen bir satır.
type EdefterDetail struct {
	DocumentNo   string `json:"document_no,omitempty"`
	DocumentDate string `json:"document_date,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// EdefterResult görev sonucundaki okuma (POST …/result "edefter").
type EdefterResult struct {
	UncompliantCount int             `json:"uncompliant_count"`
	DuplicateCount   *int            `json:"duplicate_count"`
	Details          []EdefterDetail `json:"details"`
}

// validate ekranın zorunlu alanları.
func (c *CountScreenMap) validate(name string, need func(name, v string)) []string {
	if len(c.Open) == 0 {
		need(name+".url", c.URL)
	}
	need(name+".ready", c.Ready)
	need(name+".list_button", c.ListButton)
	need(name+".row", c.Row)
	var bad []string
	for i, f := range c.Fields {
		need(fmt.Sprintf("%s.fields[%d].selector", name, i), f.Selector)
		need(fmt.Sprintf("%s.fields[%d].layout", name, i), f.Layout)
		if f.Value != PeriodStartValue && f.Value != PeriodEndValue {
			bad = append(bad, fmt.Sprintf("%s.fields[%d].value (start | end)", name, i))
		}
	}
	if c.TotalPattern != "" {
		if re, err := regexp.Compile(c.TotalPattern); err != nil || re.NumSubexp() < 1 {
			bad = append(bad, name+".total_pattern (bir gruplu düzenli ifade)")
		}
	}
	return bad
}

// edefterScreen haritanın e-Defter ekranı; yoksa ErrMapUnsupported.
func (m *Map) edefterScreen() (*EdefterCheckMap, error) {
	if m == nil || m.EdefterCheck == nil {
		return nil, ErrMapUnsupported
	}
	return m.EdefterCheck, nil
}

// SupportsEdefter haritada e-Defter uyumu ekranı var mı.
func (m *Map) SupportsEdefter() bool {
	_, err := m.edefterScreen()
	return err == nil
}

// parseTotal toplam metninden sayıyı çıkarır ("Toplam 1.234 kayıt" → 1234).
func parseTotal(text, pattern string) (int, bool) {
	s := text
	if pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return 0, false
		}
		m := re.FindStringSubmatch(text)
		if len(m) < 2 {
			return 0, false
		}
		s = m[1]
	}
	d := digits(s)
	if d == "" || len(d) > 7 {
		return 0, false
	}
	n, err := strconv.Atoi(d)
	if err != nil || n > maxEdefterCount {
		return 0, false
	}
	return n, true
}

// countReading bir ekranın okuması.
type countReading struct {
	Rows    int        `json:"rows"`
	Total   string     `json:"total"`
	HasTot  bool       `json:"has_total"`
	Details [][]string `json:"details"`
}

// readCount ekranı açar, ayı yazar, Listele'ye basar ve satırları okur.
// Yalnızca menü, dönem alanları ve Listele'ye dokunur.
func (h *Helper) readCount(ctx context.Context, c *CountScreenMap, period string) (int, []EdefterDetail, error) {
	start, end, err := reportDates(period, period)
	if err != nil {
		return 0, nil, err
	}
	var rd countReading
	err = h.withOp(ctx, func(ctx context.Context) error {
		if len(c.Open) > 0 {
			if err := h.openScreen(ctx, c.URL, c.Open, c.Ready); err != nil {
				return err
			}
		} else {
			ready := c.Ready
			if len(c.Menu) > 0 {
				ready = c.Menu[0]
			}
			if err := h.visit(ctx, c.URL, ready); err != nil {
				return err
			}
		}
		for _, sel := range c.Menu {
			if err := h.waitFor(ctx, sel); err != nil {
				return err
			}
			if err := h.click(ctx, sel); err != nil {
				return err
			}
		}
		if err := h.waitFor(ctx, c.Ready); err != nil {
			return err
		}
		for _, f := range c.Fields {
			if err := h.fill(ctx, f, fieldValue(f, start, end)); err != nil {
				return err
			}
		}
		for _, st := range c.Selects {
			if err := h.choose(ctx, st, nil); err != nil {
				return err
			}
		}
		if err := h.click(ctx, c.ListButton); err != nil {
			return err
		}
		if c.ListReady != "" {
			if err := h.waitFor(ctx, c.ListReady); err != nil {
				return err
			}
		}
		if err := h.pace(ctx); err != nil {
			return err
		}
		total := "null"
		if c.Total != "" {
			total = jsEl(c.Total)
		}
		script := `(function(){var rows=Array.from(` + jsAll(c.Row) + `||[]);` +
			`function cell(r,s){if(!s)return "";var e=r.querySelector(s);return e?(e.textContent||"").trim():""}` +
			`var t=` + total + `;` +
			`return {rows:rows.length,total:t?(t.textContent||"").trim():"",has_total:!!t,` +
			`details:rows.slice(0,` + strconv.Itoa(maxEdefterDetails) + `).map(function(r){return [cell(r,` + js(c.DocumentNo) + `),cell(r,` +
			js(c.DocumentDate) + `),cell(r,` + js(c.Reason) + `)]})}})()`
		out, err := chromedp.Run(ctx, chromedp.Evaluate[countReading](script))
		rd = out
		return err
	})
	if err != nil {
		return 0, nil, err
	}
	n := rd.Rows
	if c.Total != "" {
		if !rd.HasTot {
			// Sayfalı listede toplam görünmüyorsa: kayıt yok ya da ekran
			// değişti. Satır da yoksa sıfır, varsa tahmin edilmez.
			if rd.Rows > 0 {
				return 0, nil, fmt.Errorf("%w (%s)", ErrScreenChanged, c.Total)
			}
		} else if v, ok := parseTotal(rd.Total, c.TotalPattern); ok {
			n = v
		} else {
			return 0, nil, fmt.Errorf("%w (%s)", ErrScreenChanged, c.Total)
		}
	}
	if n > maxEdefterCount {
		n = maxEdefterCount
	}
	details := make([]EdefterDetail, 0, len(rd.Details))
	for _, d := range rd.Details {
		if len(d) < 3 {
			continue
		}
		det := EdefterDetail{DocumentNo: mask(d[0], maxEdefterText), DocumentDate: clip(d[1], maxEdefterText), Reason: mask(d[2], maxEdefterText)}
		if det != (EdefterDetail{}) {
			details = append(details, det)
		}
	}
	return n, details, nil
}

// ReadEdefter e-Defter uyumu ekranlarını okur. Haritada ekran yoksa
// ErrMapUnsupported.
func (h *Helper) ReadEdefter(ctx context.Context, period string) (EdefterResult, error) {
	em, err := h.CurrentMap().edefterScreen()
	if err != nil {
		return EdefterResult{}, err
	}
	n, details, err := h.readCount(ctx, &em.Uncompliant, period)
	if err != nil {
		return EdefterResult{}, err
	}
	res := EdefterResult{UncompliantCount: n, Details: details}
	if em.Duplicate != nil {
		d, _, err := h.readCount(ctx, em.Duplicate, period)
		if err != nil {
			return EdefterResult{}, err
		}
		res.DuplicateCount = &d
	}
	return res, nil
}

// mapUnsupportedResult haritada ekran yokken görevin sonucu.
func mapUnsupportedResult() TaskResult {
	return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeMapUnsupported,
		ErrorMessage: "Bu yardımcının ekran haritası e-Defter uyumu kontrolünü henüz desteklemiyor (harita desteklemiyor); Luca'ya gidilmedi."}
}

// edefter luca_edefter_check: Luca'da yalnızca okur ve sonucu döner.
func (r *Runner) edefter(ctx context.Context, agent string, t Task, pos, total int) TaskResult {
	period := ""
	if t.Period != nil {
		period = strings.TrimSpace(*t.Period)
	}
	r.progress(ctx, agent, 1, 1, fmt.Sprintf("Mükellef %d/%d · e-Defter uyumu: Luca'da okunuyor", pos, total))
	res, err := r.Helper.ReadEdefter(ctx, period)
	if errors.Is(err, ErrMapUnsupported) {
		return mapUnsupportedResult()
	}
	if err != nil {
		return failure(err, r.Helper)
	}
	return TaskResult{Outcome: OutcomeDone, Edefter: &res}
}
