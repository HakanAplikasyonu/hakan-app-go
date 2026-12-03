package helper

// Sahte SGK İşveren Sistemi (yerel HTML) + headless Chrome ile SGK akışı.
// Gerçek SGK sayfalarına asla gidilmez. Chrome / Edge yoksa ya da -short
// verildiyse tarayıcı testleri atlanır. Bütün veriler uydurmadır.
//
// "Telefondaki kullanıcı": sahte API, yardımcı kod resmini yükleyince kodu
// yazılmış gibi döner. Yardımcı kodu çözmez; yalnızca resmi yükler.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- Sahte SGK ----------------------------------------------------------------

type fakeSGK struct {
	srv *httptest.Server

	mu sync.Mutex
	// wantCode sayfadaki güvenlik kodu; captchaWrong ilk N girişte kod hatalı.
	wantCode     string
	captchaWrong int
	user         string
	sysPass      string
	wpPass       string
	debt         bool
	logins       int
	pdfServed    int
}

func newFakeSGK(t *testing.T) *fakeSGK {
	t.Helper()
	f := &fakeSGK{wantCode: "7K2P9", user: "isveren1", sysPass: "sahte-sistem", wpPass: "sahte-isyeri"}
	mux := http.NewServeMux()
	mux.HandleFunc("/IsverenSistemi", f.loginPage)
	mux.HandleFunc("/kod.png", f.captchaImage)
	mux.HandleFunc("/giris", f.login)
	mux.HandleFunc("/ana", f.home)
	mux.HandleFunc("/borcu-yoktur", f.debtPage)
	mux.HandleFunc("/borcu-yoktur/olustur", f.create)
	mux.HandleFunc("/belge.pdf", f.pdf)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func sgkPage(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, "<!doctype html><html lang=\"tr\"><head><meta charset=\"utf-8\"><title>Sahte SGK</title></head><body>%s</body></html>", body)
}

func sgkLoggedIn(r *http.Request) bool {
	c, err := r.Cookie("sgk")
	return err == nil && c.Value == "1"
}

func (f *fakeSGK) loginPage(w http.ResponseWriter, r *http.Request) {
	if sgkLoggedIn(r) {
		http.Redirect(w, r, "/ana", http.StatusFound)
		return
	}
	msg := ""
	switch r.URL.Query().Get("hata") {
	case "kod":
		msg = `<p id="kod-hatali">Güvenlik kodu hatalı.</p>`
	}
	sgkPage(w, msg+`<form id="giris" method="post" action="/giris">
<input id="kullanici" name="kullanici"><input id="sistem" name="sistem" type="password"><input id="isyeri" name="isyeri" type="password">
<img id="kod-resmi" src="/kod.png" width="120" height="40" alt="güvenlik kodu"><input id="kod" name="kod">
<button id="giris-btn" type="submit">Giriş</button></form>`)
}

func (f *fakeSGK) captchaImage(w http.ResponseWriter, _ *http.Request) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	for x := 0; x < 120; x++ {
		img.Set(x, 20, color.Black)
	}
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, img)
}

func (f *fakeSGK) login(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logins++
	if f.captchaWrong > 0 || !strings.EqualFold(r.FormValue("kod"), f.wantCode) {
		if f.captchaWrong > 0 {
			f.captchaWrong--
		}
		http.Redirect(w, r, "/IsverenSistemi?hata=kod", http.StatusFound)
		return
	}
	if r.FormValue("kullanici") != f.user || r.FormValue("sistem") != f.sysPass || r.FormValue("isyeri") != f.wpPass {
		sgkPage(w, `<p id="sifre-hatali">Kullanıcı adı veya şifre hatalı.</p>`)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "sgk", Value: "1", Path: "/"})
	http.Redirect(w, r, "/ana", http.StatusFound)
}

