package helper

// Sunucudan sürümlü ekran haritası (luca-ajan-sozlesme.md, "Ekran haritası
// sunucudan"). Gömülü haritalar (maps/luca.json, maps/sgk.json) yedektir.
// Yardımcı açılışta ve 30 dakikada bir GET
// /v1/tenant/desktop-helper-maps/{site} ile haritayı ister. Sunucunun
// haritası ancak şu koşullarla kullanılır:
//
//   - içerik özeti (SHA-256) tutar, harita şemaya uyar (ParseMap /
//     ParseSGKMap), adı ve revision'ı yanıttakiyle aynıdır;
//   - revision gömülü haritanınkinden büyüktür (değilse gömülü kullanılır);
//   - allowed_hosts gömülü listenin alt kümesidir ve start_url gömülü
//     listededir: sunucu yardımcının gidebileceği alan adlarını
//     GENİŞLETEMEZ.
//
// 404 (sunucuda harita yok) ya da eski sürüm gömülüye döner. Geçersiz
// harita yok sayılır: kullanılan harita (gömülü ya da son geçerli) kalır.
// Ağ hatasında da kullanılan harita kalır. Son geçerli harita
// <veri dizini>/helper-maps/<site>.json dosyasında tutulur; açılışta önce o
// (aynı denetimlerle) yüklenir. Görev çalışırken harita değişmez: çalıştırıcı
// turu PinMap ile haritayı sabitler, değişiklik tur bitince uygulanır.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Harita kaynakları (MapInfo.Source).
const (
	MapSourceEmbedded = "embedded"
	MapSourceServer   = "server"
	MapSourceCache    = "cache"
)

// Harita güncelleme sınırları.
const (
	DefaultMapRefresh  = 30 * time.Minute
	DefaultMapRetry    = 2 * time.Minute
	maxRemoteMapBytes  = 512 << 10
	helperMapsPath     = "/v1/tenant/desktop-helper-maps/"
	helperMapsCacheDir = "helper-maps"
)

// Harita siteleri.
const (
	MapSiteLuca = "luca"
	MapSiteSGK  = "sgk"
)

// --- Helper: haritayı sabitleme ve değiştirme ----------------------------

// CurrentMap kullanılan harita. Görev dışındaki okumalar (durum, gezinme
// koruyucusu) bunu kullanır.
func (h *Helper) CurrentMap() *Map {
	h.mapMu.RLock()
	defer h.mapMu.RUnlock()
	return h.Map
}

// MapInfo kullanılan haritanın sürümü ve kaynağı.
func (h *Helper) MapInfo() MapInfo {
	h.mapMu.RLock()
	defer h.mapMu.RUnlock()
	if h.mapInfo != nil {
		return *h.mapInfo
	}
	m := h.Map
	if m == nil {
		return MapInfo{Source: MapSourceEmbedded}
	}
	return MapInfo{Version: m.Version, Revision: m.Revision, Source: MapSourceEmbedded, Verified: m.Verified, Placeholder: m.Placeholder}
}

// PinMap haritayı bir görev turu boyunca sabitler; dönen işlev bırakır.
func (h *Helper) PinMap() func() {
	h.pin.RLock()
	return h.pin.RUnlock
}

// SwapMap haritayı değiştirir; çalışan görev turunun bitmesini bekler.
func (h *Helper) SwapMap(m *Map, info MapInfo) {
	h.pin.Lock()
	defer h.pin.Unlock()
	h.setMapLocked(m, info)
}

// setMapLocked pin tutulurken çağrılır.
func (h *Helper) setMapLocked(m *Map, info MapInfo) {
	h.mapMu.Lock()
	h.Map = m
	h.mapInfo = &info
	h.mapMu.Unlock()
	if m != nil && m.Name == MapSiteLuca {
		setServerLucaSteps(m.DiscoverySteps)
	}
}

// updateMapInfo yalnızca durum bilgisini değiştirir (harita aynı kalır).
func (h *Helper) updateMapInfo(fn func(*MapInfo)) {
	h.mapMu.Lock()
	defer h.mapMu.Unlock()
	if h.mapInfo == nil {
		m := h.Map
		h.mapInfo = &MapInfo{Version: m.Version, Revision: m.Revision, Source: MapSourceEmbedded, Verified: m.Verified, Placeholder: m.Placeholder}
	}
	fn(h.mapInfo)
}

