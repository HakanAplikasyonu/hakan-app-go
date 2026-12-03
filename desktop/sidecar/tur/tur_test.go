package tur

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/ornek"
)

// izle testin gösterisi: olaylar toplanır, pencere başsız açılır.
type izle struct {
	*Tur
	mu     sync.Mutex
	olay   []helper.StepEvent
	onStep func(helper.StepEvent)
}

func yeni(t *testing.T) *izle {
	t.Helper()
	path, err := helper.FindBrowser()
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("CI'da tarayıcı yok")
		}
		t.Skip("Chrome/Edge yok")
	}
	z := &izle{}
	z.Tur = &Tur{Dir: t.TempDir(), Opts: helper.Options{ExecPath: path, Headless: true, NoSandbox: true}}
	z.EmitStep = func(ev helper.StepEvent) {
		z.mu.Lock()
		z.olay = append(z.olay, ev)
		fn := z.onStep
		z.mu.Unlock()
		if fn != nil {
			fn(ev)
		}
	}
	t.Cleanup(z.Kapat)
	return z
}

func hizliBas(t *testing.T) {
	eski := hizlar["normal"]
	hizlar["normal"] = 0
	t.Cleanup(func() { hizlar["normal"] = eski })
}

func (z *izle) oyna(t *testing.T, id, ekran string) Durum {
	t.Helper()
	if err := z.Baslat(Istek{Scenario: id, Screen: ekran, Mode: helper.ShowDemo, Lang: "tr"}); err != nil {
		t.Fatal(err)
	}
	return z.bekle(t)
}

func (z *izle) bekle(t *testing.T) Durum {
	t.Helper()
	select {
	case <-z.done:
	case <-time.After(90 * time.Second):
		t.Fatalf("gösteri bitmedi; son adımlar: %v", z.baslayan())
	}
	return z.Durum()
}

func (z *izle) baslayan() []string {
	z.mu.Lock()
	defer z.mu.Unlock()
	var out []string
	for _, ev := range z.olay {
		if ev.State == helper.StepStarted {
			out = append(out, ev.Key)
		}
	}
	return out
}

// Kullanıcının izlediği adımlar plandakilerin aynısıdır; testte çalışmayan
// senaryo kartlarda da yoktur (liste tek yerden: Senaryolar, Parcalar).
func TestSenaryolarPlanaUyar(t *testing.T) {
	hizliBas(t)
	hepsi := []Senaryo{}
	hepsi = append(hepsi, Senaryolar...)
	tam, _ := senaryo(TamTur, "")
	for _, s := range append(hepsi, tam) {
		t.Run(s.Kimlik, func(t *testing.T) {
			z := yeni(t)
			d := z.oyna(t, s.Kimlik, "")
			got := z.baslayan()
			if d.Result.Outcome != "ok" {
				t.Errorf("sonuç %s: %s", d.Result.Outcome, d.Result.Message)
			}
			if a, b := strings.Join(got, "\n"), strings.Join(s.Plan, "\n"); a != b {
				t.Errorf("çıkan adımlar:\n%s\n\nplan:\n%s", a, b)
			}
			z.kanit(t, s.Kimlik)
			for _, it := range d.Result.Items {
				if it.State == helper.StepSkipped || (it.State == helper.StepStopped && !s.Dur) {
					t.Errorf("olmadı: %+v", it)
				}
			}
			if k, _ := z.Kartlar("tr"); s.Kimlik == k[0].ID && k[0].LastOK == nil {
				t.Error("son başarı yazılmadı")
			}
		})
	}
}

// kanit örnek Luca'da gerçekten olan.
func (z *izle) kanit(t *testing.T, id string) {
	o := z.luca.Olan()
	bekle := func(ad string, got, want int) {
		if got != want {
			t.Errorf("%s: %d, beklenen %d", ad, got, want)
		}
	}
	switch id {
	case "baglan":
		bekle("giriş", o.Girisler, 1)
	case "fis", "web", TamTur:
		bekle("yükleme", o.Yukleme, 1)
		bekle("pencere", o.PencereAcma, 1)
		bekle("fiş kes", o.FisKes, 1)
		bekle("erken basış", o.ErkenBasis, 0)
	case "rapor":
		bekle("excel", o.Excel, 1)
		bekle("yazma", o.Yazma, 0)
	case "firma", "yanlis_firma", "klasor":
		bekle("yazma", o.Yazma, 0)
	}
}

func TestTekEkran(t *testing.T) {
	hizliBas(t)
	for _, p := range Parcalar {
		t.Run(p.kimlik, func(t *testing.T) {
			z := yeni(t)
			if d := z.oyna(t, TamTur, p.kimlik); d.Result.Outcome != "ok" {
				t.Errorf("sonuç %s: %s\n%v", d.Result.Outcome, d.Result.Message, z.baslayan())
			}
		})
	}
}

