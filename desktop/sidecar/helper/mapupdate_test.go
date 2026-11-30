package helper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// mapAPI sahte harita ucu: site başına yanıt ya da hata.
type mapAPI struct {
	mu    sync.Mutex
	maps  map[string]RemoteMap
	errs  map[string]error
	calls int
}

func (f *mapAPI) DoJSON(_ context.Context, method, path string, _, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	site, ok := strings.CutPrefix(path, helperMapsPath)
	// Yardımcı anladığı şemayı bildirir (?schema=N).
	site, query, _ := strings.Cut(site, "?")
	if query != "schema="+strconv.Itoa(MapSchema) {
		return fakeErr{status: 400, code: "BAD_QUERY"}
	}
	if method != http.MethodGet || !ok {
		return fakeErr{status: 404, code: "NOT_FOUND"}
	}
	if err := f.errs[site]; err != nil {
		return err
	}
	m, ok := f.maps[site]
	if !ok {
		return fakeErr{status: 404, code: "NOT_FOUND"}
	}
	return roundTrip(m, out)
}

func (f *mapAPI) Download(context.Context, string) ([]byte, error) { return nil, errors.New("yok") }

func (f *mapAPI) set(site string, m RemoteMap, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.maps == nil {
		f.maps, f.errs = map[string]RemoteMap{}, map[string]error{}
	}
	delete(f.maps, site)
	f.errs[site] = err
	if err == nil && m.Site != "" {
		f.maps[site] = m
	}
}

// remoteFrom gömülü haritayı değiştirip sunucu yanıtı yapar.
func remoteFrom(t *testing.T, site string, embedded []byte, edit func(m map[string]any)) RemoteMap {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(embedded, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return signed(site, data)
}

func signed(site string, data []byte) RemoteMap {
	var head struct {
		Version  string `json:"version"`
		Revision int    `json:"revision"`
	}
	_ = json.Unmarshal(data, &head)
	sum := sha256.Sum256(data)
	return RemoteMap{Site: site, Revision: head.Revision, Version: head.Version, SHA256: hex.EncodeToString(sum[:]), Content: string(data)}
}

type mapFixture struct {
	api   *mapAPI
	u     *MapUpdater
	luca  *Map
	sgk   *SGKMap
	dir   string
	event []string
}

func newMapFixture(t *testing.T, dir string) *mapFixture {
	t.Helper()
	luca, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	sgk, err := DefaultSGKMap()
	if err != nil {
		t.Fatal(err)
	}
	if dir == "" {
		dir = t.TempDir()
	}
	f := &mapFixture{api: &mapAPI{}, luca: luca, sgk: sgk, dir: dir}
	lh := New(luca, Options{}, nil)
	sh := New(sgk.BrowserMap(), Options{}, nil)
	sr := NewSGKRunner(sh, sgk, TaskClient{}, func() string { return "" }, nil, nil)
	f.u = &MapUpdater{
		API: TaskClient{T: f.api}, Dir: dir, Luca: lh, LucaEmbedded: luca, SGK: sr, SGKEmbedded: sgk,
		OnChange: func(site string, info MapInfo) { f.event = append(f.event, site+":"+info.Source) },
	}
	return f
}

func newerLuca(t *testing.T, f *mapFixture, edit func(m map[string]any)) RemoteMap {
	return remoteFrom(t, MapSiteLuca, lucaMapJSON, func(m map[string]any) {
		m["revision"] = f.luca.Revision + 1
		m["version"] = "sunucu-test"
		if edit != nil {
			edit(m)
		}
	})
}

func TestEmbeddedMapsHaveRevision(t *testing.T) {
	f := newMapFixture(t, "")
	if f.luca.Revision <= 0 || f.sgk.Revision <= 0 {
		t.Fatalf("revision: luca %d sgk %d", f.luca.Revision, f.sgk.Revision)
	}
	if i := f.u.Luca.MapInfo(); i.Source != MapSourceEmbedded || i.Revision != f.luca.Revision {
		t.Errorf("luca info %+v", i)
	}
	if i := f.u.SGK.Status().Map; i.Source != MapSourceEmbedded || i.Revision != f.sgk.Revision {
		t.Errorf("sgk info %+v", i)
	}
}

func TestMapUpdaterUsesNewerServerMapAndCaches(t *testing.T) {
	ctx := context.Background()
	f := newMapFixture(t, "")
	f.api.set(MapSiteLuca, newerLuca(t, f, nil), nil)
	if err := f.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	info := f.u.Luca.MapInfo()
	if info.Source != MapSourceServer || info.Revision != f.luca.Revision+1 || info.Version != "sunucu-test" {
		t.Fatalf("luca info %+v", info)
	}
	if f.u.Luca.CurrentMap().Version != "sunucu-test" {
		t.Error("helper still uses the embedded map")
	}
	// SGK: sunucuda yok (404) → gömülü.
	if i := f.u.SGK.Status().Map; i.Source != MapSourceEmbedded {
		t.Errorf("sgk info %+v", i)
	}
	if _, err := os.Stat(filepath.Join(f.dir, helperMapsCacheDir, "luca.json")); err != nil {
		t.Fatalf("cache: %v", err)
	}
	// Aynı harita yeniden gelince değişiklik olayı yok.
	n := len(f.event)
	if err := f.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.event) != n {
		t.Errorf("same map raised events: %v", f.event[n:])
	}

	// Yeni açılış, sunucuya ulaşılamıyor: son geçerli harita önbellekten.
	g := newMapFixture(t, f.dir)
	g.api.set(MapSiteLuca, RemoteMap{}, errors.New("sunucuya ulaşılamadı"))
	g.u.LoadCache()
	if err := g.u.RefreshOnce(ctx); err == nil {
		t.Error("network error not reported for retry")
	}
	if i := g.u.Luca.MapInfo(); i.Source != MapSourceCache || i.Revision != f.luca.Revision+1 {
		t.Fatalf("cached info %+v", i)
	}
	// Sunucu aynı haritayı verince kaynak "sunucu" olur.
	g.api.set(MapSiteLuca, newerLuca(t, f, nil), nil)
	if err := g.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if i := g.u.Luca.MapInfo(); i.Source != MapSourceServer {
		t.Errorf("confirmed info %+v", i)
	}
}

