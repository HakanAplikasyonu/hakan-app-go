package helper

// Kontrol modu (#1031): açık Luca ekranında haritadaki öğeleri tek tek arar.
// HİÇBİR ŞEYE basmaz, yazmaz, ekran açmaz; sayfadan yazı okumaz, yalnız
// "bulundu, görünür, tek" ya da "yok" der. Luca güncellenince ya da önemli
// bir aktarımdan önce çalıştırılır.

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// Öğe durumları.
const (
	ItemOK       = "tamam"      // görünür ve tek
	ItemMany     = "cok"        // birden çok görünen öğe
	ItemHidden   = "gizli"      // var ama görünmüyor
	ItemMissing  = "yok"        // bulunamadı
	ItemTodo     = "yer_tutucu" // haritada henüz tanımlı değil
	ItemDisabled = "pasif"      // görünüyor ama basılamaz
)

// ScreenItem bir öğenin durumu. Problem: bu ekran açıkken olması beklenen
// öğe beklenen durumda değil.
type ScreenItem struct {
	Field    string `json:"field"`
	Selector string `json:"selector"`
	State    string `json:"state"`
	Problem  bool   `json:"problem"`
}

// ScreenCheck haritanın bir ekranı. Open: ekranın hazır işareti görünüyor;
// açık olmayan ekranın öğeleri aranmaz.
type ScreenCheck struct {
	Screen string       `json:"screen"`
	Title  string       `json:"title"`
	Open   bool         `json:"open"`
	Items  []ScreenItem `json:"items"`
}

type screenSpec struct {
	key, title string
	// ready boşsa ekran hep açık sayılır (firma ve dönem çubuğu).
	ready string
	part  any
}

// Seçici olmayan ya da başka bir öğenin içinde aranan alanlar.
var checkSkip = map[string]bool{
	"url": true, "open": true, "switch_url": true, "success_pattern": true, "failure_pattern": true, "row_ok": true,
	"param": true, "value": true, "layout": true, "optional": true,
	"row_vkn": true, "row_open": true, "code": true, "name": true, "vkn": true,
	"error_line": true, "error_ref": true, "error_message": true,
	"voucher_mark": true, "done_pattern": true, "error_pattern": true, "line_pattern": true, "line_ok": true, "none_text": true,
}

// Ekran açıkken görünmesi beklenmeyen, sonradan gelen öğeler.
var checkLater = []string{"after_upload.voucher", "after_upload.checkbox", "after_upload.next_page", "after_upload.outcome", "after_upload.row", "after_upload.ready", "after_upload.selects", "after_upload.button", "after_upload.verify",
	"error_row", "success_count", "result", "file_input", "upload_button"}

// many birden çok olması doğal öğeler (liste satırları).
func manyExpected(field string) bool {
	last := field[strings.LastIndex(field, ".")+1:]
	return strings.HasSuffix(last, "row") || last == "verify" || last == "voucher" || last == "checkbox"
}

// CheckScreens açık ekranı denetler.
func (h *Helper) CheckScreens(ctx context.Context) ([]ScreenCheck, error) {
	m := h.CurrentMap()
	specs := []screenSpec{
		{"company", "Firma ve dönem", "", m.Company},
		{"accounts", "Hesap planı", m.Accounts.Row, m.Accounts},
		{"import", "Excel Veri Aktarımı", nonEmptyStr(m.Import.Ready, m.Import.FileInput), m.Import},
		{"plan_import", "Hesap planı aktarımı", nonEmptyStr(m.PlanImport.Ready, m.PlanImport.FileInput), m.PlanImport},
	}
	if m.VoucherExport != nil {
		specs = append(specs, screenSpec{"fis_export", "Fiş Listesi", m.VoucherExport.Ready, m.VoucherExport})
	}
	if r := m.Exports.TrialBalance; r != nil {
		specs = append(specs, screenSpec{"exports.trial_balance", "Mizan", r.Ready, r})
	}
	if r := m.Exports.Payroll; r != nil {
		specs = append(specs, screenSpec{"exports.payroll", "Bordro", r.Ready, r})
	}
	out := make([]ScreenCheck, 0, len(specs))
	err := h.tryOp(ctx, func(ctx context.Context) error {
		for _, s := range specs {
			c := ScreenCheck{Screen: s.key, Title: s.title, Open: s.ready == "", Items: []ScreenItem{}}
			if s.ready != "" && realSel(s.ready) {
				l, err := lookAt(ctx, s.ready)
				if err != nil {
					return err
				}
				c.Open = l.Shown > 0
			}
			if c.Open {
				for _, f := range selectorsOf(s.part) {
					it, err := checkItem(ctx, f[0], f[1])
					if err != nil {
						return err
					}
					c.Items = append(c.Items, it)
				}
			}
			out = append(out, c)
		}
		return nil
	})
	return out, err
}

func checkItem(ctx context.Context, field, sel string) (ScreenItem, error) {
	it := ScreenItem{Field: field, Selector: sel, State: ItemTodo, Problem: true}
	if !realSel(sel) {
		return it, nil
	}
	l, err := lookAt(ctx, sel)
	if err != nil {
		return it, err
	}
	switch {
	case l.Found == 0:
		it.State = ItemMissing
	case l.Shown == 0:
		it.State = ItemHidden
	case l.Shown > 1 && !manyExpected(field):
		it.State = ItemMany
	case !l.Enabled:
		it.State = ItemDisabled
	default:
		it.State = ItemOK
	}
	it.Problem = it.State != ItemOK
	for _, p := range checkLater {
		if strings.HasPrefix(field, p) && (it.State == ItemHidden || it.State == ItemMissing) {
			it.Problem = false
		}
	}
	return it, nil
}

// selectorsOf haritanın bir bölümündeki seçiciler: (alan yolu, seçici).
func selectorsOf(part any) [][2]string {
	raw, err := json.Marshal(part)
	if err != nil {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var out [][2]string
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			// Seçim kutusu: alan adı parametresidir.
			if sel, ok := x["selector"].(string); ok {
				name, _ := x["param"].(string)
				out = append(out, [2]string{strings.TrimSuffix(path+"."+name, "."), sel})
				return
			}
			keys := make([]string, 0, len(x))
			for k := range x {
				if !checkSkip[k] {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(strings.TrimPrefix(path+"."+k, "."), x[k])
			}
		case []any:
			for _, e := range x {
				if _, ok := e.(map[string]any); ok {
					walk(path, e)
				}
			}
		case string:
			if strings.TrimSpace(x) != "" {
				out = append(out, [2]string{path, x})
			}
		}
	}
	walk("", v)
	return out
}