// Örnek Luca bozulunca senaryo durur ve "oldu" demez.
func TestBozukLucadaDurur(t *testing.T) {
	hizliBas(t)
	for _, c := range []struct {
		ad      string
		boz     func(*ornek.Ayar)
		yazilan string
		fisKes  int
	}{
		{"pencere açılmıyor", func(a *ornek.Ayar) { a.PencereYok = true }, "uploaded", 0},
		{"fiş listeye düşmüyor", func(a *ornek.Ayar) { a.FisYok = true }, "cut", 1},
		{"dengesiz", func(a *ornek.Ayar) { a.Dengesiz = true }, "uploaded", 0},
	} {
		t.Run(c.ad, func(t *testing.T) {
			z := yeni(t)
			z.Opts.ReadyTimeout, z.Opts.UserTimeout = 4*time.Second, 5*time.Second
			z.boz = c.boz
			d := z.oyna(t, "fis", "")
			if d.Result.Outcome != "stopped" || d.Result.Written != c.yazilan {
				t.Errorf("sonuç %+v", d.Result)
			}
			if o := z.luca.Olan(); o.FisKes != c.fisKes || o.Yukleme != 1 {
				t.Errorf("olan %+v", o)
			}
			if k, _ := z.Kartlar("tr"); k[2].LastOK != nil {
				t.Error("başarısız gösterim son başarı sayıldı")
			}
		})
	}
}

func TestDuraklatSonrakiDurdur(t *testing.T) {
	hizliBas(t)
	z := yeni(t)
	durdu := make(chan string, 32)
	z.onStep = func(ev helper.StepEvent) {
		if ev.State == helper.StepPaused {
			durdu <- ev.Key
		}
		if ev.Key == "press:import.open_button" && ev.State == helper.StepStarted {
			_ = z.Duraklat(true)
		}
	}
	if err := z.Baslat(Istek{Scenario: "fis", Mode: helper.ShowDemo}); err != nil {
		t.Fatal(err)
	}
	if err := z.Baslat(Istek{Scenario: "fis", Mode: helper.ShowDemo}); err != ErrSuruyor {
		t.Errorf("ikinci gösteri: %v", err)
	}
	for _, want := range []string{"press:import.open_button", "file:import.file_input", "press:import.upload_button", "yukle"} {
		select {
		case got := <-durdu:
			if got != want {
				t.Fatalf("durulan adım %s, beklenen %s", got, want)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("%s adımında durmadı", want)
		}
		if !z.Durum().Paused {
			t.Fatal("durum duraklatıldı demiyor")
		}
		if want != "yukle" {
			if err := z.Sonraki(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := z.Durdur(); err != nil {
		t.Fatal(err)
	}
	d := z.Durum()
	if d.Active || d.Result.Outcome != "cancelled" || d.Result.Written != "uploaded" {
		t.Errorf("durdurunca %+v", d.Result)
	}
	if o := z.luca.Olan(); o.Yukleme != 1 || o.FisKes != 0 {
		t.Errorf("olan %+v", o)
	}
	if !d.WindowOpen {
		t.Error("pencere bakılsın diye açık kalmalı")
	}
	z.PencereyiKapat()
	if z.Durum().WindowOpen {
		t.Error("pencere kapanmadı")
	}
	if es, _ := os.ReadDir(z.Dir + "/gosteri"); len(es) != 0 {
		t.Errorf("geçici klasör kaldı: %v", es)
	}
}

// Çıkan her yazı iki dilde vardır; vergi numarası maskelidir.
func TestMetinlerTamam(t *testing.T) {
	tr, en := Metinler("tr"), Metinler("en-US")
	gerek := map[string]bool{}
	tam, _ := senaryo(TamTur, "")
	hepsi := []Senaryo{tam}
	for _, s := range append(hepsi, Senaryolar...) {
		gerek["senaryo."+s.Kimlik] = true
		for _, k := range s.Plan {
			gerek[k] = true
		}
	}
	for _, p := range Parcalar {
		gerek["ekran."+p.kimlik] = true
	}
	for _, b := range []string{"bicim.gosterim", "bicim.kontrol", "bicim.gercek", "bitti.ok", "bitti.stopped", "bitti.cancelled", "bitti.closed"} {
		gerek[b] = true
	}
	l, err := ornek.Baslat(ornek.Ayar{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Kapat()
	m, err := helper.ParseMap(l.Harita())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range helper.TourKeys(m) {
		gerek[k] = true
	}
	for k := range gerek {
		if tr[k].Title == "" || en[k].Title == "" {
			t.Errorf("metni eksik: %s", k)
		}
	}
	for k := range tr {
		if en[k].Title == "" || (tr[k].Explain == "") != (en[k].Explain == "") {
			t.Errorf("diller ayrı: %s", k)
		}
	}
	raw, _ := json.Marshal([]Metin{tr, en})
	if strings.Contains(string(raw), "—") {
		t.Error("metinde uzun çizgi var")
	}
}
