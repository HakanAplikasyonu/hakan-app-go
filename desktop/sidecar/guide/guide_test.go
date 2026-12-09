package guide

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

// watch testin gösterisi: olaylar toplanır, pencere başsız açılır.
type watch struct {
	*Guide
	mu     sync.Mutex
	events []helper.StepEvent
	onStep func(helper.StepEvent)
	// luca son açılan örnek Luca.
	luca *sampleluca.Luca
	// shot kırılan testin ekranı alındı.
	shot bool
}

func newWatch(t *testing.T) *watch {
	t.Helper()
	path, err := helper.FindBrowser()
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("CI'da tarayıcı yok")
		}
		t.Skip("Chrome/Edge yok")
	}
	z := &watch{Guide: &Guide{Dir: t.TempDir(), Browser: helper.Options{ExecPath: path, Headless: true, NoSandbox: true}}}
	z.onSample = func(l *sampleluca.Luca) { z.luca = l }
	z.EmitStep = func(ev helper.StepEvent) {
		z.mu.Lock()
		z.events = append(z.events, ev)
		fn := z.onStep
		z.mu.Unlock()
		if fn != nil {
			fn(ev)
		}
	}
	t.Cleanup(z.Close)
	// Kapanmadan önce (Cleanup sondan başa çalışır): test kırıldıysa ekran.
	t.Cleanup(func() { z.snapshot(t) })
	return z
}