// SetMap SGK haritasını değiştirir; çalışan SGK görev turunun bitmesini
// bekler.
func (r *SGKRunner) SetMap(m *SGKMap, info MapInfo) {
	r.Helper.pin.Lock()
	defer r.Helper.pin.Unlock()
	r.mu.Lock()
	r.Map = m
	r.mu.Unlock()
	r.Helper.setMapLocked(m.BrowserMap(), info)
}

// --- Sunucu ucu ------------------------------------------------------------

// RemoteMap GET /v1/tenant/desktop-helper-maps/{site} yanıtı.
type RemoteMap struct {
	Site     string `json:"site"`
	Revision int    `json:"revision"`
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Content  string `json:"content"`
}

// ErrNoRemoteMap sunucuda bu site için harita yok (404).
var ErrNoRemoteMap = errors.New("sunucuda ekran haritası yok")

// HelperMap sitenin sunucudaki haritasını ister. ?schema= yardımcının
// anladığı en yüksek harita şemasıdır: sunucu daha yüksek şemalı haritayı
// vermez (404), eski yardımcı gömülü haritasında kalır.
func (c TaskClient) HelperMap(ctx context.Context, site string) (RemoteMap, error) {
	var m RemoteMap
	err := c.T.DoJSON(ctx, http.MethodGet, helperMapsPath+url.PathEscape(site)+"?schema="+strconv.Itoa(MapSchema), nil, &m)
	if st, _ := apiStatus(err); st == http.StatusNotFound {
		return RemoteMap{}, ErrNoRemoteMap
	}
	return m, err
}

// --- Denetim ---------------------------------------------------------------

// remoteContent yanıtın özetini, boyutunu ve sitesini denetler.
func remoteContent(site string, rm RemoteMap) ([]byte, error) {
	if rm.Site != site {
		return nil, fmt.Errorf("yanıttaki site %q, beklenen %q", rm.Site, site)
	}
	if len(rm.Content) == 0 || len(rm.Content) > maxRemoteMapBytes {
		return nil, errors.New("harita boş ya da çok büyük")
	}
	sum := sha256.Sum256([]byte(rm.Content))
	if !strings.EqualFold(hex.EncodeToString(sum[:]), rm.SHA256) {
		return nil, errors.New("haritanın içerik özeti tutmadı")
	}
	return []byte(rm.Content), nil
}

// errNotNewer harita gömülüden yeni değil.
var errNotNewer = errors.New("harita gömülü haritadan yeni değil")

// checkHeader ad, revision ve alan adı denetimi (iki site için ortak).
func checkHeader(site, name string, rev, embeddedRev int, hosts, embeddedHosts []string, startURL string) error {
	if name != site {
		return fmt.Errorf("haritanın adı %q, beklenen %q", name, site)
	}
	if rev <= embeddedRev {
		return errNotNewer
	}
	if err := hostsWithin(embeddedHosts, hosts); err != nil {
		return err
	}
	u, err := url.Parse(startURL)
	if err != nil || !hostAllowed(embeddedHosts, u.Hostname()) {
		return errors.New("start_url gömülü alan adı listesinde değil")
	}
	return nil
}

// AcceptLucaMap sunucudan (ya da önbellekten) gelen Luca haritasını
// denetler. rev 0'dan büyükse haritadaki revision'la aynı olmalıdır.
func AcceptLucaMap(embedded *Map, data []byte, rev int) (*Map, error) {
	m, err := ParseMap(data)
	if err != nil {
		return nil, err
	}
	if rev > 0 && m.Revision != rev {
		return nil, errors.New("haritadaki revision yanıttakiyle aynı değil")
	}
	if err := checkHeader(MapSiteLuca, m.Name, m.Revision, embedded.Revision, m.AllowedHosts, embedded.AllowedHosts, m.StartURL); err != nil {
		return nil, err
	}
	return m, nil
}

// AcceptSGKMap SGK haritası için AcceptLucaMap.
func AcceptSGKMap(embedded *SGKMap, data []byte, rev int) (*SGKMap, error) {
	m, err := ParseSGKMap(data)
	if err != nil {
		return nil, err
	}
	if rev > 0 && m.Revision != rev {
		return nil, errors.New("haritadaki revision yanıttakiyle aynı değil")
	}
	if err := checkHeader(MapSiteSGK, m.Name, m.Revision, embedded.Revision, m.AllowedHosts, embedded.AllowedHosts, m.StartURL); err != nil {
		return nil, err
	}
	return m, nil
}

