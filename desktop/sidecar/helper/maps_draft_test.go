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

var draftMapPath = filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps", "taslak", "luca-mizan.json")

type draftFile struct {
	Name         string          `json:"name"`
	Draft        bool            `json:"taslak"`
	BaseRevision int             `json:"temel_revision"`
	Map          json.RawMessage `json:"harita"`
}

func readDraft(t *testing.T) ([]byte, draftFile) {
	t.Helper()
	data, err := os.ReadFile(draftMapPath)
	if err != nil {
		t.Fatal(err)
	}
	var d draftFile
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatalf("taslak JSON değil: %v", err)
	}
	if d.Name != MapSiteLuca || !d.Draft || len(d.Map) == 0 {
		t.Fatalf("taslak başlığı yanlış: name=%q taslak=%v harita=%d bayt", d.Name, d.Draft, len(d.Map))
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

func TestDraftTrialBalanceMapLoads(t *testing.T) {
	_, d := readDraft(t)
	embedded, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}

	// Şema genişlemiyor: "harita" bölümü yalnızca Map'in bildiği alanları
	// kullanır.
	dec := json.NewDecoder(bytes.NewReader(d.Map))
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
	if err := json.Unmarshal(d.Map, &overlay); err != nil {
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
	if d.BaseRevision > embedded.Revision {
		t.Errorf("taslağın temel revision'ı %d, gömülü harita %d", d.BaseRevision, embedded.Revision)
	}
}

// Seçici sayılan anahtarlar.
var draftSelectorKeys = map[string]bool{
	"selector": true, "ready": true, "list_button": true, "list_ready": true, "excel_button": true, "menu": true,
}

// randomID Luca jqx bileşenlerinin her açılışta değişen id'leri ve uzun
// onaltılık parçalar.
var randomID = regexp.MustCompile(`(?i)jqxwidget|[0-9a-f]{8}`)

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
		if draftSelectorKeys[key] {
			*out = append(*out, x)
		}
	}
}

func TestDraftTrialBalanceHasNoRandomID(t *testing.T) {
	data, _ := readDraft(t)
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
		if strings.Contains(s, "#") || randomID.MatchString(s) {
			t.Errorf("seçici id'ye dayanıyor: %q", s)
		}
	}
}

func TestValidateRejectsSameElementForEvidenceAndButton(t *testing.T) {
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	m.Import.Result = m.Import.UploadButton
	if err := m.Validate(); err == nil || !strings.Contains(err.Error(), "aynı öğe") {
		t.Fatalf("result = upload_button kabul edildi: %v", err)
	}
	m, _ = DefaultLucaMap()
	if m.Import.AfterUpload == nil {
		m.Import.AfterUpload = &AfterUploadMap{}
	}
	m.Import.AfterUpload.List = "#frm3 table"
	m.Import.AfterUpload.CutButton = "#frm3 table"
	if err := m.Validate(); err == nil || !strings.Contains(err.Error(), "after_upload") {
		t.Fatalf("list = cut_button kabul edildi: %v", err)
	}
}
