package helper

// Luca'nın kendi hesap planı (#1080). Luca fişi yalnız kendi planında türü
// "Alt" olan hesaba keser. Yardımcı toplu aktarımın başında "Hesap Planı
// Listesi" ekranını sınıf sınıf okur ve sunucuya gönderir; sunucu belgelerin
// yazdığı ama Luca'da olmayan hesapları söyler, yardımcı bunları yeni
// carilerle aynı hesap planı dosyasında açar ve listeyi yeniden okuyarak
// doğrular. Bu dosyadaki okuma salt okumadır: yalnız sınıf süzgeci seçilir.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// PlanMap "Hesap Planı Listesi" ekranı: hesabın türü (Ana / Alt) burada
// yazar. Liste bir seferde tek hesap sınıfını gösterir (class_select);
// sınıf seçmek yalnız süzgeçtir.
type PlanMap struct {
	URL   string     `json:"url"`
	Open  []OpenStep `json:"open,omitempty"`
	Ready string     `json:"ready"`
	Row   string     `json:"row"`
	Code  string     `json:"code"`
	Name  string     `json:"name"`
	// Type hesabın türünü yazan hücre; LeafText fişe yazılabilen hesabın
	// ("Alt"), GroupText ana / grup hesabın ("Ana") yazısı.
	Type        string   `json:"type"`
	LeafText    string   `json:"leaf_text"`
	GroupText   string   `json:"group_text"`
	ClassSelect string   `json:"class_select"`
	Classes     []string `json:"classes"`
	// PageSize ekranın bir sayfada gösterdiği satır sayısı (Luca: 150).
	PageSize int `json:"page_size,omitempty"`
	// Next "Sonraki Sayfa" denetimi: sayfa dolu geldiyse basılır, liste
	// değişmeyene ya da eksik sayfa gelene kadar okunur. Yalnız gezinmedir.
	// Boşsa dolu sayfa döndüren sınıf yarım sayılır, tahmin edilmez.
	Next string `json:"next,omitempty"`
}

// maxPlanPages bir sınıfta okunacak en çok sayfa (150 satırla 6000 hesap);
// aşılırsa sınıf yarım sayılır.
const maxPlanPages = 40

// Sonraki sayfanın gelmesi için beklenen süre; liste değişmezse son
// sayfadayız demektir.
var planPageWait = 8 * time.Second

// defaultPlanPage Luca'nın hesap planı listesindeki sayfa boyu.
const defaultPlanPage = 150

// PlanAccount Luca hesap planı listesindeki bir hesap. Leaf: türü "Alt".
type PlanAccount struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Leaf bool   `json:"leaf"`
}

// PlanClass bir hesap sınıfının okuması. Complete false ise liste yarım
// (sayfa dolu, boş ya da türü okunamayan satır var): sunucu o sınıfta hesap
// açtırmaz, kod değiştirmez.
type PlanClass struct {
	Class    string `json:"class"`
	Rows     int    `json:"rows"`
	Complete bool   `json:"complete"`
}

// PlanRead okunan hesap planı (POST …/cari-step gövdesindeki plan).
type PlanRead struct {
	Classes  []PlanClass   `json:"classes"`
	Accounts []PlanAccount `json:"accounts"`
}

// Incomplete yarım okunan sınıflar ("1, 6").
func (p PlanRead) Incomplete() string {
	var out []string
	for _, c := range p.Classes {
		if !c.Complete {
			out = append(out, c.Class)
		}
	}
	return strings.Join(out, ", ")
}

// leaf kod türü "Alt" olan bir hesap mı.
func (p PlanRead) leaf(code string) bool {
	for _, a := range p.Accounts {
		if a.Code == code {
			return a.Leaf
		}
	}
	return false
}

// has kod listede var mı (tür ayırmadan).
func (p PlanRead) has(code string) bool {
	for _, a := range p.Accounts {
		if a.Code == code {
			return true
		}
	}
	return false
}