// hostsWithin remote listesindeki her alan adı gömülü listede (kapsanıyor)
// mu. "*.ornek" ancak gömülüde aynı ya da daha geniş bir "*." kaydı varsa
// kabul edilir.
func hostsWithin(embedded, remote []string) error {
	for _, raw := range remote {
		h := strings.ToLower(strings.TrimSpace(raw))
		if suffix, ok := strings.CutPrefix(h, "*."); ok {
			if !wildcardCovered(embedded, suffix) {
				return fmt.Errorf("alan adı gömülü listede yok: %s", raw)
			}
			continue
		}
		if strings.ContainsAny(h, "*/:") || !hostAllowed(embedded, h) {
			return fmt.Errorf("alan adı gömülü listede yok: %s", raw)
		}
	}
	return nil
}

func wildcardCovered(embedded []string, suffix string) bool {
	if suffix == "" || strings.ContainsAny(suffix, "*/:") {
		return false
	}
	for _, a := range embedded {
		a = strings.ToLower(strings.TrimSpace(a))
		if s, ok := strings.CutPrefix(a, "*."); ok && (suffix == s || strings.HasSuffix(suffix, "."+s)) {
			return true
		}
	}
	return false
}

// --- Güncelleyici ------------------------------------------------------------

// MapUpdater iki sitenin haritasını sunucudan güncel tutar.
type MapUpdater struct {
	API TaskClient
	// Dir uygulama veri dizini (önbellek <Dir>/helper-maps).
	Dir string
	// Ready oturum ve ofis hazır mı (değilse istek yapılmaz).
	Ready    func() bool
	Interval time.Duration
	Retry    time.Duration

	Luca         *Helper
	LucaEmbedded *Map
	SGK          *SGKRunner
	SGKEmbedded  *SGKMap
	// OnChange harita ya da notu değişince (durum olayı, heartbeat).
	OnChange func(site string, info MapInfo)

	mu  sync.Mutex
	sha map[string]string // kullanılan sunucu haritasının özeti
}

func (u *MapUpdater) changed(site string, info MapInfo) {
	if u.OnChange != nil {
		u.OnChange(site, info)
	}
}

func (u *MapUpdater) sites() []string {
	var out []string
	if u.Luca != nil && u.LucaEmbedded != nil {
		out = append(out, MapSiteLuca)
	}
	if u.SGK != nil && u.SGKEmbedded != nil {
		out = append(out, MapSiteSGK)
	}
	return out
}

func (u *MapUpdater) cachePath(site string) string {
	return filepath.Join(u.Dir, helperMapsCacheDir, site+".json")
}

func (u *MapUpdater) lastSHA(site string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.sha[site]
}

func (u *MapUpdater) setSHA(site, sum string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.sha == nil {
		u.sha = map[string]string{}
	}
	u.sha[site] = sum
}

// apply denetlenmiş içeriği kullanılan harita yapar.
func (u *MapUpdater) apply(site string, data []byte, rev int, source string) error {
	var info MapInfo
	switch site {
	case MapSiteLuca:
		m, err := AcceptLucaMap(u.LucaEmbedded, data, rev)
		if err != nil {
			return err
		}
		info = MapInfo{Version: m.Version, Revision: m.Revision, Source: source, Verified: m.Verified, Placeholder: m.Placeholder}
		u.Luca.SwapMap(m, info)
	case MapSiteSGK:
		m, err := AcceptSGKMap(u.SGKEmbedded, data, rev)
		if err != nil {
			return err
		}
		info = MapInfo{Version: m.Version, Revision: m.Revision, Source: source, Verified: m.Verified, Placeholder: m.Placeholder}
		u.SGK.SetMap(m, info)
	default:
		return fmt.Errorf("bilinmeyen site %q", site)
	}
	sum := sha256.Sum256(data)
	u.setSHA(site, hex.EncodeToString(sum[:]))
	u.changed(site, info)
	return nil
}