func TestMapUpdaterNetworkErrorKeepsEmbedded(t *testing.T) {
	f := newMapFixture(t, "")
	f.api.set(MapSiteLuca, RemoteMap{}, errors.New("sunucuya ulaşılamadı"))
	f.api.set(MapSiteSGK, RemoteMap{}, fakeErr{status: 500, code: "INTERNAL"})
	if err := f.u.RefreshOnce(context.Background()); err == nil {
		t.Error("want an error for retry")
	}
	if f.u.Luca.CurrentMap() != f.luca || f.u.Luca.MapInfo().Source != MapSourceEmbedded {
		t.Errorf("luca %+v", f.u.Luca.MapInfo())
	}
	if f.u.SGK.Map != f.sgk || f.u.SGK.Status().Map.Source != MapSourceEmbedded {
		t.Errorf("sgk %+v", f.u.SGK.Status().Map)
	}
}

func TestMapUpdaterRejectsBrokenMap(t *testing.T) {
	cases := map[string]RemoteMap{}
	f := newMapFixture(t, "")
	// JSON değil.
	cases["json"] = signed(MapSiteLuca, []byte(`{"name":"luca","revision":99`))
	// Zorunlu seçici eksik.
	cases["schema"] = newerLuca(t, f, func(m map[string]any) { m["start_url"] = "" })
	// Özet tutmuyor.
	bad := newerLuca(t, f, nil)
	bad.SHA256 = strings.Repeat("0", 64)
	cases["sha"] = bad
	// Yanıttaki revision içerikle aynı değil.
	rev := newerLuca(t, f, nil)
	rev.Revision++
	cases["revision"] = rev
	// Başka sitenin haritası.
	other := newerLuca(t, f, func(m map[string]any) { m["name"] = "sgk" })
	cases["name"] = other
	for name, rm := range cases {
		t.Run(name, func(t *testing.T) {
			f := newMapFixture(t, "")
			f.api.set(MapSiteLuca, rm, nil)
			if err := f.u.RefreshOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			i := f.u.Luca.MapInfo()
			if f.u.Luca.CurrentMap() != f.luca || i.Source != MapSourceEmbedded || i.Note == "" {
				t.Errorf("info %+v", i)
			}
			if _, err := os.Stat(filepath.Join(f.dir, helperMapsCacheDir, "luca.json")); err == nil {
				t.Error("broken map cached")
			}
		})
	}
}

