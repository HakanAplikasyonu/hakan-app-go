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
	// Sonraki sayfanın denetimi bilinmiyor: bir sınıf tam bu kadar satır
	// döndürürse okuma yarım sayılır, tahmin edilmez.
	PageSize int `json:"page_size,omitempty"`
}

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
// olmadığını çıkarır.
func planClass(class string, rows []planRow, p PlanMap) ([]PlanAccount, PlanClass) {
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
	if pc.Rows == 0 || pc.Rows >= page {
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
			rows, err := chromedp.Run(ctx, chromedp.Evaluate[[]planRow](`(function(){function t(r,s){if(!s)return "";var e=r.querySelector(s);return e?(e.innerText||e.textContent||"").trim():""}`+
				`return Array.from(`+jsAll(p.Row)+`).map(function(r){return {code:t(r,`+js(p.Code)+`),name:t(r,`+js(p.Name)+`),type:t(r,`+js(p.Type)+`)}})})()`))
			if err != nil {
				return err
			}
			accounts, pc := planClass(class, rows, p)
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
