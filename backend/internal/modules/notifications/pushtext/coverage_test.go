package pushtext

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Every catalog entry has a full Turkish and English text of its own (#1074):
// no empty part, no generic text, only whitelisted variables, and a text that
// still reads without any variable.
func TestCatalogTextsComplete(t *testing.T) {
	safe := map[string]bool{}
	for _, v := range SafeVars {
		safe[v] = true
	}
	for key, p := range catalog {
		for locale, txt := range map[string]Text{"tr": p.tr, "en": p.en} {
			if strings.TrimSpace(txt.Title) == "" || strings.TrimSpace(txt.Body) == "" {
				t.Errorf("%s (%s): empty title or body", key, locale)
			}
			if txt.Title == fallback.tr.Title || txt.Title == fallback.en.Title || txt.Body == fallback.tr.Body || txt.Body == fallback.en.Body {
				t.Errorf("%s (%s): uses the generic text", key, locale)
			}
			for _, m := range placeholderRE.FindAllStringSubmatch(txt.Title+" "+txt.Body, -1) {
				if !safe[m[1]] {
					t.Errorf("%s (%s): variable %q is not in SafeVars", key, locale, m[1])
				}
			}
		}
		if strings.ContainsAny(p.en.Title+p.en.Body, "ğĞüÜşŞıİöÖçÇ") {
			t.Errorf("%s: English text has Turkish letters: %+v", key, p.en)
		}
		if strings.Contains(key, "+") {
			continue
		}
		for _, locale := range []string{"tr", "en"} {
			got, generic := For(key, locale, nil), For("", locale, nil)
			if got.Title == generic.Title || got.Body == generic.Body || strings.Contains(got.Title+got.Body, "{{") {
				t.Errorf("%s (%s): without variables the push is %+v", key, locale, got)
			}
		}
	}
}

func TestResolveOrder(t *testing.T) {
	for _, c := range []struct {
		name string
		in   []string
		want string
	}{
		{"kind wins", []string{"doc_task", "doc_tasks.requested", "doc_tasks.requested"}, "doc_task"},
		{"shared kind falls to template", []string{"official_notice", "official_notices.due", "official_notices.due"}, "official_notices.due"},
		{"no kind falls to source event", []string{"", "", "vat.report_ready"}, "vat.report_ready"},
		{"unknown everywhere keeps the first", []string{"", "sample.unknown", "sample.other"}, "sample.unknown"},
		{"nothing", []string{"", " "}, ""},
	} {
		if got := Resolve(c.in...); got != c.want {
			t.Errorf("%s: Resolve(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// dynamicSites lists, for every place that builds a notification whose kind
// cannot be read from the source (a variable or a parameter), the kinds it
// sends. Key: file under backend/internal + ":" + function.
var dynamicSites = map[string][]string{
	"modules/receipts/usecase/notify.go:notifyDecision": {"receipt_approved", "receipt_rejected"},
	"modules/vatforecast/watch/watch.go:notifyOffice":   {"vat.threshold_exceeded", "vat.status_changed"},
	"modules/doctasks/requests.go:enqueue":              {"doc_task", "doc_task_submitted"},
	"modules/officialnotices/notify.go:send":            {"official_notices.recorded", "official_notices.due"},
	"modules/agenttasks/sgk.go:notifySGK":               {"sgk_captcha", "sgk_done", "sgk_failed", "sgk_offline"},
	"modules/agenttasks/reports.go:notifyReport":        {"luca_report_ready", "luca_report_failed"},
	"modules/notifications/handler/handler.go:Send":     {"notifications.send"},
}

// Every notification the backend builds for the in-app or push channel is
// mirrored to the phone. This reads the backend sources and fails when one of
// them has no push text: add the kind to the catalog (Turkish and English),
// and to dynamicSites when the kind is not a constant at the call site.
func TestEveryNotificationKindHasPushText(t *testing.T) {
	src := loadSources(t, filepath.Join("..", "..", ".."))
	seen := map[string]bool{}
	sites := 0
	for _, f := range src.files {
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok || typeName(lit.Type) != "EnqueueInput" {
					return true
				}
				fields := map[string]ast.Expr{}
				for _, el := range lit.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Key.(*ast.Ident); ok {
							fields[id.Name] = kv.Value
						}
					}
				}
				if !src.mayReachPhone(f, fields["Channels"]) {
					return true
				}
				sites++
				site := f.rel + ":" + fn.Name.Name
				var tried []string
				for _, c := range []candidate{src.payloadKind(f, fields["Payload"]), src.value(f, fields["TemplateCode"]), src.value(f, fields["SourceEvent"])} {
					if c.absent {
						continue
					}
					if !c.resolved {
						kinds, ok := dynamicSites[site]
						if !ok {
							t.Errorf("%s: the notification kind is not a constant here; list the kinds it sends in dynamicSites", site)
						}
						seen[site] = true
						for _, k := range kinds {
							if !Known(k) {
								t.Errorf("%s: kind %q has no push text", site, k)
							}
						}
						return true
					}
					if Known(c.text) {
						return true
					}
					tried = append(tried, c.text)
				}
				t.Errorf("%s: no push text for %q; the phone would show the generic text", site, tried)
				return true
			})
		}
	}
	if sites < 20 {
		t.Fatalf("only %d notification call sites found; the source scan is broken", sites)
	}
	var stale []string
	for site := range dynamicSites {
		if !seen[site] {
			stale = append(stale, site)
		}
	}
	sort.Strings(stale)
	for _, site := range stale {
		t.Errorf("dynamicSites entry %q matches no call site; fix or remove it", site)
	}
}