func TestMapUpdaterRefusesWiderHosts(t *testing.T) {
	f := newMapFixture(t, "")
	var embeddedHosts []any
	for _, h := range f.luca.AllowedHosts {
		embeddedHosts = append(embeddedHosts, h)
	}
	cases := map[string]func(m map[string]any){
		"extra host": func(m map[string]any) {
			m["allowed_hosts"] = append(append([]any{}, embeddedHosts...), "kotu.example.com")
		},
		"wide wildcard": func(m map[string]any) {
			m["allowed_hosts"] = append(append([]any{}, embeddedHosts...), "*.com")
		},
		"start outside": func(m map[string]any) {
			m["allowed_hosts"] = append(append([]any{}, embeddedHosts...), "kotu.example.com")
			m["start_url"] = "https://kotu.example.com/giris"
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			f := newMapFixture(t, "")
			f.api.set(MapSiteLuca, newerLuca(t, f, edit), nil)
			if err := f.u.RefreshOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			if i := f.u.Luca.MapInfo(); f.u.Luca.CurrentMap() != f.luca || i.Source != MapSourceEmbedded || !strings.Contains(i.Note, "alan adı") && !strings.Contains(i.Note, "start_url") {
				t.Errorf("info %+v", i)
			}
		})
	}
	// Alt küme kabul edilir.
	f.api.set(MapSiteLuca, newerLuca(t, f, func(m map[string]any) { m["allowed_hosts"] = []any{"agiris.luca.com.tr"} }), nil)
	if err := f.u.RefreshOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if i := f.u.Luca.MapInfo(); i.Source != MapSourceServer {
		t.Errorf("subset refused: %+v", i)
	}
}

func TestHostsWithin(t *testing.T) {
	embedded := []string{"web.luca.com.tr", "*.luca.com.tr"}
	ok := [][]string{{"web.luca.com.tr"}, {"a.luca.com.tr"}, {"*.luca.com.tr"}, {"*.x.luca.com.tr"}}
	bad := [][]string{{"luca.com.tr"}, {"*.com.tr"}, {"evil.com"}, {"*"}, {"web.luca.com.tr:8080"}, {"*."}}
	for _, r := range ok {
		if err := hostsWithin(embedded, r); err != nil {
			t.Errorf("%v: %v", r, err)
		}
	}
	for _, r := range bad {
		if err := hostsWithin(embedded, r); err == nil {
			t.Errorf("%v accepted", r)
		}
	}
}

func TestMapUpdaterOldVersionFallsBackToEmbedded(t *testing.T) {
	ctx := context.Background()
	f := newMapFixture(t, "")
	// Gömülüyle aynı revision: yok sayılır.
	f.api.set(MapSiteLuca, remoteFrom(t, MapSiteLuca, lucaMapJSON, func(m map[string]any) { m["version"] = "eski" }), nil)
	if err := f.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if i := f.u.Luca.MapInfo(); i.Source != MapSourceEmbedded || i.Version == "eski" {
		t.Fatalf("info %+v", i)
	}
	// Önce yeni harita, sonra sunucu eski sürüme döner: gömülü + önbellek
	// silinir.
	f.api.set(MapSiteLuca, newerLuca(t, f, nil), nil)
	if err := f.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if f.u.Luca.MapInfo().Source != MapSourceServer {
		t.Fatal("newer map not used")
	}
	f.api.set(MapSiteLuca, remoteFrom(t, MapSiteLuca, lucaMapJSON, func(m map[string]any) { m["revision"] = 1 }), nil)
	if err := f.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if f.u.Luca.CurrentMap() != f.luca || f.u.Luca.MapInfo().Source != MapSourceEmbedded {
		t.Errorf("info %+v", f.u.Luca.MapInfo())
	}
	if _, err := os.Stat(filepath.Join(f.dir, helperMapsCacheDir, "luca.json")); err == nil {
		t.Error("old cache kept")
	}
	// Sunucu haritayı geri çekti (404): gömülü.
	f.api.set(MapSiteLuca, newerLuca(t, f, nil), nil)
	_ = f.u.RefreshOnce(ctx)
	f.api.set(MapSiteLuca, RemoteMap{}, nil)
	if err := f.u.RefreshOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if f.u.Luca.MapInfo().Source != MapSourceEmbedded {
		t.Errorf("404: %+v", f.u.Luca.MapInfo())
	}
}