// useEmbedded gömülü haritaya döner (note durumda görünür).
func (u *MapUpdater) useEmbedded(site, note string) {
	var info MapInfo
	switch site {
	case MapSiteLuca:
		m := u.LucaEmbedded
		info = MapInfo{Version: m.Version, Revision: m.Revision, Source: MapSourceEmbedded, Verified: m.Verified, Placeholder: m.Placeholder, Note: note}
		if cur := u.Luca.MapInfo(); cur == info {
			return
		}
		u.Luca.SwapMap(m, info)
	case MapSiteSGK:
		m := u.SGKEmbedded
		info = m.Info()
		info.Note = note
		if cur := u.SGK.Helper.MapInfo(); cur == info {
			return
		}
		u.SGK.SetMap(m, info)
	default:
		return
	}
	u.setSHA(site, "")
	u.changed(site, info)
}

func (u *MapUpdater) helperOf(site string) *Helper {
	if site == MapSiteSGK {
		return u.SGK.Helper
	}
	return u.Luca
}

// note kullanılan haritayı değiştirmeden durum notu yazar.
func (u *MapUpdater) note(site, note string) {
	h := u.helperOf(site)
	if h.MapInfo().Note == note {
		return
	}
	h.updateMapInfo(func(i *MapInfo) { i.Note = note })
	u.changed(site, h.MapInfo())
}

// confirm önbellekteki harita sunucudakiyle aynı: kaynak "sunucu" olur.
func (u *MapUpdater) confirm(site string) {
	h := u.helperOf(site)
	if i := h.MapInfo(); i.Note == "" && i.Source == MapSourceServer {
		return
	}
	h.updateMapInfo(func(i *MapInfo) { i.Note, i.Source = "", MapSourceServer })
	u.changed(site, h.MapInfo())
}

// LoadCache son geçerli sunucu haritalarını önbellekten yükler.
func (u *MapUpdater) LoadCache() {
	for _, site := range u.sites() {
		data, err := os.ReadFile(u.cachePath(site))
		if err != nil {
			continue
		}
		_ = u.apply(site, data, 0, MapSourceCache)
	}
}

func (u *MapUpdater) saveCache(site string, data []byte) {
	dir := filepath.Join(u.Dir, helperMapsCacheDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp := u.cachePath(site) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, u.cachePath(site))
}

// dropCache önbellekteki haritayı geçersiz kılar (sunucu haritayı geri
// çekti ya da gömülüden eski bir sürüme döndü).
func (u *MapUpdater) dropCache(site string) {
	_ = os.Remove(u.cachePath(site))
}

// RefreshSite bir sitenin haritasını sunucudan ister ve uygular. Dönen
// hata yalnızca ağ / sunucu hatasıdır (yeniden deneme için).
func (u *MapUpdater) RefreshSite(ctx context.Context, site string) error {
	rm, err := u.API.HelperMap(ctx, site)
	switch {
	case errors.Is(err, ErrNoRemoteMap):
		u.dropCache(site)
		u.useEmbedded(site, "")
		return nil
	case err != nil:
		return err
	}
	data, err := remoteContent(site, rm)
	if err == nil && rm.SHA256 != "" && strings.EqualFold(rm.SHA256, u.lastSHA(site)) {
		u.confirm(site)
		return nil // aynı harita zaten kullanılıyor
	}
	if err == nil {
		err = u.apply(site, data, rm.Revision, MapSourceServer)
	}
	switch {
	case errors.Is(err, errNotNewer):
		u.dropCache(site)
		u.useEmbedded(site, "")
	case err != nil:
		u.note(site, "Sunucudaki ekran haritası kullanılmadı ("+err.Error()+"); yardımcı kullandığı haritayla devam ediyor.")
	default:
		u.saveCache(site, data)
	}
	return nil
}

// RefreshOnce iki siteyi de yeniler; ağ hatası varsa döner.
func (u *MapUpdater) RefreshOnce(ctx context.Context) error {
	var first error
	for _, site := range u.sites() {
		if err := u.RefreshSite(ctx, site); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Loop önbelleği yükler, sonra oturum hazır oldukça 30 dakikada bir
// yeniler (ağ hatası ya da oturum yoksa birkaç dakikada bir yeniden dener).
func (u *MapUpdater) Loop(ctx context.Context) {
	u.LoadCache()
	every, retry := u.Interval, u.Retry
	if every <= 0 {
		every = DefaultMapRefresh
	}
	if retry <= 0 {
		retry = DefaultMapRetry
	}
	for {
		wait := retry
		if u.Ready == nil || u.Ready() {
			if err := u.RefreshOnce(ctx); err == nil {
				wait = every
			}
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}
