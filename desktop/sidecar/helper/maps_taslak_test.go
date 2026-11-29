package helper

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Taslak harita (backend agenttasks/helpermaps/taslak/luca-mizan.json):
// "Luca ekranlarını tanıt" raporundan çıkarılan mizan ekranı. Yayında
// değildir (ne sunucuya ne yardımcıya gömülür). Bu test taslağın yayına
// alındığında yardımcının denetiminden geçeceğini gösterir: "harita" bölümü
// yalnızca bilinen şema alanlarını kullanır, yayındaki haritanın üstüne
// konduğunda ParseMap + AcceptLucaMap'ten geçer, alan adı listesini
// genişletmez ve hiçbir seçici Luca'nın rastgele id'lerine dayanmaz.

var taslakMizanPath = filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps", "taslak", "luca-mizan.json")

type taslakDosya struct {
	Name          string          `json:"name"`
	Taslak        bool            `json:"taslak"`
	TemelRevision int             `json:"temel_revision"`
	Harita        json.RawMessage `json:"harita"`
}

func readTaslak(t *testing.T) ([]byte, taslakDosya) {
	t.Helper()
	data, err := os.ReadFile(taslakMizanPath)
	if err != nil {
		t.Fatal(err)
	}
	var d taslakDosya
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatalf("taslak JSON değil: %v", err)
	}
	if d.Name != MapSiteLuca || !d.Taslak || len(d.Harita) == 0 {
		t.Fatalf("taslak başlığı yanlış: name=%q taslak=%v harita=%d bayt", d.Name, d.Taslak, len(d.Harita))
	}
	return data, d
}

// mergeJSON src'yi dst'nin üstüne derinlemesine koyar.
func mergeJSON(dst, src map[string]any) {
	for k, v := range src {
		if sm, ok := v.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				mergeJSON(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
}

func TestTaslakMizanHaritasiYuklenebilir(t *testing.T) {
	_, d := readTaslak(t)
	embedded, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}

	// Şema genişlemiyor: "harita" bölümü yalnızca Map'in bildiği alanları
	// kullanır.
	dec := json.NewDecoder(bytes.NewReader(d.Harita))
	dec.DisallowUnknownFields()
	var part Map
	if err := dec.Decode(&part); err != nil {
		t.Fatalf("taslak haritada şemada olmayan alan var: %v", err)
	}
	if part.Exports.TrialBalance == nil {
		t.Fatal("taslakta exports.trial_balance yok")
	}

	// Yayındaki haritanın üstüne konup bir sonraki revision olarak
	// sunulsaydı yardımcı kabul ederdi.
	var base, overlay map[string]any
	if err := json.Unmarshal(lucaMapJSON, &base); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(d.Harita, &overlay); err != nil {
		t.Fatal(err)
	}
	mergeJSON(base, overlay)
	base["revision"] = embedded.Revision + 1
	merged, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	m, err := AcceptLucaMap(embedded, merged, 0)
	if err != nil {
		t.Fatalf("taslak harita yardımcının denetiminden geçmedi: %v", err)
	}
	if err := hostsWithin(embedded.AllowedHosts, m.AllowedHosts); err != nil {
		t.Errorf("alan adı listesi genişledi: %v", err)
	}
	if _, err := m.Resolve(m.Exports.TrialBalance.URL); err != nil {
		t.Errorf("mizan adresi alan listesinde değil: %v", err)
	}
	if !m.Placeholder {
		t.Error("taslak placeholder'ı kaldırmamalı: diğer ekranlar hâlâ yer tutucu")
	}
	if d.TemelRevision > embedded.Revision {
		t.Errorf("taslağın temel revision'ı %d, gömülü harita %d", d.TemelRevision, embedded.Revision)
	}
}

// Seçici sayılan anahtarlar.
var taslakSeciciAnahtarlari = map[string]bool{
	"selector": true, "ready": true, "list_button": true, "list_ready": true, "excel_button": true, "menu": true,
}

// rastgeleID Luca jqx bileşenlerinin her açılışta değişen id'leri ve uzun
// onaltılık parçalar.
var rastgeleID = regexp.MustCompile(`(?i)jqxwidget|[0-9a-f]{8}`)

func collectSelectors(v any, key string, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, c := range x {
			collectSelectors(c, k, out)
		}
	case []any:
		for _, c := range x {
			collectSelectors(c, key, out)
		}
	case string:
		if taslakSeciciAnahtarlari[key] {
			*out = append(*out, x)
		}
	}
}

func TestTaslakMizanRastgeleIDYok(t *testing.T) {
	data, _ := readTaslak(t)
	var all any
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	var sels []string
	collectSelectors(all, "", &sels)
	if len(sels) < 8 {
		t.Fatalf("taslakta beklenenden az seçici var: %d", len(sels))
	}
	for _, s := range sels {
		if strings.Contains(s, "#") || rastgeleID.MatchString(s) {
			t.Errorf("seçici id'ye dayanıyor: %q", s)
		}
	}
}
