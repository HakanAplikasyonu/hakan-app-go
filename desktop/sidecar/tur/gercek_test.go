package tur

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/ornek"
)

// gunluk günlük yardımcı: "gerçek Luca" yerine örnek Luca, görev sunucusu
// bellekte.
func gunluk(t *testing.T) (*izle, *ornekSunucu) {
	t.Helper()
	z, s := gunlukKapali(t, ornek.Ayar{GirisAcik: true})
	h := z.Luca.Helper
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	if err := h.EnsureSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	return z, s
}

// gunlukKapali tarayıcısı daha açılmamış günlük yardımcı.
func gunlukKapali(t *testing.T, a ornek.Ayar) (*izle, *ornekSunucu) {
	t.Helper()
	hizliBas(t)
	z := yeni(t)
	l, err := ornek.Baslat(a)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Kapat)
	m, err := helper.ParseMap(l.Harita())
	if err != nil {
		t.Fatal(err)
	}
	o := z.Opts
	o.ProfileDir, o.PollEvery = filepath.Join(z.Dir, "profil"), 100*time.Millisecond
	o.ReadyTimeout, o.UserTimeout, o.LoginTimeout = 8*time.Second, 15*time.Second, 15*time.Second
	h := helper.New(m, o, nil)
	h.OnStep = z.EmitStep
	t.Cleanup(h.Close)
	s := &ornekSunucu{luca: l, durum: helper.StatusQueued}
	st, err := helper.LoadLocalState(filepath.Join(z.Dir, "is"))
	if err != nil {
		t.Fatal(err)
	}
	z.Luca = helper.NewRunner(h, helper.TaskClient{T: s}, st, func() string { return ornekAjan }, z.Dir, nil)
	t.Cleanup(z.Luca.Disable)
	z.luca = l
	return z, s
}

// Luca kapalıyken "Göster": pencere açılır, kayıtlı hesapla girilir, seçilen
// ekran gezilir; hiçbir şey yazılmaz.
func TestKontrolKendisiGirer(t *testing.T) {
	for _, ekran := range []string{Giris, "import"} {
		t.Run(ekran, func(t *testing.T) {
			z, _ := gunlukKapali(t, ornek.Ayar{FirmaHazir: true})
			if err := z.Luca.Helper.SetCredentials(helper.Credentials{Customer: ornek.MusteriNo, User: ornek.Kullanici, Password: ornek.Parola}); err != nil {
				t.Fatal(err)
			}
			if err := z.Baslat(Istek{Screen: ekran, Mode: helper.ShowCheck}); err != nil {
				t.Fatal(err)
			}
			d := z.bekle(t)
			if d.Result.Outcome != "ok" || !z.Luca.Status().Browser.SignedIn {
				t.Fatalf("sonuç %+v, tarayıcı %+v", d.Result, z.Luca.Status().Browser)
			}
			o := z.luca.Olan()
			if o.Girisler != 1 || o.Yazma+o.Yukleme+o.FisKes != 0 {
				t.Errorf("olan %+v", o)
			}
			got := strings.Join(z.baslayan(), " ")
			if !strings.Contains(got, "press:session.login.submit") || strings.Contains(got, "import.open.menu") != (ekran == "import") {
				t.Errorf("adımlar: %s", got)
			}
		})
	}
}

// "Luca'yı aç" da kayıtlı hesapla girer; iş beklenmez.
func TestAcincaGirer(t *testing.T) {
	z, _ := gunlukKapali(t, ornek.Ayar{})
	if err := z.Luca.Helper.SetCredentials(helper.Credentials{Customer: ornek.MusteriNo, User: ornek.Kullanici, Password: ornek.Parola}); err != nil {
		t.Fatal(err)
	}
	if err := z.Luca.ReopenLuca(context.Background()); err != nil {
		t.Fatal(err)
	}
	for son := time.Now().Add(20 * time.Second); !z.Luca.Status().Browser.SignedIn; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatalf("girilmedi: %+v", z.Luca.Status().Browser)
		}
	}
	if o := z.luca.Olan(); o.Girisler != 1 {
		t.Errorf("giriş sayısı %d", o.Girisler)
	}
}