func (f *fakeSGK) home(w http.ResponseWriter, r *http.Request) {
	if !sgkLoggedIn(r) {
		http.Redirect(w, r, "/IsverenSistemi", http.StatusFound)
		return
	}
	sgkPage(w, `<div id="oturum">İşveren Sistemi</div><a id="menu-borcu-yoktur" href="/borcu-yoktur">e-Borcu Yoktur</a><a id="cikis" href="/IsverenSistemi">Çıkış</a>`)
}

func (f *fakeSGK) debtPage(w http.ResponseWriter, r *http.Request) {
	if !sgkLoggedIn(r) {
		http.Redirect(w, r, "/IsverenSistemi", http.StatusFound)
		return
	}
	sgkPage(w, `<div id="oturum"></div><h2 id="borcu-yoktur">e-Borcu Yoktur</h2><form method="post" action="/borcu-yoktur/olustur"><button id="olustur" type="submit">Belge oluştur</button></form>`)
}

func (f *fakeSGK) create(w http.ResponseWriter, r *http.Request) {
	if !sgkLoggedIn(r) {
		http.Redirect(w, r, "/IsverenSistemi", http.StatusFound)
		return
	}
	f.mu.Lock()
	debt := f.debt
	f.mu.Unlock()
	if debt {
		sgkPage(w, `<div id="oturum"></div><div id="borc-var">Belge verilemedi</div><p id="gerekce">`+html.EscapeString("2026/10 dönemine ait prim borcu bulunmaktadır.")+`</p>`)
		return
	}
	sgkPage(w, `<div id="oturum"></div><h2 id="borcu-yoktur">e-Borcu Yoktur</h2><a id="pdf" href="/belge.pdf">PDF indir</a>`)
}

func (f *fakeSGK) pdf(w http.ResponseWriter, r *http.Request) {
	if !sgkLoggedIn(r) {
		http.Error(w, "oturum yok", http.StatusForbidden)
		return
	}
	f.mu.Lock()
	f.pdfServed++
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/pdf")
	_, _ = w.Write([]byte("%PDF-1.4\nsahte e-Borcu Yoktur\n%%EOF\n"))
}

func fakeSGKMap(t *testing.T, base string) *SGKMap {
	t.Helper()
	m := &SGKMap{
		Name: "sgk", Version: "test-1", AllowedHosts: []string{"127.0.0.1"}, StartURL: base + "/IsverenSistemi",
		Login: SGKLoginMap{
			Form: "#giris", UserInput: "#kullanici", SystemPasswordInput: "#sistem", WorkplacePasswordInput: "#isyeri",
			CaptchaImage: "#kod-resmi", CaptchaInput: "#kod", Submit: "#giris-btn", LoggedIn: "#oturum",
			PasswordError: "#sifre-hatali", CaptchaError: "#kod-hatali",
		},
		Debt: SGKDebtMap{
			Menu: []string{"#menu-borcu-yoktur"}, Ready: "#borcu-yoktur", CreateButton: "#olustur", PDFLink: "#pdf",
			DebtFound: "#borc-var", ReasonText: "#gerekce",
		},
		Logout: LogoutMap{Button: "#cikis"},
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	return m
}

// --- Sahte HAKAN API'si --------------------------------------------------------

type fakeSGKAPI struct {
	mu       sync.Mutex
	tasks    []sgkTask
	captchas [][]byte
	code     string
	expire   bool
	results  []TaskResult
	docs     []string
	takes    int
	// offline sonuç ve belge gönderimi ağ hatası verir (denetim O6);
	// claims üstlenme sayısı.
	offline bool
	claims  int
}

func (f *fakeSGKAPI) DoJSON(_ context.Context, method, path string, in, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case method == http.MethodGet && strings.HasPrefix(path, tasksPath+"?"):
		return roundTrip(map[string]any{"items": f.tasks}, out)
	case strings.HasSuffix(path, "/claim"):
		var body map[string]string
		_ = roundTrip(in, &body)
		f.claims++
		for i := range f.tasks {
			if strings.HasSuffix(path, "/"+f.tasks[i].UUID+"/claim") {
				f.tasks[i].Status = StatusClaimed
				f.tasks[i].Agent = &TaskAgent{UUID: body["agent_uuid"]}
				return roundTrip(f.tasks[i].Task, out)
			}
		}
		return fakeErr{404, "NOT_FOUND"}
	case strings.HasSuffix(path, "/progress"):
		return nil
	case strings.HasSuffix(path, "/captcha") && method == http.MethodPost:
		var body map[string]string
		_ = roundTrip(in, &body)
		img, err := base64.StdEncoding.DecodeString(body["image_base64"])
		if err != nil {
			return fakeErr{400, "INVALID"}
		}
		f.captchas = append(f.captchas, img)
		return roundTrip(map[string]any{"uuid": fmt.Sprintf("00000000-0000-4000-8000-%012d", len(f.captchas)), "attempt": len(f.captchas)}, out)
	case strings.HasSuffix(path, "/take"):
		f.takes++
		if f.expire {
			return roundTrip(map[string]string{"status": "expired"}, out)
		}
		if f.takes%2 == 1 {
			return roundTrip(map[string]string{"status": "waiting"}, out)
		}
		return roundTrip(map[string]string{"status": "answered", "code": f.code}, out)
	case f.offline && (strings.HasSuffix(path, "/sgk-document") || strings.HasSuffix(path, "/result")):
		return errors.New("ağ yok")
	case strings.HasSuffix(path, "/sgk-document"):
		var body map[string]string
		_ = roundTrip(in, &body)
		f.docs = append(f.docs, body["content_base64"])
		f.finish(path)
		return nil
	case strings.HasSuffix(path, "/result"):
		var res TaskResult
		_ = roundTrip(in, &res)
		f.results = append(f.results, res)
		f.finish(path)
		return nil
	}
	return fakeErr{404, "NOT_FOUND"}
}

