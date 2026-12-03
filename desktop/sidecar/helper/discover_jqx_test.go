package helper

// Oğuz, beta.9: gerçek Luca ekranları auygs.luca.com.tr/Luca/jqMain.do
// içinde jqx bileşenleriyle çiziliyor. Grid hücreleri 600 öğelik bütçeyi
// yiyordu (üç ekran kesildi), kimlikler rastgele (jqxWidget…), öğelerin
// etiketi yoktu. Bu test jqx benzeri sahte sayfayla (rastgele kimlikler,
// 500 satırlık grid, sol menü ağacı, iç içe iframe) bütçeyi, etiketleri,
// değer sızmamasını, seçici adaylarını, menü yolunu ve parmak izini denetler.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func newFakeJqx(t *testing.T) *httptest.Server {
	t.Helper()
	var seq atomic.Int64
	// Her istekte başka rastgele kimlik (jqx her açılışta yeniden üretir).
	rid := func() string { return fmt.Sprintf("jqxWidget%x", 0xa1b2c3+seq.Add(7919)) }
	mux := http.NewServeMux()
	mux.HandleFunc("/Luca/jqMain.do", func(w http.ResponseWriter, r *http.Request) {
		links := ""
		if r.URL.Query().Get("cok") != "" {
			// Bütçeyi aşan çok sayıda menü bağlantısı form alanlarından önce.
			links = strings.Repeat(`<a href="#" class="kisayol">Kısayol</a>`, 650)
		}
		htmlPage(w, discoveryWatch+links+`<div id="`+rid()+`" class="jqx-tree" role="tree"><ul>
<li class="jqx-tree-item-li"><div class="jqx-tree-item">Muhasebe</div><ul>
 <li class="jqx-tree-item-li"><div class="jqx-tree-item">Fiş İşlemleri</div><ul>
  <li class="jqx-tree-item-li"><div id="`+rid()+`" class="jqx-tree-item jqx-tree-item-selected" role="treeitem" aria-selected="true">Excel Veri Aktarımı</div></li>
 </ul></li></ul></li>
<li class="jqx-tree-item-li"><div id="`+rid()+`" class="jqx-tree-item" role="treeitem">Hesap Planı</div></li>
</ul></div>
<iframe name="icerik" src="/Luca/icerik.do?n=`+r.URL.Query().Get("n")+`"></iframe>`)
	})
	mux.HandleFunc("/Luca/icerik.do", func(w http.ResponseWriter, r *http.Request) {
		voucherID := "fis-" + rid()
		htmlPage(w, discoveryWatch+`<div role="tablist"><div role="tab" id="`+rid()+`" aria-selected="true">Fiş Aktarımı</div><div role="tab" id="`+rid()+`" aria-selected="false">Geçmiş</div></div>
<label for="`+voucherID+`">Fiş Tipi</label><input id="`+voucherID+`" name="fisTipi" value="GIZLIFIS">
<input id="`+rid()+`" aria-label="Belge No" value="GIZLIBELGE">
<input id="txt1" placeholder="Açıklama" value="GIZLIACIKLAMA">
<textarea name="not" title="Not">GIZLINOT</textarea>
<button id="`+rid()+`" type="button">Listele</button>
<iframe name="liste" src="/Luca/grid.do?n=`+r.URL.Query().Get("n")+`"></iframe>`)
	})
	mux.HandleFunc("/Luca/grid.do", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		if n <= 0 {
			n = 500
		}
		var b strings.Builder
		b.WriteString(`<div id="jqxgrid" role="grid" class="jqx-grid"><div role="row"><div role="columnheader">Hesap Kodu</div><div role="columnheader">Hesap Adı</div><div role="columnheader">Bakiye</div></div>`)
		for i := range n {
			fmt.Fprintf(&b, `<div role="row" id="row%djqxgrid"><div role="gridcell" class="jqx-grid-cell" title="120.01.%03d">120.01.%03d</div><div role="gridcell" class="jqx-grid-cell">Müşteri Ünvanı %d</div><div role="gridcell" class="jqx-grid-cell" aria-label="1.234,56">1.234,56</div></div>`, i, i, i, i)
		}
		b.WriteString(`</div>`)
		htmlPage(w, discoveryWatch+b.String())
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func elementBy(sc Screen, fn func(e ScreenElement) bool) *ScreenElement {
	for i := range sc.Elements {
		if fn(sc.Elements[i]) {
			return &sc.Elements[i]
		}
	}
	return nil
}

func TestDiscoveryJqxBudgetLabelsSelectorsMenu(t *testing.T) {
	fl := newFakeLuca(t)
	srv := newFakeJqx(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	ctx := testCtx(t)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, srv.URL+"/Luca/jqMain.do")
	sc := captureUntil(ctx, t, h, "import", "0.0.0", "row2jqxgrid")

	// Bütçe: 500 satırdan yalnız 3 örnek satır; satır sayısı sayı olarak.
	if sc.Truncated || len(sc.Elements) > maxDiscElements {
		t.Fatalf("kesilmemeli: %v %d öğe", sc.Truncated, len(sc.Elements))
	}
	if len(sc.Grids) != 1 {
		t.Fatalf("grid özeti = %+v", sc.Grids)
	}
	g := sc.Grids[0]
	if g.Frame != "0.0.0" || g.Rows != 500 || g.SampleRows != 3 || strings.Join(g.Columns, ",") != "Hesap Kodu,Hesap Adı,Bakiye" {
		t.Fatalf("grid = %+v", g)
	}
	cells, rows := 0, 0
	for _, e := range sc.Elements {
		switch e.Role {
		case "gridcell":
			cells++
			if e.Text != "" || e.Title != "" || e.AriaLabel != "" {
				t.Fatalf("hücre içeriği alındı: %+v", e)
			}
		case "row":
			if e.inGrid {
				rows++
			}
		}
	}
	if cells != 9 || rows != 3 {
		t.Fatalf("örnek satır: %d hücre, %d satır", cells, rows)
	}
	if e := elementBy(sc, func(e ScreenElement) bool { return e.Role == "gridcell" }); e == nil || e.Label != "Hesap Kodu" {
		t.Fatalf("hücrenin etiketi sütun başlığı olmalı: %+v", e)
	}

	// Değer sızmaz: alan değerleri, hücre metinleri, tutarlar.
	raw, err := json.Marshal(sc)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"GIZLI", "120.01", "1.234,56", "Müşteri", "Ünvanı", `"value"`} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("rapor %q içeriyor", leak)
		}
	}

	// Etiketler ve seçici adayları; rastgele kimlik kararlı sayılmaz.
	for _, e := range sc.Elements {
		for _, c := range e.SelectorCandidates {
			if strings.Contains(c, "jqxWidget") {
				t.Fatalf("rastgele kimlik seçici adayı oldu: %+v", e)
			}
		}
		if strings.Contains(e.ID, "jqxWidget") && e.StableID {
			t.Fatalf("jqxWidget kimliği kararlı sayıldı: %+v", e)
		}
	}
	voucher := elementBy(sc, func(e ScreenElement) bool { return e.Name == "fisTipi" })
	if voucher == nil || voucher.Label != "Fiş Tipi" || voucher.StableID || len(voucher.SelectorCandidates) == 0 || voucher.SelectorCandidates[0] != `input[name="fisTipi"]` || voucher.Selector != voucher.SelectorCandidates[0] || !voucher.Unique {
		t.Fatalf("fiş tipi = %+v", voucher)
	}
	document := elementBy(sc, func(e ScreenElement) bool { return e.AriaLabel == "Belge No" })
	if document == nil || document.Label != "Belge No" || document.SelectorCandidates[0] != `input[aria-label="Belge No"]` {
		t.Fatalf("belge no = %+v", document)
	}
	note := elementBy(sc, func(e ScreenElement) bool { return e.ID == "txt1" })
	if note == nil || note.StableID || note.Label != "Açıklama" {
		t.Fatalf("rakamlı kimlik kararlı sayılmamalı: %+v", note)
	}
	listButton := elementBy(sc, func(e ScreenElement) bool { return e.Tag == "button" && e.Text == "Listele" })
	if listButton == nil || listButton.Label != "Listele" || listButton.SelectorCandidates[0] != `//button[normalize-space(.)="Listele"]` {
		t.Fatalf("listele = %+v", listButton)
	}
	if e := elementBy(sc, func(e ScreenElement) bool { return e.Role == "columnheader" }); e == nil || e.Label != "Hesap Kodu" {
		t.Fatalf("sütun başlığı = %+v", e)
	}
	if e := elementBy(sc, func(e ScreenElement) bool { return e.Name == "not" }); e == nil || e.Label != "Not" || e.Text != "" {
		t.Fatalf("textarea = %+v", e)
	}

	// Etkin menü yolu: ağaçtaki seçili öğe ve ataları + seçili sekme.
	if got := strings.Join(sc.MenuPath, " > "); got != "Muhasebe > Fiş İşlemleri > Excel Veri Aktarımı > Fiş Aktarımı" {
		t.Fatalf("menü yolu = %q", got)
	}

	// Parmak izi: yeniden açılışta kimlikler ve grid satırları değişse de
	// aynı ekran aynı izi verir.
	userNavigate(t, h, srv.URL+"/Luca/jqMain.do?n=20")
	again := captureUntil(ctx, t, h, "accounts", "0.0.0", "row2jqxgrid")
	if again.Grids[0].Rows != 20 {
		t.Fatalf("ikinci açılış = %+v", again.Grids)
	}
	if screenFingerprint(again) != screenFingerprint(sc) {
		t.Fatal("aynı grid'i gösteren ekran aynı parmak izini vermeli")
	}

	// Bütçe aşılınca öncelik: form alanları, düğmeler, sekmeler, sütun
	// başlıkları kalır; fazla bağlantılar kesilir.
	userNavigate(t, h, srv.URL+"/Luca/jqMain.do?cok=1")
	big := captureUntil(ctx, t, h, "import", "0.0", "txt1")
	if !big.Truncated || len(big.Elements) != maxDiscElements {
		t.Fatalf("bütçe: %v %d", big.Truncated, len(big.Elements))
	}
	for name, fn := range map[string]func(e ScreenElement) bool{
		"fiş tipi":      func(e ScreenElement) bool { return e.Name == "fisTipi" },
		"açıklama":      func(e ScreenElement) bool { return e.ID == "txt1" },
		"listele":       func(e ScreenElement) bool { return e.Text == "Listele" },
		"sekme":         func(e ScreenElement) bool { return e.Role == "tab" },
		"sütun başlığı": func(e ScreenElement) bool { return e.Role == "columnheader" },
		"ağaç":          func(e ScreenElement) bool { return e.Role == "treeitem" },
	} {
		if elementBy(big, fn) == nil {
			t.Fatalf("bütçede öncelikli öğe kesildi: %s", name)
		}
	}
	if screenFingerprint(big) != screenFingerprint(sc) {
		t.Fatal("bağlantı kesintisi form alanı kümesini değiştirmemeli")
	}
}

// Sunucu biçimi: yeni alanlar rapora girer (menu_path, grids, label,
// selector_candidates, stable_id); grid satırı işareti girmez.
func TestScreenReportNewFieldsJSON(t *testing.T) {
	sc := Screen{Step: "import", Frames: []ScreenFrame{}, Labels: []ScreenLabel{},
		Elements: []ScreenElement{{Frame: "0", Tag: "input", Label: "Fiş Tipi", SelectorCandidates: []string{`input[name="fisTipi"]`}, inGrid: true}},
		MenuPath: []string{"Muhasebe"}, Grids: []ScreenGrid{{Frame: "0", Rows: 500, SampleRows: 3, Columns: []string{"Hesap Kodu"}}}}
	raw, err := json.Marshal(sc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"menu_path":["Muhasebe"]`, `"rows":500`, `"sample_rows":3`, `"label":"Fiş Tipi"`, `"selector_candidates"`, `"stable_id":false`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%s yok: %s", want, raw)
		}
	}
	if strings.Contains(string(raw), "inGrid") || strings.Contains(string(raw), "prio") {
		t.Fatalf("iç alan rapora girdi: %s", raw)
	}
}