// Kontrol biçimi bütün ekranları gezer ve hiçbir kayıt düğmesine basmaz.
func TestKontrolHicbirSeyYazmaz(t *testing.T) {
	z, s := gunluk(t)
	s.varMi = true // sırada iş var: denetim sürerken alınmamalı
	if err := z.Baslat(Istek{Mode: helper.ShowCheck}); err != nil {
		t.Fatal(err)
	}
	z.Luca.RunOnce(context.Background())
	d := z.bekle(t)
	if d.Result.Outcome != "ok" {
		t.Fatalf("sonuç %+v", d.Result)
	}
	o := z.luca.Olan()
	if o.Yazma+o.Yukleme+o.PencereAcma+o.FisKes+o.Excel != 0 {
		t.Errorf("gerçek Luca'ya dokunuldu: %+v", o)
	}
	if s.durum != helper.StatusQueued {
		t.Errorf("denetim sürerken görev alındı: %s", s.durum)
	}
	durum := map[string]string{}
	for _, it := range d.Result.Items {
		durum[it.Kind+":"+it.Field] = it.State + " " + it.Reason
	}
	for k, want := range map[string]string{
		"press:import.open.menu":                  helper.StepDone,
		"press:import.open_button":                helper.StepDone,
		"press:exports.trial_balance.list_button": helper.StepDone,
		"press:import.upload_button":              helper.StepSkipped,
		"file:import.file_input":                  helper.StepSkipped,
		"press:exports.payroll.excel_button":      helper.StepSkipped,
		"press:import.after_upload.button":        helper.StepSkipped,
	} {
		if !strings.HasPrefix(durum[k], want) {
			t.Errorf("%s: %q, beklenen %s", k, durum[k], want)
		}
	}
	// Biter bitmez günlük iş sürer.
	z.Luca.RunOnce(context.Background())
	if s.sonuc != helper.OutcomeDone {
		t.Errorf("denetimden sonra iş yapılmadı: %q %q", s.sonuc, s.mesaj)
	}
}

// Gerçek biçim: onaysız görev alınmaz; onaylanınca aynı adımlarla yürür.
func TestGercekOnayIster(t *testing.T) {
	z, s := gunluk(t)
	s.varMi = true
	onay := make(chan Durum, 4)
	z.Emit = func(d Durum) {
		if d.Waiting == "approval" {
			onay <- d
		}
	}
	basla := func() Durum {
		t.Helper()
		if err := z.Baslat(Istek{Mode: helper.ShowReal}); err != nil {
			t.Fatal(err)
		}
		select {
		case d := <-onay:
			return d
		case <-time.After(20 * time.Second):
			t.Fatal("onay istenmedi")
		}
		return Durum{}
	}
	d := basla()
	if r := d.Review; r == nil || r.Taxpayer != ornek.Mukellef.Ad || r.Files != 1 || r.Entries != 2 || !r.Writes {
		t.Fatalf("gösterilen iş %+v", d.Review)
	}
	if s.durum != helper.StatusQueued {
		t.Fatal("onaydan önce görev alındı")
	}
	if err := z.Onay(false); err != nil {
		t.Fatal(err)
	}
	if d := z.bekle(t); d.Result.Outcome == "ok" || s.durum != helper.StatusQueued || z.luca.Olan().Yazma != 0 {
		t.Fatalf("vazgeçilen iş yürüdü: %+v %s", d.Result, s.durum)
	}
	if z.Luca.Polling() {
		t.Error("kapalıyken başlatılan izleme yoklamayı açık bıraktı")
	}
	// Yoklama açık olsa da onay verilmeyen iş sormadan başlamaz.
	z.Luca.RunOnce(context.Background())
	if s.durum != helper.StatusQueued || z.luca.Olan().Yazma != 0 {
		t.Fatal("onay verilmeyen iş sormadan başladı")
	}

	basla()
	if err := z.Onay(true); err != nil {
		t.Fatal(err)
	}
	if d := z.bekle(t); d.Result.Outcome != "ok" {
		t.Fatalf("sonuç %+v", d.Result)
	}
	if o := z.luca.Olan(); o.FisKes != 1 || o.Yukleme != 1 || s.sonuc != helper.OutcomeDone {
		t.Errorf("olan %+v sonuç %s", o, s.sonuc)
	}
}

// Çalışan gerçek iş günlük iptal yolundan durur: Yükle'ye basıldıysa
// "kontrol gerekli" kalır.
func TestGercekDurdur(t *testing.T) {
	z, s := gunluk(t)
	s.varMi = true
	z.Emit = func(d Durum) {
		if d.Waiting == "approval" {
			go func() { _ = z.Onay(true) }()
		}
	}
	geldi := make(chan bool, 1)
	z.onStep = func(ev helper.StepEvent) {
		if ev.Key == "yukle" && ev.State == helper.StepStarted {
			_ = z.Duraklat(true)
			geldi <- true
		}
	}
	if err := z.Baslat(Istek{Mode: helper.ShowReal}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-geldi:
	case <-time.After(40 * time.Second):
		t.Fatalf("yüklemeye gelmedi: %v", z.baslayan())
	}
	if err := z.Durdur(); err != nil {
		t.Fatal(err)
	}
	d := z.bekle(t)
	if d.Result.Outcome != "cancelled" || d.Result.Written != "uploaded" {
		t.Errorf("sonuç %+v", d.Result)
	}
	if o := z.luca.Olan(); o.FisKes != 0 {
		t.Error("durdurulduktan sonra fiş kesildi")
	}
	if s.sonuc != helper.OutcomeNeedsCheck {
		t.Errorf("sunucuya giden sonuç %q", s.sonuc)
	}
}
