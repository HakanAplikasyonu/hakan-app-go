package guide

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

// daily günlük yardımcı: "gerçek Luca" yerine örnek Luca, görev sunucusu
// bellekte.
func daily(t *testing.T) (*watch, *sampleServer) {
	t.Helper()
	z, s := dailyClosed(t, sampleluca.Options{SignedIn: true})
	h := z.Luca.Helper
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	if err := h.EnsureSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	return z, s
}

// dailyClosed tarayıcısı daha açılmamış günlük yardımcı.
func dailyClosed(t *testing.T, a sampleluca.Options) (*watch, *sampleServer) {
	t.Helper()
	pressFast(t)
	z := newWatch(t)
	l, err := sampleluca.Start(a)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	m, err := helper.ParseMap(l.Map())
	if err != nil {
		t.Fatal(err)
	}
	o := z.Browser
	o.ProfileDir, o.PollEvery = filepath.Join(z.Dir, "profil"), 100*time.Millisecond
	o.ReadyTimeout, o.UserTimeout, o.LoginTimeout = 8*time.Second, 15*time.Second, 15*time.Second
	h := helper.New(m, o, nil)
	h.OnStep = z.EmitStep
	t.Cleanup(h.Close)
	s := &sampleServer{luca: l, status: helper.StatusQueued}
	st, err := helper.LoadLocalState(filepath.Join(z.Dir, "is"))
	if err != nil {
		t.Fatal(err)
	}
	z.Luca = helper.NewRunner(h, helper.TaskClient{T: s}, st, func() string { return sampleAgent }, z.Dir, nil)
	t.Cleanup(z.Luca.Disable)
	z.luca = l
	return z, s
}

// Luca kapalıyken "Göster": pencere açılır, kayıtlı hesapla girilir, seçilen
// ekran gezilir; hiçbir şey yazılmaz.
func TestCheckSignsInByItself(t *testing.T) {
	for _, screen := range []string{SignInScreen, "import"} {
		t.Run(screen, func(t *testing.T) {
			z, _ := dailyClosed(t, sampleluca.Options{CompanyReady: true})
			if err := z.Luca.Helper.SetCredentials(helper.Credentials{Customer: sampleluca.CustomerNo, User: sampleluca.User, Password: sampleluca.Password}); err != nil {
				t.Fatal(err)
			}
			if err := z.Start(Request{Screen: screen, Mode: helper.ShowCheck}); err != nil {
				t.Fatal(err)
			}
			d := z.wait(t)
			if d.Result.Outcome != "ok" || !z.Luca.Status().Browser.SignedIn {
				t.Fatalf("sonuç %+v, tarayıcı %+v", d.Result, z.Luca.Status().Browser)
			}
			o := z.luca.Seen()
			if o.SignIns != 1 || o.Writes+o.Uploads+o.Posts != 0 {
				t.Errorf("olan %+v", o)
			}
			got := strings.Join(z.started(), " ")
			if !strings.Contains(got, "press:session.login.submit") || strings.Contains(got, "import.open.menu") != (screen == "import") {
				t.Errorf("adımlar: %s", got)
			}
			reportClean(t, d)
		})
	}
}

// "Luca'yı aç" da kayıtlı hesapla girer; iş beklenmez.
func TestOpeningSignsIn(t *testing.T) {
	z, _ := dailyClosed(t, sampleluca.Options{})
	if err := z.Luca.Helper.SetCredentials(helper.Credentials{Customer: sampleluca.CustomerNo, User: sampleluca.User, Password: sampleluca.Password}); err != nil {
		t.Fatal(err)
	}
	if err := z.Luca.ReopenLuca(context.Background()); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); !z.Luca.Status().Browser.SignedIn; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("girilmedi: %+v", z.Luca.Status().Browser)
		}
	}
	if o := z.luca.Seen(); o.SignIns != 1 {
		t.Errorf("giriş sayısı %d", o.SignIns)
	}
}

