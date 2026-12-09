package guide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

// Arayüzün kartları üründeki senaryo listesidir; yanlış firmada durmak ayrı
// bir karttır ve doğru sonucu durmaktır.
func TestDemosListed(t *testing.T) {
	for _, lang := range []string{"tr", "en"} {
		cards := Demos(lang)
		if len(cards) != len(Scenarios)+1 || cards[len(cards)-1].ID != FullTour {
			t.Fatalf("%s kartlar: %+v", lang, cards)
		}
		stops := 0
		for _, c := range cards {
			if c.Title == "" || c.Explain == "" || c.Seconds == 0 {
				t.Errorf("%s eksik kart: %+v", lang, c)
			}
			if c.MustStop {
				stops++
				if c.ID != "yanlis_firma" {
					t.Errorf("durması beklenen kart: %s", c.ID)
				}
			}
		}
		if stops != 1 {
			t.Errorf("%s: yanlış firma kartı %d", lang, stops)
		}
	}
}

// Gösterinin haritası yalnız örnek Luca'yı gösterebilir: gerçek Luca'nın
// haritasıyla gösteri başlamaz.
func TestDemoSampleOnly(t *testing.T) {
	l, err := sampleluca.Start(sampleluca.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sample, err := helper.ParseMap(l.Map())
	if err != nil {
		t.Fatal(err)
	}
	if err := sampleOnly(sample, l.URL()); err != nil {
		t.Fatalf("örnek Luca reddedildi: %v", err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps", "luca.json"))
	if err != nil {
		t.Fatal(err)
	}
	published, err := helper.ParseMap(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{l.URL(), published.StartURL, "https://luca.com.tr"} {
		if err := sampleOnly(published, base); !errors.Is(err, ErrNotSample) {
			t.Errorf("gerçek Luca haritası %s ile kabul edildi: %v", base, err)
		}
	}
	// Örnek haritaya başka bir alan adı eklenirse de reddedilir.
	sample.AllowedHosts = append(sample.AllowedHosts, "luca.com.tr")
	if err := sampleOnly(sample, l.URL()); !errors.Is(err, ErrNotSample) {
		t.Errorf("başka alan adı kabul edildi: %v", err)
	}
}

// Gösteri günlük yardımcının Luca oturumuna hiç dokunmaz: kendi örnek
// Luca'sında çalışır, gerçek oturumun tarayıcısı açılmaz, ona tek istek
// gitmez.
func TestDemoLeavesRealLucaAlone(t *testing.T) {
	z, _ := dailyClosed(t, sampleluca.Options{SignedIn: true, CompanyReady: true})
	dailyLuca := z.luca
	for _, id := range []string{"fis", "yanlis_firma"} {
		d := z.play(t, id, "")
		if d.Result.Outcome != "ok" {
			t.Fatalf("%s: sonuç %+v", id, d.Result)
		}
		if z.luca == dailyLuca {
			t.Fatalf("%s: gösteri gerçek oturumun Luca'sında çalıştı", id)
		}
		if id == "fis" && z.luca.Seen().Posts != 1 {
			t.Errorf("örnek Luca'da fiş kesilmedi: %+v", z.luca.Seen())
		}
		if id == "yanlis_firma" && (!d.MustStop || z.luca.Seen().Writes != 0) {
			t.Errorf("yanlış firma: durum %+v, olan %+v", d, z.luca.Seen())
		}
		z.CloseWindow()
	}
	if o := dailyLuca.Seen(); o != (sampleluca.Seen{}) {
		t.Errorf("gerçek oturumun Luca'sına dokunuldu: %+v", o)
	}
	if z.Luca.Helper.State().Open {
		t.Error("gerçek oturumun tarayıcısı açıldı")
	}
}