func TestMapUpdaterSGK(t *testing.T) {
	f := newMapFixture(t, "")
	rm := remoteFrom(t, MapSiteSGK, sgkMapJSON, func(m map[string]any) {
		m["revision"] = f.sgk.Revision + 1
		m["version"] = "sgk-sunucu"
	})
	f.api.set(MapSiteSGK, rm, nil)
	if err := f.u.RefreshOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := f.u.SGK.Status()
	if st.Map.Source != MapSourceServer || st.Map.Version != "sgk-sunucu" || f.u.SGK.Map.Version != "sgk-sunucu" {
		t.Fatalf("sgk %+v", st.Map)
	}
	if f.u.SGK.Helper.CurrentMap().Version != "sgk-sunucu" {
		t.Error("SGK browser map not swapped")
	}
	// Alan adı genişletme denemesi.
	g := newMapFixture(t, "")
	g.api.set(MapSiteSGK, remoteFrom(t, MapSiteSGK, sgkMapJSON, func(m map[string]any) {
		m["revision"] = f.sgk.Revision + 1
		m["allowed_hosts"] = []any{"uyg.sgk.gov.tr", "*.gov.tr"}
	}), nil)
	_ = g.u.RefreshOnce(context.Background())
	if g.u.SGK.Map != g.sgk || g.u.SGK.Status().Map.Note == "" {
		t.Errorf("sgk widening accepted: %+v", g.u.SGK.Status().Map)
	}
}

func TestSwapMapWaitsForPinnedTask(t *testing.T) {
	f := newMapFixture(t, "")
	h := f.u.Luca
	release := h.PinMap() // görev başladı
	next, _ := DefaultLucaMap()
	next.Version = "yeni"
	done := make(chan struct{})
	go func() {
		h.SwapMap(next, MapInfo{Version: "yeni", Source: MapSourceServer})
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("map changed while a task was running")
	case <-time.After(100 * time.Millisecond):
	}
	if h.Map != f.luca {
		t.Fatal("map changed under the task")
	}
	// Durum okumaları görev sürerken bloklanmaz.
	if h.MapInfo().Source != MapSourceEmbedded {
		t.Error("status")
	}
	release() // görev bitti
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("swap did not happen after the task")
	}
	if h.CurrentMap().Version != "yeni" {
		t.Error("swap lost")
	}
}

func TestMapUpdaterLoopStopsAndRetries(t *testing.T) {
	f := newMapFixture(t, "")
	f.api.set(MapSiteLuca, RemoteMap{}, errors.New("ağ yok"))
	f.u.Retry = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.u.Loop(ctx); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		f.api.mu.Lock()
		n := f.api.calls
		f.api.mu.Unlock()
		if n >= 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no retry: %d calls", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

// TestServerMapsAreAcceptable sunucudaki kopyalar (backend
// agenttasks/helpermaps) yardımcının denetiminden geçer: şema geçerli,
// revision gömülüden geride değil, alan adları gömülü listenin içinde.
func TestServerMapsAreAcceptable(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps")
	luca, _ := DefaultLucaMap()
	sgk, _ := DefaultSGKMap()
	for _, site := range []string{MapSiteLuca, MapSiteSGK} {
		data, err := os.ReadFile(filepath.Join(dir, site+".json"))
		if errors.Is(err, os.ErrNotExist) {
			continue // sunucuda bu site için harita yok
		}
		if err != nil {
			t.Fatal(err)
		}
		switch site {
		case MapSiteLuca:
			m, err := ParseMap(data)
			if err != nil {
				t.Fatalf("luca: %v", err)
			}
			if m.Revision < luca.Revision {
				t.Errorf("luca: server revision %d is behind the embedded %d", m.Revision, luca.Revision)
			}
			if err := hostsWithin(luca.AllowedHosts, m.AllowedHosts); err != nil {
				t.Errorf("luca: %v", err)
			}
		case MapSiteSGK:
			m, err := ParseSGKMap(data)
			if err != nil {
				t.Fatalf("sgk: %v", err)
			}
			if m.Revision < sgk.Revision {
				t.Errorf("sgk: server revision %d is behind the embedded %d", m.Revision, sgk.Revision)
			}
			if err := hostsWithin(sgk.AllowedHosts, m.AllowedHosts); err != nil {
				t.Errorf("sgk: %v", err)
			}
		}
	}
}
