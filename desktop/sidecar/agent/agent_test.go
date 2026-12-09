package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI, HAKAN API'nin ajanın kullandığı uçlarını taklit eder; zarf
// biçimi backend'deki gibi.
type fakeAPI struct {
	mu         sync.Mutex
	access     string
	refresh    string
	refreshes  int
	uploads    []string
	docs       []string       // ajan belgeleri: klasör|dosya (#780 e)
	docFolders []string       // belgelerin "folder" alanı
	docBodies  []string       // belgelerin içeriği
	reject     map[string]int // dosya adı → HTTP durum
	heartbeats int
	// disconnects: kapanırken gelen "bağlı değil" haberleri (#1034).
	disconnects []string
	lastStats   map[string]any
	orgHeader   string
	// beatBare: heartbeat'e vekil sunucu gibi zarfsız 404 döner.
	beatBare bool
	// beatGone: heartbeat'e API'nin kendi "bulunamadı" yanıtı döner.
	beatGone bool
}

func ok(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data, "meta": map[string]string{"request_id": "r"}})
}

func fail(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]string{"code": code, "message": code}, "meta": map[string]string{}})
}

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()
	tokens := func() map[string]any {
		f.access = "acc-" + time.Now().Format("150405.000000000")
		f.refresh = "ref-" + f.access
		return map[string]any{"access_token": f.access, "refresh_token": f.refresh, "token_type": "Bearer", "expires_in": 900}
	}
	authed := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			good := r.Header.Get("Authorization") == "Bearer "+f.access && f.access != ""
			// Yalnızca ofis uçları: /v1/auth/me başlıksız gider ve heartbeat
			// ile yarışıp değeri silmesin.
			if strings.HasPrefix(r.URL.Path, "/v1/tenant/") {
				f.orgHeader = r.Header.Get("X-Organization")
			}
			f.mu.Unlock()
			if !good {
				fail(w, 401, "UNAUTHENTICATED")
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("POST /v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["password"] != "dogru" {
			fail(w, 401, "INVALID_CREDENTIALS")
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		ok(w, 200, tokens())
	})
	mux.HandleFunc("POST /v1/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		defer f.mu.Unlock()
		if in["refresh_token"] != f.refresh {
			fail(w, 401, "UNAUTHENTICATED")
			return
		}
		f.refreshes++
		ok(w, 200, tokens())
	})
	mux.HandleFunc("GET /v1/auth/me", authed(func(w http.ResponseWriter, _ *http.Request) {
		ok(w, 200, map[string]any{"organizations": []map[string]any{{"uuid": "o-1", "slug": "atlas-ymm", "name": "Atlas YMM", "status": "active"}}})
	}))
	mux.HandleFunc("POST /v1/tenant/agents", authed(func(w http.ResponseWriter, _ *http.Request) {
		ok(w, 200, map[string]any{"uuid": "a-1", "name": "PC", "status": "online", "heartbeat_seconds": 300})
	}))
	mux.HandleFunc("POST /v1/tenant/agents/{id}/heartbeat", authed(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Stats map[string]any `json:"stats"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		f.heartbeats++
		f.lastStats = in.Stats
		bare, gone := f.beatBare, f.beatGone
		f.mu.Unlock()
		if bare {
			http.NotFound(w, r)
			return
		}
		if gone || r.PathValue("id") != "a-1" {
			fail(w, 404, "NOT_FOUND")
			return
		}
		ok(w, 200, map[string]any{"uuid": "a-1", "status": "online", "heartbeat_seconds": 300})
	}))
	mux.HandleFunc("POST /v1/tenant/agents/{id}/disconnect", authed(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.disconnects = append(f.disconnects, r.PathValue("id"))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/tenant/agents/{id}/documents", authed(func(w http.ResponseWriter, r *http.Request) {
		file, hdr, err := r.FormFile("file")
		if err != nil || r.PathValue("id") != "a-1" {
			fail(w, 404, "NOT_FOUND")
			return
		}
		body, _ := io.ReadAll(file)
		f.mu.Lock()
		f.docs = append(f.docs, r.FormValue("engagement_uuid")+"|"+hdr.Filename)
		f.docFolders = append(f.docFolders, r.FormValue("folder"))
		f.docBodies = append(f.docBodies, string(body))
		f.mu.Unlock()
		status := "imported"
		if strings.HasSuffix(hdr.Filename, ".pdf") {
			status = "needs_match"
		}
		ok(w, 201, map[string]any{"uuid": "doc-" + hdr.Filename, "kind": "payroll", "status": status, "reason": "Mükellef bulunamadı."})
	}))
	mux.HandleFunc("POST /v1/tenant/engagements/{eng}/ubl-uploads", authed(func(w http.ResponseWriter, r *http.Request) {
		file, hdr, err := r.FormFile("file")
		if err != nil {
			fail(w, 400, "VALIDATION_ERROR")
			return
		}
		_, _ = io.ReadAll(file)
		f.mu.Lock()
		st, bad := f.reject[hdr.Filename]
		if !bad {
			f.uploads = append(f.uploads, r.PathValue("eng")+"/"+hdr.Filename)
		}
		f.mu.Unlock()
		if bad {
			fail(w, st, "REJECTED")
			return
		}
		ok(w, 202, map[string]any{"uuid": "job-" + hdr.Filename, "file_name": hdr.Filename, "status": "queued"})
	}))
	return mux
}

func setup(t *testing.T) (*Runtime, *fakeAPI, *httptest.Server, *[]string) {
	t.Helper()
	api := &fakeAPI{reject: map[string]int{}}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	var mu sync.Mutex
	var events []string
	rt, err := NewRuntime(t.TempDir(), "0.1.0", func(name string, data any) {
		mu.Lock()
		defer mu.Unlock()
		b, _ := json.Marshal(data)
		events = append(events, name+" "+string(b))
	})
	if err != nil {
		t.Fatal(err)
	}
	// Döngüler geçici klasöre yazar: klasör silinmeden önce bitsinler.
	t.Cleanup(func() {
		rt.Stop()
		rt.Wait()
	})
	return rt, api, srv, &events
}

func TestLoginRegisterHeartbeat(t *testing.T) {
	rt, api, srv, events := setup(t)
	ctx := context.Background()

	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "yanlis", ""); err == nil || !strings.Contains(err.Error(), "INVALID_CREDENTIALS") {
		t.Fatalf("yanlış parola: %v", err)
	}
	orgs, err := rt.Login(ctx, srv.URL+"/v1/", "a@b.c", "dogru", "")
	if err != nil || len(orgs) != 1 || orgs[0].Slug != "atlas-ymm" {
		t.Fatalf("giriş: %v %v", orgs, err)
	}
	st, err := rt.UseOrganization(ctx, "atlas-ymm", "Ofis PC")
	if err != nil || st.AgentUUID != "a-1" || !st.Running {
		t.Fatalf("ofis seçimi: %+v %v", st, err)
	}
	defer rt.Stop()
	if _, err := rt.UseOrganization(ctx, "baska-ofis", ""); err == nil {
		t.Fatal("üye olunmayan ofis kabul edilmemeli")
	}
	// Başlangıç heartbeat'i X-Organization ile gitmeli.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && rt.Status().LastBeat == nil {
		time.Sleep(10 * time.Millisecond)
	}
	if rt.Status().LastBeat == nil {
		t.Fatalf("heartbeat gönderilmedi: %+v", rt.Status())
	}
	api.mu.Lock()
	if api.orgHeader != "atlas-ymm" {
		t.Errorf("X-Organization: %q", api.orgHeader)
	}
	// Erişim belirteci geçersizleşince istemci bir kez yenileyip tekrar dener.
	api.access = "eskimis"
	api.mu.Unlock()
	rt.Beat(ctx)
	api.mu.Lock()
	refreshes := api.refreshes
	api.mu.Unlock()
	if refreshes != 1 || rt.Status().BeatError != "" {
		t.Fatalf("yenileme: %d, hata %q", refreshes, rt.Status().BeatError)
	}
	// Yenileme belirteci kabuğa olay olarak gider (anahtar zinciri).
	rotated := 0
	for _, e := range *events {
		if strings.HasPrefix(e, "auth.rotated ") && strings.Contains(e, "ref-") {
			rotated++
		}
	}
	if rotated < 2 {
		t.Errorf("auth.rotated olayları: %v", *events)
	}

	// Yeni süreç: anahtar zincirindeki belirteçle oturum sürer.
	api.mu.Lock()
	rtok := api.refresh
	api.mu.Unlock()
	rt.Stop()
	rt2, err := NewRuntime(filepath.Dir(rt.State.path), "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rt2.Resume(ctx, rtok); err != nil {
		t.Fatalf("sürdürme: %v", err)
	}
	defer rt2.Stop()
	if !rt2.Status().Running || rt2.Status().Organization.Slug != "atlas-ymm" {
		t.Fatalf("sürdürülen durum: %+v", rt2.Status())
	}
	if err := rt2.Resume(ctx, "gecersiz"); err == nil {
		t.Fatal("geçersiz belirteç kabul edilmemeli")
	}
}

func TestWatcherUploadsSettledFilesOnce(t *testing.T) {
	rt, api, srv, events := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	rt.Client.SetOrganization("atlas-ymm")
	dir := t.TempDir()
	if _, err := rt.AddWatch("goreli/yol", "eng-1", "", ""); err == nil {
		t.Fatal("göreli yol kabul edilmemeli")
	}
	if _, err := rt.AddWatch(dir, "eng-1", "İndirilenler", "Atlas Gıda A.Ş."); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	write := func(name, body string) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	write("fatura1.xml", "<Invoice>1</Invoice>")
	write("paket.zip", "PK-zip")
	write("not.txt", "yok")
	write(".gizli.xml", "yok")
	write("bozuk.xml", "<x/>")
	api.reject["bozuk.xml"] = 415

	now := time.Now()
	rt.Watcher.Scan(ctx, now) // ilk görüş: yerleşmesi beklenir
	if len(api.uploads) != 0 {
		t.Fatalf("ilk taramada yükleme olmamalı: %v", api.uploads)
	}
	rt.Watcher.Scan(ctx, now.Add(ScanInterval))
	if len(api.uploads) != 2 {
		t.Fatalf("yüklemeler: %v", api.uploads)
	}
	// Aynı içerik başka adla: yüklenmez. Reddedilen tekrar denenmez.
	write("fatura1-kopya.xml", "<Invoice>1</Invoice>")
	for i := 2; i < 5; i++ {
		rt.Watcher.Scan(ctx, now.Add(time.Duration(i)*ScanInterval))
	}
	if len(api.uploads) != 2 {
		t.Fatalf("mükerrer yüklendi: %v", api.uploads)
	}
	rejected := 0
	for _, e := range *events {
		if strings.HasPrefix(e, "upload ") && strings.Contains(e, `"outcome":"rejected"`) {
			rejected++
		}
	}
	if rejected != 1 {
		t.Errorf("ret olayı bir kez olmalı: %v", *events)
	}

	// Henüz yazılmakta olan dosya (boyut değişiyor) beklenir.
	p := filepath.Join(dir, "yeni.xml")
	_ = os.WriteFile(p, []byte("<a>"), 0o600)
	rt.Watcher.Scan(ctx, time.Now())
	_ = os.WriteFile(p, []byte("<a>tam</a>"), 0o600)
	rt.Watcher.Scan(ctx, time.Now())
	if len(api.uploads) != 2 {
		t.Fatalf("yazılmakta olan dosya yüklendi: %v", api.uploads)
	}
	rt.Watcher.Scan(ctx, time.Now().Add(settleFor+time.Second))
	if len(api.uploads) != 3 {
		t.Fatalf("yerleşen dosya yüklenmedi: %v", api.uploads)
	}

	// Geçici hata (sunucu kapalı): sonraki taramada yeniden denenir.
	srv.Close()
	write("sonra.xml", "<Invoice>2</Invoice>")
	rt.Watcher.Scan(ctx, time.Now())
	rt.Watcher.Scan(ctx, time.Now())
	if rt.Watcher.Stats().Failed == 0 {
		t.Fatalf("geçici hata sayılmadı: %+v", rt.Watcher.Stats())
	}
	if _, done := rt.State.Seen(sha("<Invoice>2</Invoice>")); done {
		t.Fatal("başarısız yükleme kaydedilmemeli")
	}

	// Durum dosyası yeniden yüklenince klasör ve geçmiş korunur.
	st2, err := LoadState(filepath.Dir(rt.State.path))
	if err != nil || len(st2.Snapshot().Watches) != 1 || st2.UploadedCount() != 4 {
		t.Fatalf("kalıcı durum: %+v %d %v", st2.Snapshot(), st2.UploadedCount(), err)
	}
	info, _ := os.Stat(rt.State.path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("durum dosyası izni: %v", info.Mode().Perm())
	}
	// Klasör başına etkinlik (#206): son yükleme, okunur hata listesi, ad.
	view := rt.Status().Watches
	if len(view) != 1 || view[0].TaxpayerTitle != "Atlas Gıda A.Ş." {
		t.Fatalf("izlenen klasör görünümü: %+v", view)
	}
	act := view[0].Activity
	if act.Uploaded != 3 || act.LastUploadAt == nil {
		t.Fatalf("klasör etkinliği: %+v", act)
	}
	byName := map[string]FileError{}
	for _, e := range act.Errors {
		byName[e.Name] = e
	}
	if e := byName["bozuk.xml"]; e.Retry || !strings.Contains(e.Message, "e-fatura") {
		t.Fatalf("ret hatası: %+v", act.Errors)
	}
	if e := byName["sonra.xml"]; !e.Retry || !strings.Contains(e.Message, "yeniden denenecek") {
		t.Fatalf("geçici hata: %+v", act.Errors)
	}
	if len(act.Errors) != 2 {
		t.Fatalf("aynı dosyanın hatası tekrarlanmamalı: %+v", act.Errors)
	}
	for _, e := range act.Errors {
		if strings.Contains(e.Message, "REJECTED") || strings.Contains(e.Message, "{") {
			t.Fatalf("ham hata kullanıcıya gitmemeli: %q", e.Message)
		}
	}
	rt.Watcher.ClearErrors(dir)
	if n := len(rt.Status().Watches[0].Activity.Errors); n != 0 {
		t.Fatalf("hatalar temizlenmedi: %d", n)
	}
	// Silinen klasör okunur bir uyarıyla görünür.
	gone := filepath.Join(t.TempDir(), "silinecek")
	_ = os.Mkdir(gone, 0o700)
	if _, err := rt.AddWatch(gone, "eng-1", "", ""); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(gone)
	rt.Watcher.Scan(ctx, time.Now())
	if a := rt.Watcher.Activity(gone); !strings.Contains(a.FolderError, "bulunamadı") {
		t.Fatalf("klasör hatası: %+v", a)
	}
	// Geri gelen ve izni kapatılan klasör taramayı beklemeden görülür.
	_ = os.Mkdir(gone, 0o700)
	rt.CheckFolders()
	if a := rt.Watcher.Activity(gone); a.FolderError != "" {
		t.Fatalf("geri gelen klasör: %+v", a)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		_ = os.Chmod(gone, 0)
		rt.CheckFolders()
		_ = os.Chmod(gone, 0o700)
		if a := rt.Watcher.Activity(gone); a.FolderErrorNote == nil || a.FolderErrorNote.Code != "folder_denied" {
			t.Fatalf("izni kapalı klasör: %+v", a)
		}
	}
	_ = rt.RemoveWatch(gone)

	if err := rt.RemoveWatch(dir); err != nil || len(rt.State.Snapshot().Watches) != 0 {
		t.Fatalf("izleme kaldırma: %v", err)
	}
}

func TestNormalizeBase(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.ornek.com/v1/": "https://api.ornek.com",
		" http://localhost:8080 ":   "http://localhost:8080",
	} {
		if got, err := NormalizeBase(in); err != nil || got != want {
			t.Errorf("%q → %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://x", "http://api.ornek.com", "adres"} {
		if _, err := NormalizeBase(in); err == nil {
			t.Errorf("%q kabul edilmemeli", in)
		}
	}
}

func sha(s string) string {
	h := sha256Sum([]byte(s))
	return h
}

// Klasör eklenince ofise giden durum 5 dakikalık heartbeat'i beklemez;
// tarama yapılmadan sıfır zaman gönderilmez (#284).
func TestWatchChangeSendsHeartbeat(t *testing.T) {
	rt, api, srv, _ := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.UseOrganization(ctx, "atlas-ymm", "Ofis PC"); err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	stats := func() (int, map[string]any) {
		api.mu.Lock()
		defer api.mu.Unlock()
		return api.heartbeats, api.lastStats
	}
	wait := func(cond func(int, map[string]any) bool) (int, map[string]any) {
		deadline := time.Now().Add(3 * time.Second)
		for {
			n, s := stats()
			if cond(n, s) || time.Now().After(deadline) {
				return n, s
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	n0, _ := wait(func(n int, _ map[string]any) bool { return n >= 1 })
	if n0 < 1 {
		t.Fatal("başlangıç heartbeat'i gönderilmedi")
	}
	if _, err := rt.AddWatch(t.TempDir(), "eng-1", "e-fatura", ""); err != nil {
		t.Fatal(err)
	}
	n, s := wait(func(_ int, s map[string]any) bool { return s != nil && s["watched_folders"] == float64(1) })
	if s == nil || s["watched_folders"] != float64(1) {
		t.Fatalf("klasör eklenince heartbeat gitmedi: %d heartbeat, son %v", n, s)
	}
	if v, ok := s["last_scan"].(string); !ok || strings.HasPrefix(v, "0001-") {
		t.Fatalf("tarama sonrası last_scan: %v", s["last_scan"])
	}

	b, _ := json.Marshal(WatchStats{})
	if strings.Contains(string(b), "last_scan") {
		t.Fatalf("tarama yokken last_scan gönderilmemeli: %s", b)
	}
}

// Heartbeat stats: klasör sayaçları düz kalır, SGK haritası `sgk_map` altında
// gider; harita bilinmiyorsa alan hiç yazılmaz.
func TestBeatStatsSGKMap(t *testing.T) {
	b, _ := json.Marshal(beatStats{WatchStats: WatchStats{Folders: 2}})
	if strings.Contains(string(b), "sgk_map") || !strings.Contains(string(b), `"watched_folders":2`) {
		t.Fatalf("harita yokken: %s", b)
	}
	b, _ = json.Marshal(beatStats{WatchStats: WatchStats{Folders: 2}, SGKMap: &MapStat{Version: "placeholder-1", Placeholder: true}})
	if !strings.Contains(string(b), `"sgk_map":{"version":"placeholder-1","placeholder":true}`) || !strings.Contains(string(b), `"watched_folders":2`) {
		t.Fatalf("harita varken: %s", b)
	}
}

// Luca haritası `luca_map` altında gider: web panel yer tutucuyken Luca
// görevinde elle yolu gösterir.
func TestBeatStatsLucaMap(t *testing.T) {
	b, _ := json.Marshal(beatStats{WatchStats: WatchStats{Folders: 1}})
	if strings.Contains(string(b), "luca_map") {
		t.Fatalf("harita yokken: %s", b)
	}
	r := &Runtime{}
	r.SetLucaMap("placeholder-5", true)
	b, _ = json.Marshal(beatStats{LucaMap: r.lucaMap})
	if !strings.Contains(string(b), `"luca_map":{"version":"placeholder-5","placeholder":true}`) {
		t.Fatalf("harita varken: %s", b)
	}
}

// Derleme zamanı varsayılan sunucu adresi yalnız kayıtlı adres yokken önerilir.
func TestStatusDefaultBaseURL(t *testing.T) {
	rt, err := NewRuntime(t.TempDir(), "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := rt.Status().BaseURL; got != "" {
		t.Fatalf("varsayılan yokken adres boş olmalı: %q", got)
	}
	rt.DefaultBaseURL = "https://api.hakan.crmeasytradetr.com"
	if got := rt.Status().BaseURL; got != rt.DefaultBaseURL {
		t.Fatalf("varsayılan önerilmeli: %q", got)
	}
	if _, err := rt.SetBaseURL("https://hakan.ornek.com"); err != nil {
		t.Fatal(err)
	}
	if got := rt.Status().BaseURL; got != "https://hakan.ornek.com" {
		t.Fatalf("kayıtlı adres önce gelmeli: %q", got)
	}
}

// Sunucu yeniden başlarken vekil sunucunun zarfsız 404'ü bilgisayar kaydını
// silmez; yalnız API'nin kendi "bulunamadı" yanıtı kayıt geri alındı demektir.
func TestBeatKeepsAgentOnProxyNotFound(t *testing.T) {
	rt, api, srv, events := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.UseOrganization(ctx, "atlas-ymm", "Ofis PC"); err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	revoked := func() int {
		n := 0
		for _, e := range *events {
			if strings.HasPrefix(e, "agent.revoked") {
				n++
			}
		}
		return n
	}

	api.mu.Lock()
	api.beatBare = true
	api.mu.Unlock()
	rt.Beat(ctx)
	st := rt.Status()
	if st.AgentUUID != "a-1" || st.BeatCode != "server" || revoked() != 0 {
		t.Fatalf("zarfsız 404 kaydı silmemeli: %+v, olay %d", st, revoked())
	}

	api.mu.Lock()
	api.beatBare, api.beatGone = false, true
	api.mu.Unlock()
	rt.Beat(ctx)
	if st := rt.Status(); st.AgentUUID != "" || st.AgentName != "PC" || revoked() == 0 {
		t.Fatalf("API bulunamadı deyince kayıt silinmeli, ad kalmalı: %+v, olay %d", st, revoked())
	}
}

// Açılışta oturum yüklenmeden gelen heartbeat isteği "oturum kapandı" olayı
// doğurmaz; kabuk oturum dosyasını silmez.
func TestBeatBeforeResumeDoesNotSignOut(t *testing.T) {
	rt, api, srv, events := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.UseOrganization(ctx, "atlas-ymm", "Ofis PC"); err != nil {
		t.Fatal(err)
	}
	rt.Stop()
	// Yeni açılış: kayıt duruyor, belirteç henüz bellekte değil.
	rt.Client.SignOut()
	api.mu.Lock()
	before := api.heartbeats
	api.mu.Unlock()
	seen := len(*events)

	rt.Beat(ctx)

	api.mu.Lock()
	after := api.heartbeats
	api.mu.Unlock()
	if after != before {
		t.Fatalf("oturum yokken istek atılmamalı: %d → %d", before, after)
	}
	for _, e := range (*events)[seen:] {
		if strings.HasPrefix(e, "auth.signed_out") {
			t.Fatalf("oturum kapandı olayı doğmamalı: %v", (*events)[seen:])
		}
	}
	if rt.Status().AgentUUID != "a-1" {
		t.Fatalf("kayıt korunmalı: %+v", rt.Status())
	}
}

// Kabul (#1034): oturum kapanınca ofis bilgisayarı hemen "bağlı değil"
// görür; heartbeat önce durur, haber oturum kapanmadan gider.
func TestLogoutTellsTheOffice(t *testing.T) {
	rt, api, srv, _ := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.UseOrganization(ctx, "atlas-ymm", "Ofis PC"); err != nil {
		t.Fatal(err)
	}
	rt.Logout()
	api.mu.Lock()
	got := append([]string(nil), api.disconnects...)
	org := api.orgHeader
	beats := api.heartbeats
	api.mu.Unlock()
	if len(got) != 1 || got[0] != "a-1" || org != "atlas-ymm" {
		t.Fatalf("haber: %v (ofis %q)", got, org)
	}
	if rt.Client.SignedIn() {
		t.Fatal("oturum kapanmadı")
	}
	// Oturum yokken ikinci haber gitmez; heartbeat de sürmez.
	rt.SignOff()
	time.Sleep(50 * time.Millisecond)
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.disconnects) != 1 || api.heartbeats != beats {
		t.Fatalf("oturumsuz: %v, heartbeat %d → %d", api.disconnects, beats, api.heartbeats)
	}
}