// Kontrol biçimi bütün ekranları gezer ve hiçbir kayıt düğmesine basmaz.
func TestCheckWritesNothing(t *testing.T) {
	z, s := daily(t)
	s.hasTask = true // sırada iş var: denetim sürerken alınmamalı
	if err := z.Start(Request{Mode: helper.ShowCheck}); err != nil {
		t.Fatal(err)
	}
	z.Luca.RunOnce(context.Background())
	d := z.wait(t)
	if d.Result.Outcome != "ok" {
		t.Fatalf("sonuç %+v", d.Result)
	}
	o := z.luca.Seen()
	if o.Writes+o.Uploads+o.SelectAlls+o.Posts+o.EmptyPresses+o.Excel != 0 {
		t.Errorf("gerçek Luca'ya dokunuldu: %+v", o)
	}
	if s.status != helper.StatusQueued {
		t.Errorf("denetim sürerken görev alındı: %s", s.status)
	}
	status := map[string]string{}
	for _, it := range d.Result.Items {
		status[it.Kind+":"+it.Field] = it.State + " " + it.Reason
	}
	for k, want := range map[string]string{
		"press:import.open.menu":                  helper.StepDone,
		"press:import.open_button":                helper.StepDone,
		"press:exports.trial_balance.list_button": helper.StepDone,
		"press:import.upload_button":              helper.StepSkipped,
		"file:import.file_input":                  helper.StepSkipped,
		"press:exports.payroll.excel_button":      helper.StepSkipped,
		"press:import.after_upload.cut_button":    helper.StepSkipped,
	} {
		if !strings.HasPrefix(status[k], want) {
			t.Errorf("%s: %q, beklenen %s", k, status[k], want)
		}
	}
	// Biter bitmez günlük iş sürer.
	z.Luca.RunOnce(context.Background())
	if s.result != helper.OutcomeDone {
		t.Errorf("denetimden sonra iş yapılmadı: %q %q", s.result, s.message)
	}
}

// Gerçek biçim: onaysız görev alınmaz; onaylanınca aynı adımlarla yürür.
func TestRealAsksForApproval(t *testing.T) {
	z, s := daily(t)
	s.hasTask = true
	approval := make(chan Status, 4)
	z.Emit = func(d Status) {
		if d.Waiting == "approval" {
			approval <- d
		}
	}
	start := func() Status {
		t.Helper()
		if err := z.Start(Request{Mode: helper.ShowReal}); err != nil {
			t.Fatal(err)
		}
		select {
		case d := <-approval:
			return d
		case <-time.After(20 * time.Second):
			t.Fatal("onay istenmedi")
		}
		return Status{}
	}
	d := start()
	if r := d.Review; r == nil || r.Taxpayer != sampleluca.Taxpayer.Name || r.Files != 1 || r.Entries != 2 || !r.Writes {
		t.Fatalf("gösterilen iş %+v", d.Review)
	}
	if s.status != helper.StatusQueued {
		t.Fatal("onaydan önce görev alındı")
	}
	if err := z.Approve(false); err != nil {
		t.Fatal(err)
	}
	if d := z.wait(t); d.Result.Outcome == "ok" || s.status != helper.StatusQueued || z.luca.Seen().Writes != 0 {
		t.Fatalf("vazgeçilen iş yürüdü: %+v %s", d.Result, s.status)
	}
	if z.Luca.Polling() {
		t.Error("kapalıyken başlatılan izleme yoklamayı açık bıraktı")
	}
	// Yoklama açık olsa da onay verilmeyen iş sormadan başlamaz.
	z.Luca.RunOnce(context.Background())
	if s.status != helper.StatusQueued || z.luca.Seen().Writes != 0 {
		t.Fatal("onay verilmeyen iş sormadan başladı")
	}

	start()
	if err := z.Approve(true); err != nil {
		t.Fatal(err)
	}
	if d := z.wait(t); d.Result.Outcome != "ok" {
		t.Fatalf("sonuç %+v", d.Result)
	}
	if o := z.luca.Seen(); o.Posts != 1 || o.Uploads != 1 || s.result != helper.OutcomeDone {
		t.Errorf("olan %+v sonuç %s", o, s.result)
	}
}

// Çalışan gerçek iş günlük iptal yolundan durur: Yükle'ye basıldıysa
// "kontrol gerekli" kalır.
func TestRealStops(t *testing.T) {
	z, s := daily(t)
	s.hasTask = true
	z.Emit = func(d Status) {
		if d.Waiting == "approval" {
			go func() { _ = z.Approve(true) }()
		}
	}
	arrived := make(chan bool, 1)
	z.onStep = func(ev helper.StepEvent) {
		if ev.Key == "upload" && ev.State == helper.StepStarted {
			_ = z.Pause(true)
			arrived <- true
		}
	}
	if err := z.Start(Request{Mode: helper.ShowReal}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-arrived:
	case <-time.After(40 * time.Second):
		t.Fatalf("yüklemeye gelmedi: %v", z.started())
	}
	if err := z.Stop(); err != nil {
		t.Fatal(err)
	}
	d := z.wait(t)
	if d.Result.Outcome != "cancelled" || d.Result.Written != "uploaded" {
		t.Errorf("sonuç %+v", d.Result)
	}
	if o := z.luca.Seen(); o.Posts != 0 {
		t.Error("durdurulduktan sonra fiş kesildi")
	}
	if s.result != helper.OutcomeNeedsCheck {
		t.Errorf("sunucuya giden sonuç %q", s.result)
	}
}