func (f *fakeSGKAPI) finish(path string) {
	for i := range f.tasks {
		if strings.Contains(path, "/"+f.tasks[i].UUID+"/") {
			f.tasks[i].Status = "done"
		}
	}
}

func (f *fakeSGKAPI) Download(context.Context, string) ([]byte, error) { return nil, errors.New("yok") }

const (
	sgkTestAgent = "c0ffee00-1111-4222-8333-444455556666"
	sgkTestEng   = "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f"
)

func sgkTestTask(id, suffix string, seq int) sgkTask {
	run := "aaaaaaaa-0000-4000-8000-000000000001"
	t := sgkTask{Task: Task{
		UUID: id, RunUUID: &run, Sequence: seq, Kind: KindSGKDebt, EngagementUUID: sgkTestEng,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti."}, Status: StatusQueued, Approved: true,
	}}
	t.SGK = &struct {
		WorkplaceUUID  string `json:"workplace_uuid"`
		RegistrySuffix string `json:"sicil_suffix"`
		Label          string `json:"label"`
	}{WorkplaceUUID: "bbbbbbbb-0000-4000-8000-00000000000" + fmt.Sprint(seq), RegistrySuffix: suffix, Label: "Merkez"}
	return t
}

func sgkTestLogin(suffix string, f *fakeSGK) SGKLogin {
	return SGKLogin{EngagementUUID: sgkTestEng, RegistrySuffix: suffix, User: f.user, SystemPassword: f.sysPass, WorkplacePassword: f.wpPass}
}