// planRow ekrandan okunan ham satır.
type planRow struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// planClass ham satırlardan bir sınıfın hesaplarını ve okumanın tam olup
// olmadığını çıkarır. paged: sayfalar sonuna kadar gezildi; o zaman dolu
// sayfa yarım sayılmaz.
func planClass(class string, rows []planRow, p PlanMap, paged bool) ([]PlanAccount, PlanClass) {
	page := p.PageSize
	if page <= 0 {
		page = defaultPlanPage
	}
	pc := PlanClass{Class: class, Complete: true}
	var out []PlanAccount
	seen := map[string]bool{}
	for _, r := range rows {
		code := strings.TrimSpace(r.Code)
		if code == "" {
			continue
		}
		pc.Rows++
		kind := strings.TrimSpace(r.Type)
		leaf := strings.EqualFold(kind, p.LeafText)
		if !leaf && p.GroupText != "" && !strings.EqualFold(kind, p.GroupText) {
			// Tür ne "Alt" ne "Ana": sütun kaymış olabilir, sınıfa güvenilmez.
			pc.Complete = false
		}
		if !strings.HasPrefix(code, class) || seen[code] {
			if !strings.HasPrefix(code, class) {
				pc.Complete = false
			}
			continue
		}
		seen[code] = true
		out = append(out, PlanAccount{Code: code, Name: clip(strings.TrimSpace(r.Name), 250), Leaf: leaf})
	}
	if pc.Rows == 0 || (!paged && pc.Rows >= page) {
		pc.Complete = false
	}
	return out, pc
}

// ReadPlan Luca "Hesap Planı Listesi" ekranını haritadaki sınıflar için
// okur: kod, ad ve tür. ReadAccounts ile aynı tempoda çalışır (pace); sınıf
// seçmekten başka hiçbir şeye basmaz. Haritada ekran yoksa
// ErrNoPlanScreen döner.
func (h *Helper) ReadPlan(ctx context.Context) (PlanRead, error) {
	var out PlanRead
	pm := h.CurrentMap().Plan
	if pm == nil {
		return out, ErrNoPlanScreen
	}
	p := *pm
	err := h.withOp(ctx, func(ctx context.Context) error {
		ready := p.Ready
		if ready == "" {
			ready = p.ClassSelect
		}
		if err := h.openScreen(ctx, p.URL, p.Open, ready); err != nil {
			return err
		}
		filter := AccountsMap{ClassSelect: p.ClassSelect, Row: p.Row, Code: p.Code}
		for _, class := range p.Classes {
			if err := h.pace(ctx); err != nil {
				return err
			}
			var res string
			if err := h.act(ctx, ActChoose, p.ClassSelect, func() (err error) {
				res, err = chooseValue(ctx, p.ClassSelect, class)
				return err
			}); err != nil {
				return err
			}
			if res != "ok" {
				return fmt.Errorf("%w (%s: %s)", ErrScreenChanged, p.ClassSelect, class)
			}
			if err := h.waitClass(ctx, filter, class, ready); err != nil {
				return err
			}
			rows, err := h.planPage(ctx, p)
			if err != nil {
				return err
			}
			paged, err := h.planMore(ctx, p, &rows)
			if err != nil {
				return err
			}
			accounts, pc := planClass(class, rows, p, paged)
			out.Accounts = append(out.Accounts, accounts...)
			out.Classes = append(out.Classes, pc)
		}
		return nil
	})
	if err != nil {
		return PlanRead{}, err
	}
	return out, nil
}

// planPage ekrandaki sayfanın satırlarını okur.
func (h *Helper) planPage(ctx context.Context, p PlanMap) ([]planRow, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[[]planRow](`(function(){function t(r,s){if(!s)return "";var e=r.querySelector(s);return e?(e.innerText||e.textContent||"").trim():""}`+
		`return Array.from(`+jsAll(p.Row)+`).map(function(r){return {code:t(r,`+js(p.Code)+`),name:t(r,`+js(p.Name)+`),type:t(r,`+js(p.Type)+`)}})})()`))
}

// pageMark sayfayı ayırt eden iz: ilk ve son kod ile satır sayısı.
func pageMark(rows []planRow) string {
	if len(rows) == 0 {
		return ""
	}
	return fmt.Sprintf("%s|%s|%d", strings.TrimSpace(rows[0].Code), strings.TrimSpace(rows[len(rows)-1].Code), len(rows))
}

