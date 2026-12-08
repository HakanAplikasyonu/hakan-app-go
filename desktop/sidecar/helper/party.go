package helper

// Senaryo 1 (tasarım §0.1): Luca'da cari sorgula, yoksa sıradaki kodla aç,
// kodu HAKAN'a yaz. Bu dosya ekransız kısmı içerir: eşleştirme, sıradaki
// kodun üretimi ve hesap planı aktarım dosyası.

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// PartyItem sunucunun gönderdiği, Luca'da aranacak / açılacak cari.
type PartyItem struct {
	VKN       string `json:"vkn"`
	Name      string `json:"name"`
	Parent    string `json:"parent"` // 120, 320 …
	TaxOffice string `json:"tax_office,omitempty"`
	Address   string `json:"address,omitempty"`
}

// CodeRule bir ana hesabın alt hesap kod deseni (ofis / mükellef ayarı,
// keşifte Luca'daki gerçek kodlardan çıkarılır). Prefix "320.01.E", Width 3
// → 320.01.E001, 320.01.E002 …
type CodeRule struct {
	Prefix string `json:"prefix"`
	Width  int    `json:"width"`
}

// Cari sonuç durumları (tasarım §2.4).
const (
	PartyFound   = "found"
	PartyCreated = "created"
	PartyFailed  = "failed"
)