func newSGKTestRunner(t *testing.T, f *fakeSGK, api *fakeSGKAPI) *SGKRunner {
	t.Helper()
	if testing.Short() {
		t.Skip("-short: tarayıcı testi atlandı")
	}
	path, err := FindBrowser()
	if err != nil {
		t.Skip("Chrome / Edge bulunamadı: tarayıcı testi atlandı")
	}
	dir, err := os.MkdirTemp("", "hakan-sgk-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	m := fakeSGKMap(t, f.srv.URL)
	h := New(m.BrowserMap(), Options{
		ProfileDir: dir, ExecPath: path, Headless: true, NoSandbox: true,
		ReadyTimeout: 5 * time.Second, PollEvery: 100 * time.Millisecond,
	}, nil)
	t.Cleanup(h.Close)
	r := NewSGKRunner(h, m, TaskClient{T: api}, func() string { return sgkTestAgent }, func() bool { return true }, nil)
	r.CaptchaPoll = 50 * time.Millisecond
	r.CaptchaWait = 10 * time.Second
	return r
}

// Kod resmi telefona gider, yanlış kodda yeni resim; doğru kodla girilir,
// belge PDF olarak sunucuya gider.
func TestSGKFlowCaptchaAndDocument(t *testing.T) {
	f := newFakeSGK(t)
	f.captchaWrong = 1
	api := &fakeSGKAPI{code: f.wantCode, tasks: []sgkTask{sgkTestTask("11111111-0000-4000-8000-000000000001", "4821", 1)}}
	r := newSGKTestRunner(t, f, api)
	if err := r.Logins.Set([]SGKLogin{sgkTestLogin("4821", f)}); err != nil {
		t.Fatal(err)
	}
	r.RunOnce(context.Background())

	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.captchas) != 2 {
		t.Fatalf("code images uploaded: %d", len(api.captchas))
	}
	for _, img := range api.captchas {
		if !bytes.HasPrefix(img, []byte("\x89PNG")) || len(img) > sgkMaxCaptchaBytes {
			t.Fatalf("code image is not a small PNG (%d bytes)", len(img))
		}
	}
	if len(api.docs) != 1 || len(api.results) != 0 {
		t.Fatalf("docs=%d results=%+v", len(api.docs), api.results)
	}
	pdf, _ := base64.StdEncoding.DecodeString(api.docs[0])
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("document %q", pdf)
	}
	if st := r.Status(); len(st.Recent) != 1 || st.Recent[0].Outcome != OutcomeDone {
		t.Fatalf("recent %+v", st.Recent)
	}
}

// Şifre hatalı: tek deneme; aynı işyerinin sonraki görevi girişe hiç
// gitmeden "SGK_WRONG_PASSWORD" ile biter; kabuğa işaret gider.
func TestSGKWrongPasswordSingleAttempt(t *testing.T) {
	f := newFakeSGK(t)
	api := &fakeSGKAPI{code: f.wantCode, tasks: []sgkTask{
		sgkTestTask("11111111-0000-4000-8000-000000000002", "4821", 1),
		sgkTestTask("11111111-0000-4000-8000-000000000003", "4821", 2),
	}}
	r := newSGKTestRunner(t, f, api)
	var rejected []string
	r.OnReject = func(eng, suffix string) { rejected = append(rejected, eng+"/"+suffix) }
	l := sgkTestLogin("4821", f)
	l.SystemPassword = "eski-sahte"
	if err := r.Logins.Set([]SGKLogin{l}); err != nil {
		t.Fatal(err)
	}
	r.RunOnce(context.Background())

	f.mu.Lock()
	logins := f.logins
	f.mu.Unlock()
	if logins != 1 {
		t.Fatalf("SGK login attempts = %d, want 1", logins)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.results) != 2 {
		t.Fatalf("results %+v", api.results)
	}
	for _, res := range api.results {
		if res.Outcome != OutcomeFailed || res.ErrorCode != CodeSGKWrongPassword {
			t.Fatalf("result %+v", res)
		}
	}
	if len(rejected) != 1 || rejected[0] != sgkTestEng+"/4821" {
		t.Fatalf("rejected %v", rejected)
	}
	if info := r.Logins.Info(); len(info) != 1 || !info[0].Rejected {
		t.Fatalf("login info %+v", info)
	}
}

// SGK borç gösterdi: gerekçe metni korunur, belge gönderilmez.
func TestSGKDebtFoundKeepsReason(t *testing.T) {
	f := newFakeSGK(t)
	f.debt = true
	api := &fakeSGKAPI{code: f.wantCode, tasks: []sgkTask{sgkTestTask("11111111-0000-4000-8000-000000000004", "4821", 1)}}
	r := newSGKTestRunner(t, f, api)
	if err := r.Logins.Set([]SGKLogin{sgkTestLogin("4821", f)}); err != nil {
		t.Fatal(err)
	}
	r.RunOnce(context.Background())
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.results) != 1 || api.results[0].ErrorCode != CodeSGKDebtFound || !strings.Contains(api.results[0].ErrorMessage, "prim borcu") {
		t.Fatalf("results %+v", api.results)
	}
	if len(api.docs) != 0 || f.pdfServed != 0 {
		t.Fatalf("document sent despite debt")
	}
}