// planMore ilk sayfa dolu geldiyse "Sonraki Sayfa" ile kalan sayfaları
// okuyup rows'a ekler. true: sınıf sonuna kadar gezildi (eksik sayfa geldi
// ya da liste artık değişmiyor). Denetim haritada ya da ekranda yoksa ve
// sayfa sınırı aşılırsa false döner; sınıf yarım sayılır.
func (h *Helper) planMore(ctx context.Context, p PlanMap, rows *[]planRow) (bool, error) {
	page := p.PageSize
	if page <= 0 {
		page = defaultPlanPage
	}
	if len(*rows) < page {
		return true, nil
	}
	if p.Next == "" {
		return false, nil
	}
	last := *rows
	for n := 1; n < maxPlanPages; n++ {
		if ok, _ := exists(ctx, p.Next); !ok {
			return false, nil
		}
		if err := h.pace(ctx); err != nil {
			return false, err
		}
		if err := h.act(ctx, ActPress, p.Next, func() error {
			_, err := chromedp.Run(ctx, chromedp.Evaluate[chromedp.Void](jsEl(p.Next)+`.click()`))
			return err
		}); err != nil {
			return false, err
		}
		mark := pageMark(last)
		deadline := time.Now().Add(planPageWait)
		var next []planRow
		changed := false
		for {
			if err := sleep(ctx, 300*time.Millisecond); err != nil {
				return false, err
			}
			got, err := h.planPage(ctx, p)
			if err == nil && len(got) > 0 && pageMark(got) != mark {
				next, changed = got, true
				break
			}
			if time.Now().After(deadline) {
				break
			}
		}
		if !changed {
			// Liste değişmedi: son sayfa tam doluydu.
			return true, nil
		}
		*rows = append(*rows, next...)
		if len(next) < page {
			return true, nil
		}
		last = next
	}
	return false, nil
}

// withPlanCodes cari listesine hesap planı listesinde görülen kodları da
// ekler (VKN'siz): yeni cariye, cari listesinde görünmese bile Luca'da
// zaten olan bir kod verilmez. Cari listesi eksik okunduysa (uzun liste)
// var olan hesabın üstüne yazmayı önler.
func withPlanCodes(accounts []Account, plan PlanRead) []Account {
	if len(plan.Accounts) == 0 {
		return accounts
	}
	have := map[string]bool{}
	for _, a := range accounts {
		have[a.Code] = true
	}
	out := append([]Account{}, accounts...)
	for _, a := range plan.Accounts {
		if !have[a.Code] {
			have[a.Code] = true
			out = append(out, Account{Code: a.Code, Name: a.Name})
		}
	}
	return out
}

// OpenAccount sunucunun Luca'da açılmasını istediği hesap (cari olmayan).
type OpenAccount struct {
	Code string
	Name string
}

// PlanRows hesap planı dosyasının satırları: açılacak carilerin (ve eksik
// ara hesaplarının) ardından sunucunun istediği hesaplar. Luca'da zaten
// olan ya da dosyada bir kez geçen kod yeniden yazılmaz; sunucu ara
// hesapları üstten alta sıralı gönderir.
func PlanRows(create []PlannedParty, accounts []Account, open []OpenAccount, plan PlanRead) []PlannedParty {
	known := append([]Account{}, accounts...)
	for _, a := range plan.Accounts {
		known = append(known, Account{Code: a.Code})
	}
	rows := WithGroups(create, known)
	have := map[string]bool{}
	for _, a := range known {
		have[a.Code] = true
	}
	for _, r := range rows {
		have[r.Code] = true
	}
	for _, o := range open {
		code := strings.TrimSpace(o.Code)
		if code == "" || have[code] {
			continue
		}
		have[code] = true
		name := strings.TrimSpace(o.Name)
		if name == "" {
			name = code
		}
		rows = append(rows, PlannedParty{Code: code, Item: PartyItem{Name: name, Parent: strings.SplitN(code, ".", 2)[0]}})
	}
	return rows
}