// ShotsEnv verilirse kırılan testin tarayıcı ekranı ve adımları oraya yazılır
// (CI artefaktı). Ekran örnek Luca'dır: uydurma veri.
const ShotsEnv = "HAKAN_SCENARIO_SHOTS"

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// snapshot kırılan testin son ekranı ve adım kaydı; testte bir kez.
func (z *watch) snapshot(t *testing.T) {
	dir := os.Getenv(ShotsEnv)
	z.mu.Lock()
	done := z.shot
	z.shot = true
	z.mu.Unlock()
	if dir == "" || done || !t.Failed() {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("ekran klasörü: %v", err)
		return
	}
	name := filepath.Join(dir, strings.Trim(unsafeName.ReplaceAllString(t.Name(), "_"), "_"))
	var log strings.Builder
	z.mu.Lock()
	for _, ev := range z.events {
		fmt.Fprintf(&log, "%s %-8s %s", ev.At.Format("15:04:05.000"), ev.State, ev.Key)
		if ev.Saw != "" {
			fmt.Fprintf(&log, " | görülen: %s", ev.Saw)
		}
		log.WriteString("\n")
	}
	z.mu.Unlock()
	_ = os.WriteFile(name+".txt", []byte(log.String()), 0o644)
	z.Guide.mu.Lock()
	h := z.Guide.h
	z.Guide.mu.Unlock()
	if h == nil {
		t.Logf("ekran yok: tarayıcı açılmadı")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	img, err := h.Snapshot(ctx)
	if err != nil {
		t.Logf("ekran alınamadı: %v", err)
		return
	}
	if err := os.WriteFile(name+".png", img, 0o644); err != nil {
		t.Logf("ekran yazılamadı: %v", err)
		return
	}
	t.Logf("kırılan adımın ekranı: %s.png", name)
}

func pressFast(t *testing.T) {
	old := dwells["normal"]
	dwells["normal"] = 0
	t.Cleanup(func() { dwells["normal"] = old })
}

func (z *watch) play(t *testing.T, id, screen string) Status {
	t.Helper()
	if err := z.Start(Request{Scenario: id, Screen: screen, Mode: helper.ShowDemo, Lang: "tr"}); err != nil {
		t.Fatal(err)
	}
	return z.wait(t)
}

func (z *watch) wait(t *testing.T) Status {
	t.Helper()
	select {
	case <-z.done:
	case <-time.After(90 * time.Second):
		t.Fatalf("gösteri bitmedi; son adımlar: %v", z.started())
	}
	return z.Status()
}

func (z *watch) started() []string {
	z.mu.Lock()
	defer z.mu.Unlock()
	var out []string
	for _, ev := range z.events {
		if ev.State == helper.StepStarted {
			out = append(out, ev.Key)
		}
	}
	return out
}

// Kullanıcının izlediği adımlar plandakilerin aynısıdır; testte çalışmayan
// iş üründe de yoktur.
func TestScenariosFollowPlan(t *testing.T) {
	pressFast(t)
	all := []Scenario{}
	all = append(all, Scenarios...)
	full, _ := scenario(FullTour, "")
	for _, s := range append(all, full) {
		t.Run(s.ID, func(t *testing.T) {
			z := newWatch(t)
			d := z.play(t, s.ID, "")
			got := z.started()
			if d.Result.Outcome != "ok" {
				t.Errorf("sonuç %s: %s", d.Result.Outcome, d.Result.Message)
			}
			if a, b := strings.Join(got, "\n"), strings.Join(s.Plan, "\n"); a != b {
				t.Errorf("çıkan adımlar:\n%s\n\nplan:\n%s", a, b)
			}
			z.proof(t, s.ID)
			reportClean(t, d)
			for _, it := range d.Result.Items {
				if it.State == helper.StepSkipped || (it.State == helper.StepStopped && !s.MustStop) {
					t.Errorf("olmadı: %+v", it)
				}
			}
		})
	}
}

// proof örnek Luca'da gerçekten olan.
func (z *watch) proof(t *testing.T, id string) {
	o := z.luca.Seen()
	wait := func(name string, got, want int) {
		if got != want {
			t.Errorf("%s: %d, beklenen %d", name, got, want)
		}
	}
	switch id {
	case "baglan":
		wait("giriş", o.SignIns, 1)
	case "fis", "web", FullTour:
		wait("yükleme", o.Uploads, 1)
		wait("tümünü seç", o.SelectAlls, 1)
		wait("fiş kes", o.Posts, 1)
		wait("boş basış", o.EmptyPresses, 0)
	case "rapor":
		wait("excel", o.Excel, 1)
		wait("yazma", o.Writes, 0)
	case "firma", "yanlis_firma", "klasor":
		wait("yazma", o.Writes, 0)
	}
}

func TestSingleScreen(t *testing.T) {
	pressFast(t)
	for _, p := range Parts {
		t.Run(p.id, func(t *testing.T) {
			z := newWatch(t)
			if d := z.play(t, FullTour, p.id); d.Result.Outcome != "ok" {
				t.Errorf("sonuç %s: %s\n%v", d.Result.Outcome, d.Result.Message, z.started())
			}
		})
	}
}

// Örnek Luca bozulunca senaryo durur ve "oldu" demez.
func TestBrokenLucaStops(t *testing.T) {
	pressFast(t)
	for _, c := range []struct {
		name    string
		breakIt func(*sampleluca.Options)
		written string
		posts   int
	}{
		{"listede bekleyen fiş var", func(a *sampleluca.Options) { a.Pending = true }, "uploaded", 0},
		{"fişler işaretlenmiyor", func(a *sampleluca.Options) { a.NoMark = true }, "uploaded", 0},
		{"sonuç yazılmıyor", func(a *sampleluca.Options) { a.NoOutcome = true }, "cut", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			z := newWatch(t)
			z.Browser.ReadyTimeout, z.Browser.UserTimeout = 4*time.Second, 5*time.Second
			z.adjust = c.breakIt
			d := z.play(t, "fis", "")
			if d.Result.Outcome != "stopped" || d.Result.Written != c.written {
				t.Errorf("sonuç %+v", d.Result)
			}
			if o := z.luca.Seen(); o.Posts != c.posts || o.Uploads != 1 {
				t.Errorf("olan %+v", o)
			}
			// Duran adım ekranda gördüğünü taşır; kopyalanan rapor taşımaz.
			reportClean(t, d)
		})
	}
}

// Sayfanın betiği geç gelirse (yavaş bağlantı, yoğun makine) öğeler ekranda
// görünür ama basış ve seçim boşa gider. Yardımcı sayfanın yüklenmesini
// bekler; beklemeden önce bu senaryo "dönem uyuşmuyor" diye duruyordu ve
// TestScenariosFollowPlan CI'da ara sıra kırılıyordu.
func TestSlowPageFollowsPlan(t *testing.T) {
	pressFast(t)
	z := newWatch(t)
	z.adjust = func(a *sampleluca.Options) { a.SlowPage = 600 * time.Millisecond }
	if d := z.play(t, "web", ""); d.Result.Outcome != "ok" {
		t.Fatalf("sonuç %s: %s\n%v", d.Result.Outcome, d.Result.Message, z.started())
	}
	z.proof(t, "web")
}

