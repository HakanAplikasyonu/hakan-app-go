package webservice_test

import (
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/denizbank"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/garanti"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/kuveytturk"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/vakifbank"
)

// Oğuz: "Bankalarda sadece Vakıfbank vardı." The catalog lists every bank
// with a statement layout; only banks with an adapter are live.
func TestCatalogListsUploadBanks(t *testing.T) {
	reg := webservice.Registry{"vakifbank": func(string) webservice.Adapter { return vakifbank.New("http://127.0.0.1:1", nil) }}
	cat := reg.Catalog()
	by := map[string]webservice.CatalogEntry{}
	for _, e := range cat {
		if _, dup := by[e.BankID]; dup {
			t.Fatalf("%s twice", e.BankID)
		}
		by[e.BankID] = e
		if e.Name == "" || e.Name == e.BankID {
			t.Errorf("%s: name %q", e.BankID, e.Name)
		}
		if !e.Live && !e.StatementUpload {
			t.Errorf("%s offers nothing", e.BankID)
		}
	}
	for _, id := range statement.UploadBanks() {
		if e, ok := by[id]; !ok || !e.StatementUpload {
			t.Errorf("%s missing as statement upload: %+v", id, e)
		}
	}
	if len(cat) < 11 {
		t.Fatalf("catalog %d banks", len(cat))
	}
	if v := by["vakifbank"]; !v.Live || !v.StatementUpload {
		t.Fatalf("vakifbank %+v", v)
	}
	if g := by["garanti"]; g.Live || !g.StatementUpload || g.Name != "Garanti BBVA" {
		t.Fatalf("garanti %+v", g)
	}
	for id, e := range by {
		if e.Live && id != "vakifbank" {
			t.Errorf("%s shown live without an adapter", id)
		}
	}
}

// A live-only bank (adapter, no layout) is still listed, marked live.
func TestCatalogLiveOnly(t *testing.T) {
	reg := webservice.Registry{"ornekbank": func(string) webservice.Adapter { return vakifbank.New("http://127.0.0.1:1", nil) }}
	cat := reg.Catalog()
	last := cat[len(cat)-1]
	if last.BankID != "ornekbank" || !last.Live || last.StatementUpload {
		t.Fatalf("last %+v", last)
	}
}

// Adapters written from public summaries only are live but unverified:
// the panel shows "Web servisi (doğrulanmadı)". Vakıfbank and upload-only
// banks stay verified.
func TestCatalogUnverifiedAdapters(t *testing.T) {
	reg := webservice.Registry{
		"vakifbank":   func(string) webservice.Adapter { return vakifbank.New("http://127.0.0.1:1", nil) },
		"denizbank":   func(string) webservice.Adapter { return denizbank.New("", nil) },
		"garanti":     func(string) webservice.Adapter { return garanti.New("", "", nil) },
		"kuveyt_turk": func(string) webservice.Adapter { return kuveytturk.New("", "", nil) },
	}
	by := map[string]webservice.CatalogEntry{}
	for _, e := range reg.Catalog() {
		by[e.BankID] = e
	}
	if v := by["vakifbank"]; !v.Live || !v.Verified {
		t.Fatalf("vakifbank %+v", v)
	}
	for _, id := range []string{"denizbank", "garanti", "kuveyt_turk"} {
		if e := by[id]; !e.Live || e.Verified || !e.StatementUpload {
			t.Errorf("%s %+v", id, e)
		}
	}
	if e := by["akbank"]; e.Live || !e.Verified {
		t.Errorf("akbank %+v", e)
	}
	for _, id := range []string{"denizbank", "garanti", "kuveyt_turk"} {
		a, _ := reg.Get(id, webservice.EnvProduction)
		if a.BankID() != id || a.SourceSystem() != "bank_"+id {
			t.Errorf("%s: bank id %q source %q", id, a.BankID(), a.SourceSystem())
		}
	}
}
