// Package notes yardımcının kullanıcıya söylediği bütün metinlerin tek
// listesi (#1045). Her metnin bir kodu vardır; arayüz kodu kendi dilinde
// yazar. tr.json burada gömülür (sunucuya ve günlüğe giden metin), en.json'u
// yalnız arayüz okur. İki dosyayı ui-react/check.mjs karşılaştırır.
package notes

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Note arayüze giden kod ve metnin içindeki değerler.
type Note struct {
	Code string            `json:"code"`
	Args map[string]string `json:"args,omitempty"`
}

//go:embed tr.json
var trJSON []byte

var placeholder = regexp.MustCompile(`\{\{(\w+)\}\}`)

type pattern struct {
	code string
	re   *regexp.Regexp
	// fixed değişmeyen harf sayısı: birden çok kalıp tutarsa en ayrıntılısı.
	fixed int
}

var texts, patterns = load()

func load() (map[string]string, []pattern) {
	all := map[string]string{}
	if err := json.Unmarshal(trJSON, &all); err != nil {
		panic("notes/tr.json: " + err.Error())
	}
	list := make([]pattern, 0, len(all))
	for code, text := range all {
		var re strings.Builder
		re.WriteString(`(?s)\A`)
		rest, fixed := text, 0
		for {
			m := placeholder.FindStringSubmatchIndex(rest)
			if m == nil {
				break
			}
			re.WriteString(regexp.QuoteMeta(rest[:m[0]]) + "(?P<" + rest[m[2]:m[3]] + ">.*?)")
			fixed += m[0]
			rest = rest[m[1]:]
		}
		re.WriteString(regexp.QuoteMeta(rest) + `\z`)
		list = append(list, pattern{code, regexp.MustCompile(re.String()), fixed + len(rest)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].fixed > list[j].fixed })
	return all, list
}

// Say kodun Türkçe metni; args yer tutucu adı ve değeri olarak çift çift
// verilir. Bilinmeyen kod programlama hatasıdır (TestEveryNoteIsKnown).
func Say(code string, args ...any) string {
	text, ok := texts[code]
	if !ok {
		panic("bilinmeyen metin: " + code)
	}
	pairs := make([]string, 0, len(args))
	for i := 0; i+1 < len(args); i += 2 {
		pairs = append(pairs, fmt.Sprintf("{{%v}}", args[i]), fmt.Sprint(args[i+1]))
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// Find metnin kodu ve değerleri. Metin bu listeden değilse (ör. Luca'nın ya
// da SGK'nın kendi iletisi) nil.
func Find(text string) *Note {
	if text == "" {
		return nil
	}
	for _, p := range patterns {
		m := p.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		n := &Note{Code: p.code}
		for i, name := range p.re.SubexpNames() {
			if name == "" {
				continue
			}
			if n.Args == nil {
				n.Args = map[string]string{}
			}
			n.Args[name] = m[i]
		}
		return n
	}
	return nil
}