func TestPauseNextStop(t *testing.T) {
	pressFast(t)
	z := newWatch(t)
	paused := make(chan string, 32)
	z.onStep = func(ev helper.StepEvent) {
		if ev.State == helper.StepPaused {
			paused <- ev.Key
		}
		if ev.Key == "press:import.open_button" && ev.State == helper.StepStarted {
			_ = z.Pause(true)
		}
	}
	if err := z.Start(Request{Scenario: "fis", Mode: helper.ShowDemo}); err != nil {
		t.Fatal(err)
	}
	if err := z.Start(Request{Scenario: "fis", Mode: helper.ShowDemo}); err != ErrBusy {
		t.Errorf("ikinci gösteri: %v", err)
	}
	for _, want := range []string{"press:import.open_button", "file:import.file_input", "press:import.upload_button", "upload"} {
		select {
		case got := <-paused:
			if got != want {
				t.Fatalf("durulan adım %s, beklenen %s", got, want)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("%s adımında durmadı", want)
		}
		if !z.Status().Paused {
			t.Fatal("durum duraklatıldı demiyor")
		}
		if want != "upload" {
			if err := z.Next(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := z.Stop(); err != nil {
		t.Fatal(err)
	}
	d := z.Status()
	if d.Active || d.Result.Outcome != "cancelled" || d.Result.Written != "uploaded" {
		t.Errorf("durdurunca %+v", d.Result)
	}
	// Yükle'ye basıldı; isteğin örnek Luca'ya varması bir an sürebilir.
	for end := time.Now().Add(5 * time.Second); z.luca.Seen().Uploads == 0 && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	if o := z.luca.Seen(); o.Uploads != 1 || o.Posts != 0 {
		t.Errorf("olan %+v", o)
	}
	if !d.WindowOpen {
		t.Error("pencere bakılsın diye açık kalmalı")
	}
	z.CloseWindow()
	if z.Status().WindowOpen {
		t.Error("pencere kapanmadı")
	}
	if es, _ := os.ReadDir(z.Dir + "/gosteri"); len(es) != 0 {
		t.Errorf("geçici klasör kaldı: %v", es)
	}
}

// Çıkan her yazı iki dilde vardır; vergi numarası maskelidir.
func TestTextsComplete(t *testing.T) {
	tr, en := LoadTexts("tr"), LoadTexts("en-US")
	needed := map[string]bool{"screen." + SignInScreen: true}
	for _, p := range Parts {
		for _, k := range p.plan {
			needed[k] = true
		}
	}
	for _, s := range Scenarios {
		needed["scenario."+s.ID] = true
		for _, k := range s.Plan {
			needed[k] = true
		}
	}
	for _, b := range []string{"mode.demo", "mode.check", "mode.real", "end.ok", "end.stopped", "end.cancelled", "end.closed", "scenario." + FullTour} {
		needed[b] = true
	}
	l, err := sampleluca.Start(sampleluca.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	m, err := helper.ParseMap(l.Map())
	if err != nil {
		t.Fatal(err)
	}
	// Sunucunun gönderdiği gerçek Luca tanımı (#1079: panelde ham anahtar
	// görünmesin).
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps", "luca.json"))
	if err != nil {
		t.Fatal(err)
	}
	published, err := helper.ParseMap(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []*helper.Map{m, published} {
		for _, sc := range helper.TourScreens(m) {
			needed["screen."+sc.Name] = true
		}
		for _, k := range helper.TourKeys(m) {
			needed[k] = true
		}
	}
	for k := range needed {
		if tr[k].Title == "" || en[k].Title == "" {
			t.Errorf("metni eksik: %s", k)
		}
	}
	for k := range tr {
		if en[k].Title == "" || (tr[k].Explain == "") != (en[k].Explain == "") {
			t.Errorf("diller ayrı: %s", k)
		}
	}
	raw, _ := json.Marshal([]Texts{tr, en})
	if strings.Contains(string(raw), "—") {
		t.Error("metinde uzun çizgi var")
	}
}