// Kod zamanında yazılmadı: sunucu görevi bitirdi; yardımcı sonuç göndermez.
func TestSGKCaptchaExpiredStops(t *testing.T) {
	f := newFakeSGK(t)
	api := &fakeSGKAPI{expire: true, tasks: []sgkTask{sgkTestTask("11111111-0000-4000-8000-000000000005", "4821", 1)}}
	r := newSGKTestRunner(t, f, api)
	if err := r.Logins.Set([]SGKLogin{sgkTestLogin("4821", f)}); err != nil {
		t.Fatal(err)
	}
	r.RunOnce(context.Background())
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.results) != 0 || len(api.docs) != 0 || len(api.captchas) != 1 {
		t.Fatalf("results=%+v docs=%d captchas=%d", api.results, len(api.docs), len(api.captchas))
	}
	if f.logins != 0 {
		t.Fatalf("form submitted without a code")
	}
}

// --- Tarayıcısız testler --------------------------------------------------------

func TestDefaultSGKMapIsPlaceholder(t *testing.T) {
	m, err := DefaultSGKMap()
	if err != nil {
		t.Fatal(err)
	}
	if !m.Placeholder || m.Verified || m.StartURL != "https://uyg.sgk.gov.tr/IsverenSistemi" || !hostAllowed(m.AllowedHosts, "uyg.sgk.gov.tr") {
		t.Fatalf("map %+v", m)
	}
	if hostAllowed(m.AllowedHosts, "ornek.com") {
		t.Fatal("foreign host allowed")
	}
}

// Placeholder haritayla görev alınmaz.
func TestSGKPlaceholderTakesNothing(t *testing.T) {
	m, err := DefaultSGKMap()
	if err != nil {
		t.Fatal(err)
	}
	api := &fakeSGKAPI{tasks: []sgkTask{sgkTestTask("11111111-0000-4000-8000-000000000006", "4821", 1)}}
	r := NewSGKRunner(New(m.BrowserMap(), Options{}, nil), m, TaskClient{T: api}, func() string { return sgkTestAgent }, nil, nil)
	r.RunOnce(context.Background())
	if api.tasks[0].Status != StatusQueued || !strings.Contains(r.Status().Note, "haritası") {
		t.Fatalf("task %s note %q", api.tasks[0].Status, r.Status().Note)
	}
}

// Denetim O6: SGK sonucu ağ hatasında kaybolmaz; yerel kuyruktan
// gönderilir, görev (SGK girişi ve telefona kod bildirimi) yeniden
// çalışmaz.
func TestSGKResultQueuedWhenOffline(t *testing.T) {
	ctx := context.Background()
	f := newFakeSGK(t)
	api := &fakeSGKAPI{offline: true, tasks: []sgkTask{sgkTestTask("11111111-0000-4000-8000-000000000009", "4821", 1)}}
	m := fakeSGKMap(t, f.srv.URL)
	r := NewSGKRunner(New(m.BrowserMap(), Options{}, nil), m, TaskClient{T: api}, func() string { return sgkTestAgent }, nil, nil)
	st, _ := LoadLocalState(t.TempDir())
	r.State = st
	// Bu bilgisayarda giriş kayıtlı değil: tarayıcı açılmadan sonuç
	// gönderilir; ağ yok, sonuç kuyruğa yazılır.
	r.RunOnce(ctx)
	if len(st.Outbox()) != 1 || len(api.results) != 0 || api.claims != 1 {
		t.Fatalf("outbox=%d results=%d claims=%d", len(st.Outbox()), len(api.results), api.claims)
	}
	r.RunOnce(ctx)
	if api.claims != 1 || !strings.Contains(r.Status().LastError, "gönderilemedi") {
		t.Fatalf("kuyruk boşalmadan görev yeniden alınmamalı: claims=%d %q", api.claims, r.Status().LastError)
	}
	api.offline = false
	r.RunOnce(ctx)
	if len(st.Outbox()) != 0 || len(api.results) != 1 || api.results[0].ErrorCode != CodeSGKNoLogin || api.claims != 1 {
		t.Fatalf("outbox=%d results=%+v claims=%d", len(st.Outbox()), api.results, api.claims)
	}
}