type candidate struct {
	absent   bool
	resolved bool
	text     string
}

type sourceFile struct {
	rel     string // slash path under backend/internal
	dir     string // slash directory under backend/internal
	ast     *ast.File
	imports map[string]string // local name → directory under backend/internal
}

type sources struct {
	files  []*sourceFile
	consts map[string]map[string]ast.Expr // dir → name → value
	owner  map[string]map[string]*sourceFile
}

// loadSources parses every non-test Go file under root (backend/internal).
func loadSources(t *testing.T, root string) *sources {
	t.Helper()
	s := &sources{consts: map[string]map[string]ast.Expr{}, owner: map[string]map[string]*sourceFile{}}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		f := &sourceFile{rel: rel, dir: slashDir(rel), ast: parsed, imports: map[string]string{}}
		for _, imp := range parsed.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			i := strings.Index(p, "/internal/")
			if i < 0 {
				continue
			}
			dir := p[i+len("/internal/"):]
			name := dir[strings.LastIndex(dir, "/")+1:]
			if imp.Name != nil {
				name = imp.Name.Name
			}
			f.imports[name] = dir
		}
		for _, decl := range parsed.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				if len(vs.Values) != len(vs.Names) {
					continue
				}
				for i, name := range vs.Names {
					if s.consts[f.dir] == nil {
						s.consts[f.dir] = map[string]ast.Expr{}
						s.owner[f.dir] = map[string]*sourceFile{}
					}
					s.consts[f.dir][name.Name] = vs.Values[i]
					s.owner[f.dir][name.Name] = f
				}
			}
		}
		s.files = append(s.files, f)
		return nil
	})
	if err != nil {
		t.Fatalf("read backend sources: %v", err)
	}
	return s
}

func slashDir(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return "."
}

func typeName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	}
	return ""
}

// value reads a string expression: a literal, a constant of this or an
// imported backend package, or a concatenation of those.
func (s *sources) value(f *sourceFile, e ast.Expr) candidate {
	if e == nil {
		return candidate{absent: true}
	}
	text, ok := s.str(f, e, 0)
	if !ok {
		return candidate{}
	}
	if text == "" {
		return candidate{absent: true}
	}
	return candidate{resolved: true, text: text}
}

func (s *sources) str(f *sourceFile, e ast.Expr, depth int) (string, bool) {
	if depth > 8 {
		return "", false
	}
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		text, err := strconv.Unquote(v.Value)
		return text, err == nil
	case *ast.ParenExpr:
		return s.str(f, v.X, depth+1)
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		left, ok := s.str(f, v.X, depth+1)
		if !ok {
			return "", false
		}
		right, ok := s.str(f, v.Y, depth+1)
		return left + right, ok
	case *ast.Ident:
		return s.constant(f.dir, v.Name, depth)
	case *ast.SelectorExpr:
		pkg, ok := v.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		dir, ok := f.imports[pkg.Name]
		if !ok {
			return "", false
		}
		return s.constant(dir, v.Sel.Name, depth)
	}
	return "", false
}

func (s *sources) constant(dir, name string, depth int) (string, bool) {
	e, ok := s.consts[dir][name]
	if !ok {
		return "", false
	}
	return s.str(s.owner[dir][name], e, depth+1)
}

// payloadKind reads the "kind" of a Payload map literal.
func (s *sources) payloadKind(f *sourceFile, e ast.Expr) candidate {
	if e == nil {
		return candidate{absent: true}
	}
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return candidate{}
	}
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return candidate{}
		}
		if key, ok := s.str(f, kv.Key, 0); ok && key == "kind" {
			return s.value(f, kv.Value)
		}
	}
	return candidate{absent: true}
}

// mayReachPhone is false only when Channels is a literal list without the
// in-app and push channels (e-mail or SMS only).
func (s *sources) mayReachPhone(f *sourceFile, e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return true
	}
	for _, el := range lit.Elts {
		ch, ok := s.str(f, el, 0)
		if !ok || ch == "inapp" || ch == "push" {
			return true
		}
	}
	return false
}
