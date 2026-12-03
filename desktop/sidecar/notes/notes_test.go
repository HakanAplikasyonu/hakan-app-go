package notes

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func placeholders(text string) []string {
	var out []string
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// TestEnglishIsComplete her metnin İngilizcesi var; İngilizcede kullanılan
// değerler Türkçesinde de var.
func TestEnglishIsComplete(t *testing.T) {
	raw, err := os.ReadFile("en.json")
	if err != nil {
		t.Fatal(err)
	}
	en := map[string]string{}
	if err := json.Unmarshal(raw, &en); err != nil {
		t.Fatal(err)
	}
	for code, text := range texts {
		if en[code] == "" {
			t.Errorf("en.json: %q eksik", code)
		}
		for _, p := range placeholders(en[code]) {
			if !slices.Contains(placeholders(text), p) {
				t.Errorf("%s: {{%s}} yalnız İngilizcede var", code, p)
			}
		}
	}
	for code := range en {
		if texts[code] == "" {
			t.Errorf("tr.json: %q eksik", code)
		}
	}
}

// TestFindReturnsSameCode söylenen her metnin kodu ve değerleri geri bulunur.
func TestFindReturnsSameCode(t *testing.T) {
	for code, text := range texts {
		args, want := []any{}, map[string]string{}
		for i, p := range placeholders(text) {
			v := "değer " + strconv.Itoa(i) + " (x)"
			args, want[p] = append(args, p, v), v
		}
		n := Find(Say(code, args...))
		if n == nil || n.Code != code {
			t.Errorf("%s: bulunan %+v", code, n)
			continue
		}
		for p, v := range want {
			if n.Args[p] != v {
				t.Errorf("%s: %s = %q, beklenen %q", code, p, n.Args[p], v)
			}
		}
	}
	if n := Find("Luca'nın kendi iletisi"); n != nil {
		t.Errorf("listede olmayan metin: %+v", n)
	}
}

// textCalls son bağımsız değişkenleri kullanıcıya gösterilen çağrılar;
// textFields kullanıcıya gösterilen alanlar.
var (
	textCalls  = map[string]bool{"setNote": true, "setWaiting": true, "progress": true, "message": true, "setDiscoveryMessage": true, "reject": true}
	textFields = map[string]bool{"ErrorMessage": true, "LucaMessage": true, "Reason": true, "Message": true, "ConfirmMessage": true, "PostMessage": true, "ManualMessage": true, "Warning": true, "LastError": true,
		"Title": true, "Hint": true, "Expect": true, "Saw": true, "title": true, "expect": true, "DiscoveryNotice": true}
)

// TestHelperTextsHaveCodes yardımcı ve ajan kullanıcıya hazır metin yazmaz:
// metin notes.Say ile, bilinen kod ve doğru değerlerle söylenir.
func TestHelperTextsHaveCodes(t *testing.T) {
	var files []string
	for _, dir := range []string{"../helper", "../agent"} {
		m, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	fset, used := token.NewFileSet(), map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ready := func(e ast.Expr) {
			if text := readyText(e); text != "" {
				t.Errorf("%s: hazır metin %q; notes/tr.json ve en.json'a yazıp notes.Say kullanın", fset.Position(e.Pos()), text)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				name := callName(n.Fun)
				if name == "Say" {
					checkSay(t, fset, n, used)
				}
				if textCalls[name] && len(n.Args) > 0 {
					args := n.Args[len(n.Args)-1:]
					switch name {
					case "setNote":
						args = n.Args
					case "reject":
						args = n.Args[:1]
					}
					for _, a := range args {
						ready(a)
					}
				}
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && textFields[k.Name] {
					ready(n.Value)
				}
			case *ast.AssignStmt:
				for i, l := range n.Lhs {
					if s, ok := l.(*ast.SelectorExpr); ok && textFields[s.Sel.Name] && len(n.Lhs) == len(n.Rhs) {
						ready(n.Rhs[i])
					}
				}
			}
			return true
		})
	}
	for code := range texts {
		if !used[code] {
			t.Errorf("%q hiçbir yerde kullanılmıyor", code)
		}
	}
}

func callName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.Ident:
		return e.Name
	}
	return ""
}

// readyText ifadenin içindeki Türkçe (ya da cümle olan) sabit metin.
func readyText(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if v, err := strconv.Unquote(e.Value); err == nil && strings.Contains(strings.TrimSpace(v), " ") {
			return v
		}
	case *ast.BinaryExpr:
		return readyText(e.X) + readyText(e.Y)
	case *ast.CallExpr:
		if callName(e.Fun) == "Sprintf" && len(e.Args) > 0 {
			return readyText(e.Args[0])
		}
	}
	return ""
}

func checkSay(t *testing.T, fset *token.FileSet, n *ast.CallExpr, used map[string]bool) {
	t.Helper()
	lit, ok := n.Args[0].(*ast.BasicLit)
	if !ok {
		return // kod değişkende (post.go); kodlar yine listede olmalı, Say durur
	}
	code, _ := strconv.Unquote(lit.Value)
	used[code] = true
	text, ok := texts[code]
	if !ok {
		t.Errorf("%s: bilinmeyen kod %q", fset.Position(n.Pos()), code)
		return
	}
	var got []string
	for i := 1; i < len(n.Args); i += 2 {
		if l, ok := n.Args[i].(*ast.BasicLit); ok {
			v, _ := strconv.Unquote(l.Value)
			got = append(got, v)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, placeholders(text)) {
		t.Errorf("%s: %s için verilen %v, gereken %v", fset.Position(n.Pos()), code, got, placeholders(text))
	}
}