// PartyResult bir carinin sonucu.
type PartyResult struct {
	VKN    string `json:"vkn"`
	Parent string `json:"parent"`
	Code   string `json:"code,omitempty"`
	Name   string `json:"name,omitempty"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// PlannedParty açılacak cari ve ona verilen kod.
type PlannedParty struct {
	Item PartyItem
	Code string
}

// PlanParties her cariyi Luca hesap planında VKN ile arar. Bulunanlar
// "found"; bulunamayanlara o ana hesabın sıradaki kodu verilir.
func PlanParties(items []PartyItem, accounts []Account, rules map[string]CodeRule) (found []PartyResult, create []PlannedParty, failed []PartyResult) {
	taken := map[string]bool{}
	for _, a := range accounts {
		taken[a.Code] = true
	}
	seen := map[string]bool{}
	for _, it := range items {
		vkn := digits(it.VKN)
		parent := strings.TrimSpace(it.Parent)
		key := parent + "|" + vkn
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(vkn) != 10 && len(vkn) != 11 {
			failed = append(failed, PartyResult{VKN: it.VKN, Parent: parent, Status: PartyFailed, Reason: notes.Say("party_tax_invalid")})
			continue
		}
		if parent == "" {
			failed = append(failed, PartyResult{VKN: vkn, Status: PartyFailed, Reason: notes.Say("party_parent_missing")})
			continue
		}
		if a, ok := findAccount(accounts, parent, vkn); ok {
			found = append(found, PartyResult{VKN: vkn, Parent: parent, Code: a.Code, Name: a.Name, Status: PartyFound})
			continue
		}
		code, err := NextCode(parent, taken, rules[parent])
		if err != nil {
			failed = append(failed, PartyResult{VKN: vkn, Parent: parent, Status: PartyFailed, Reason: err.Error()})
			continue
		}
		taken[code] = true
		it.VKN = vkn
		it.Parent = parent
		create = append(create, PlannedParty{Item: it, Code: code})
	}
	return found, create, failed
}

// findAccount ana hesabın altında VKN'si tutan hesap.
func findAccount(accounts []Account, parent, vkn string) (Account, bool) {
	for _, a := range accounts {
		if a.VKN == vkn && strings.HasPrefix(a.Code, parent+".") {
			return a, true
		}
	}
	return Account{}, false
}

var trailingDigits = regexp.MustCompile(`^(.*?)(\d+)$`)

// NextCode ana hesap altındaki en büyük kodun bir fazlası (E10 → E11,
// 001 → 002). Kural varsa yalnızca kuralın önekiyle başlayan kodlara bakar;
// hiç alt hesap yoksa kuralın ilk kodu, kural da yoksa backend hesap planı
// şablonunun varsayılan düzeni (120.01.001) kullanılır.
func NextCode(parent string, taken map[string]bool, rule CodeRule) (string, error) {
	type cand struct {
		prefix string
		n      int
		width  int
		depth  int
		code   string
	}
	var cands []cand
	for code := range taken {
		if !strings.HasPrefix(code, parent+".") {
			continue
		}
		if rule.Prefix != "" && !strings.HasPrefix(code, rule.Prefix) {
			continue
		}
		m := trailingDigits.FindStringSubmatch(code)
		if m == nil {
			continue
		}
		if rule.Prefix != "" && m[1] != rule.Prefix {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		cands = append(cands, cand{prefix: m[1], n: n, width: len(m[2]), depth: strings.Count(code, "."), code: code})
	}
	var prefix string
	var n, width int
	if len(cands) == 0 {
		switch {
		case rule.Prefix != "":
			prefix, n, width = rule.Prefix, 0, max(rule.Width, 1)
		default:
			prefix, n, width = parent+".01.", 0, 3
		}
	} else {
		// En derin seviye (cari alt hesapları), sonra en büyük kodun öneki,
		// o önekte en büyük sayı.
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].depth != cands[j].depth {
				return cands[i].depth > cands[j].depth
			}
			return cands[i].code > cands[j].code
		})
		prefix = cands[0].prefix
		for _, c := range cands {
			if c.depth == cands[0].depth && c.prefix == prefix && c.n >= n {
				n, width = c.n, max(width, c.width)
			}
		}
		if rule.Width > width {
			width = rule.Width
		}
	}
	for i := 0; i < 100000; i++ {
		n++
		code := fmt.Sprintf("%s%0*d", prefix, width, n)
		if !taken[code] {
			return code, nil
		}
	}
	return "", errors.New("sıradaki cari kodu üretilemedi")
}

// groupNames ara hesap açılırken yazılan ad (ana hesaba göre).
var groupNames = map[string]string{"120": "ALICILAR", "320": "SATICILAR"}

// WithGroups açılacak carilerin önüne Luca'da henüz olmayan ara hesapları
// koyar (120.01.001 için 120.01): Luca'da alt hesap, üstü açık değilse
// açılmaz. Ana hesap (120) Luca'nın standart planında hep vardır.
func WithGroups(create []PlannedParty, accounts []Account) []PlannedParty {
	have := map[string]bool{}
	for _, a := range accounts {
		have[a.Code] = true
	}
	var out []PlannedParty
	for _, c := range create {
		parts := strings.Split(c.Code, ".")
		for i := 2; i < len(parts); i++ {
			group := strings.Join(parts[:i], ".")
			if have[group] {
				continue
			}
			have[group] = true
			name := groupNames[parts[0]]
			if name == "" {
				name = group
			}
			out = append(out, PlannedParty{Code: group, Item: PartyItem{Name: name, Parent: parts[0]}})
		}
		have[c.Code] = true
		out = append(out, c)
	}
	return out
}

// BuildPlanFile yeni carileri Luca hesap planı aktarım dosyası olarak yazar
// (biçim haritada; backend hesap_plani şablonuyla aynı varsayılanlar).
func BuildPlanFile(pf PlanFileMap, rows []PlannedParty) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	if pf.Separator != "" {
		w.Comma = []rune(pf.Separator)[0]
	}
	w.UseCRLF = pf.LineEnding != "lf"
	if pf.Header {
		var head []string
		for _, c := range pf.Columns {
			head = append(head, c.Title)
		}
		if err := w.Write(head); err != nil {
			return nil, err
		}
	}
	for _, r := range rows {
		vals := map[string]string{"code": r.Code, "name": clip(r.Item.Name, 250), "tax_office": r.Item.TaxOffice, "address": clip(r.Item.Address, 250)}
		if len(r.Item.VKN) == 11 {
			vals["tckn"] = r.Item.VKN
		} else {
			vals["tax_no"] = r.Item.VKN
		}
		var rec []string
		for _, c := range pf.Columns {
			rec = append(rec, vals[c.Key])
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if strings.EqualFold(pf.Encoding, "utf-8") {
		return out, nil
	}
	enc, err := encoding.ReplaceUnsupported(charmap.Windows1254.NewEncoder()).Bytes(out)
	if err != nil {
		return nil, fmt.Errorf("dosya Türkçe Windows kodlamasına çevrilemedi: %w", err)
	}
	return enc, nil
}