func TestSGKLoginsRules(t *testing.T) {
	s := NewSGKLogins()
	good := SGKLogin{EngagementUUID: strings.ToUpper(sgkTestEng), RegistrySuffix: "4821", User: "isveren1", SystemPassword: "a", WorkplacePassword: "b"}
	for _, bad := range []SGKLogin{
		{EngagementUUID: "yok", RegistrySuffix: "4821", User: "u", SystemPassword: "a", WorkplacePassword: "b"},
		{EngagementUUID: sgkTestEng, RegistrySuffix: "48", User: "u", SystemPassword: "a", WorkplacePassword: "b"},
		{EngagementUUID: sgkTestEng, RegistrySuffix: "4821", User: "u", SystemPassword: "a"},
	} {
		if err := s.Set([]SGKLogin{bad}); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	if err := s.Set([]SGKLogin{good}); err != nil {
		t.Fatal(err)
	}
	if _, ok, rej := s.Get(sgkTestEng, "4821"); !ok || rej {
		t.Fatalf("get ok=%v rejected=%v", ok, rej)
	}
	s.Reject(sgkTestEng, "4821")
	// Same values again (app restart push): still rejected.
	if err := s.Set([]SGKLogin{good}); err != nil {
		t.Fatal(err)
	}
	if _, _, rej := s.Get(sgkTestEng, "4821"); !rej {
		t.Fatal("rejection dropped for the same password")
	}
	// The user saved a new password: tried again.
	good.SystemPassword = "yeni"
	if err := s.Set([]SGKLogin{good}); err != nil {
		t.Fatal(err)
	}
	if _, _, rej := s.Get(sgkTestEng, "4821"); rej {
		t.Fatal("new password still rejected")
	}
	// The shell's stored flag survives a restart.
	good.Rejected = true
	_ = s.Set([]SGKLogin{good})
	if _, _, rej := s.Get(sgkTestEng, "4821"); !rej {
		t.Fatal("stored rejection ignored")
	}
	// Values never show in text.
	if txt := fmt.Sprintf("%v %+v %#v", good, good, good); strings.Contains(txt, "yeni") || strings.Contains(txt, "isveren1") {
		t.Fatalf("login printed: %s", txt)
	}
	raw, _ := json.Marshal(s.Info())
	if strings.Contains(string(raw), "yeni") {
		t.Fatalf("info has a value: %s", raw)
	}
}

func TestSGKEligible(t *testing.T) {
	a := sgkTestTask("11111111-0000-4000-8000-00000000000a", "4821", 2)
	b := sgkTestTask("11111111-0000-4000-8000-00000000000b", "7730", 1)
	unapproved := sgkTestTask("11111111-0000-4000-8000-00000000000c", "9001", 3)
	unapproved.Approved = false
	luca := sgkTestTask("11111111-0000-4000-8000-00000000000d", "9002", 4)
	luca.Kind = KindBulkExport
	mine := sgkTestTask("11111111-0000-4000-8000-00000000000e", "9003", 5)
	mine.Status, mine.Agent = StatusWaitingUser, &TaskAgent{UUID: sgkTestAgent}
	got := sgkEligible([]sgkTask{a, b, unapproved, luca, mine}, sgkTestAgent)
	if len(got) != 3 || got[0].UUID != mine.UUID || got[1].UUID != b.UUID || got[2].UUID != a.UUID {
		t.Fatalf("eligible %+v", got)
	}
}
