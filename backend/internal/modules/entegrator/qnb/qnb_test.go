package qnb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/furkanmeclis/go-ubltr/provider"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testfakes"
)

// Uydurma veriler: VKN'ler ve ETTN'ler gerçek bir mükellefe ait değil.
const ownVKN = "9000000017"

var base = time.Date(2026, 11, 10, 9, 0, 0, 0, istanbul)

func ubl(id string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" ` +
		`xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"><cbc:ID>` + id + `</cbc:ID></Invoice>`)
}

func sample() *testfakes.QNB {
	return &testfakes.QNB{Docs: []testfakes.QNBDoc{
		{ETTN: "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b01", Number: "QNB2026000000001", Incoming: true, Created: base, UBL: ubl("QNB2026000000001")},
		{ETTN: "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b02", Number: "QNB2026000000002", Incoming: true, Created: base.Add(24 * time.Hour), UBL: ubl("QNB2026000000002")},
		{ETTN: "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b03", Number: "ATL2026000000003", Created: base.Add(2 * time.Hour), UBL: ubl("ATL2026000000003")},
	}}
}

func open(t *testing.T, h http.Handler, user, pass string) *Provider {
	t.Helper()
	srv := testfakes.Serve(t, h)
	p, err := New(Config{Username: user, Password: pass, VKN: ownVKN, Endpoint: srv.URL, EArchiveEndpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func window(days int) provider.ListQuery {
	from := time.Date(2026, 11, 10, 0, 0, 0, 0, istanbul)
	return provider.ListQuery{Kind: provider.EInvoice, From: from, To: from.AddDate(0, 0, days).Add(-time.Nanosecond)}
}

func TestListInboxAndOutbox(t *testing.T) {
	f := sample()
	p := open(t, f, testfakes.QNBUsername, testfakes.QNBPassword)
	ctx := context.Background()
	in, err := p.ListInbox(ctx, window(1))
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Items) != 1 || in.Next != "" {
		t.Fatalf("inbox: %+v", in)
	}
	d := in.Items[0]
	if d.UUID != "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b01" || d.ID != "QNB2026000000001" || d.Direction != provider.Inbound ||
		d.SenderVKN != "1234567801" || d.ReceiverVKN != ownVKN || d.Payable != "1180.00" || d.Currency != "TRY" ||
		d.Profile != "TEMELFATURA" || d.IssueDate != "2026-11-10" || !d.CreatedAt.Equal(base) ||
		d.Status != provider.StatusUnknown || d.ProviderCode != "KABUL" {
		t.Fatalf("inbox item: %+v", d)
	}
	for _, want := range []string{"<vergiTcKimlikNo>" + ownVKN + "</vergiTcKimlikNo>", "<baslangicGelisTarihi>20261110</baslangicGelisTarihi>",
		"<belgeTuru>FATURA</belgeTuru>", "UsernameToken", "ser:gelenBelgeleriListele"} {
		if !strings.Contains(f.LastBody, want) {
			t.Errorf("request lacks %s:\n%s", want, f.LastBody)
		}
	}
	out, err := p.ListOutbox(ctx, window(1))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 1 || out.Items[0].Direction != provider.Outbound || out.Items[0].ID != "ATL2026000000003" {
		t.Fatalf("outbox: %+v", out)
	}
	if !strings.Contains(f.LastBody, "<baslangicGonderimTarihi>20261110</baslangicGonderimTarihi>") {
		t.Fatalf("outbox request:\n%s", f.LastBody)
	}
}

// Sayfalama: gün gün; Page.Next sonraki gündür, pencerenin son gününde biter.
func TestListPagesByDay(t *testing.T) {
	f := sample()
	p := open(t, f, testfakes.QNBUsername, testfakes.QNBPassword)
	q := window(3)
	var got []string
	for pages := 1; ; pages++ {
		page, err := p.ListInbox(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range page.Items {
			got = append(got, it.ID)
		}
		if page.Next == "" {
			if pages != 3 {
				t.Fatalf("%d pages, want 3", pages)
			}
			break
		}
		q.Cursor = page.Next
	}
	if strings.Join(got, ",") != "QNB2026000000001,QNB2026000000002" {
		t.Fatalf("listed %v", got)
	}
	want := "gelenBelgeleriListele 20261110|gelenBelgeleriListele 20261111|gelenBelgeleriListele 20261112"
	if strings.Join(f.Calls, "|") != want {
		t.Fatalf("calls %v", f.Calls)
	}
	if _, err := p.ListInbox(context.Background(), provider.ListQuery{Cursor: "dün"}); provider.KindOf(err) != provider.KindInvalidRequest {
		t.Fatalf("bad cursor: %v", err)
	}
}

// A window shorter than a day keeps only its own documents.
func TestListCutsToWindow(t *testing.T) {
	p := open(t, sample(), testfakes.QNBUsername, testfakes.QNBPassword)
	page, err := p.ListInbox(context.Background(), provider.ListQuery{From: base.Add(time.Hour), To: base.Add(3 * time.Hour)})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestEmptyList(t *testing.T) {
	p := open(t, &testfakes.QNB{}, testfakes.QNBUsername, testfakes.QNBPassword)
	page, err := p.ListInbox(context.Background(), window(1))
	if err != nil || page == nil || len(page.Items) != 0 || page.Next != "" {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestFetchUBL(t *testing.T) {
	f := sample()
	p := open(t, f, testfakes.QNBUsername, testfakes.QNBPassword)
	ctx := context.Background()
	res, err := p.Fetch(ctx, provider.FetchQuery{Kind: provider.EInvoice, Direction: provider.Outbound, UUID: "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b03"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ContentType != "application/xml" || !strings.Contains(string(res.Data), "ATL2026000000003") {
		t.Fatalf("fetch: %s", res.Data)
	}
	if !strings.Contains(f.LastBody, "ser:gidenBelgeleriIndir") || !strings.Contains(f.LastBody, "<belgeFormati>UBL</belgeFormati>") {
		t.Fatalf("request:\n%s", f.LastBody)
	}
	if _, err := p.Fetch(ctx, provider.FetchQuery{Direction: provider.Inbound, UUID: "00000000-0000-0000-0000-000000000000"}); provider.KindOf(err) != provider.KindNotFound {
		t.Fatalf("missing document: %v", err)
	}
	if _, err := p.Fetch(ctx, provider.FetchQuery{UUID: "x", Format: provider.FormatPDF}); provider.KindOf(err) != provider.KindInvalidRequest {
		t.Fatalf("pdf: %v", err)
	}
}

func TestFetchEArchive(t *testing.T) {
	f := &testfakes.QNB{EArchive: map[string][]byte{"6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b09": ubl("EAR2026000000009")}}
	p := open(t, f, testfakes.QNBUsername, testfakes.QNBPassword)
	res, err := p.Fetch(context.Background(), provider.FetchQuery{Kind: provider.EArchive, UUID: "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b09"})
	if err != nil || !strings.Contains(string(res.Data), "EAR2026000000009") {
		t.Fatalf("%v", err)
	}
	if len(f.Calls) != 1 || f.Calls[0] != "faturaSorgula 6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b09" ||
		!strings.Contains(f.LastBody, "ser:faturaSorgula") || !strings.Contains(f.LastBody, ownVKN) {
		t.Fatalf("request %v:\n%s", f.Calls, f.LastBody)
	}
	_, err = p.Fetch(context.Background(), provider.FetchQuery{Kind: provider.EArchive, UUID: "6a1d0c52-3a51-4c43-9c3b-6c1b0f0e0b08"})
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Kind != provider.KindNotFound || pe.Code != "AE00042" {
		t.Fatalf("missing e-Arşiv: %#v", err)
	}
}

func TestWrongPasswordIsAuth(t *testing.T) {
	p := open(t, sample(), testfakes.QNBUsername, "yanlis")
	_, err := p.ListInbox(context.Background(), window(1))
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Kind != provider.KindAuth || pe.Retryable {
		t.Fatalf("got %#v", err)
	}
}

// Doğrulanmamış uyarlayıcı: beklenmeyen yanıt boş liste değil, açık hatadır.
func TestUnexpectedAnswerIsAnError(t *testing.T) {
	f := sample()
	f.Odd = true
	p := open(t, f, testfakes.QNBUsername, testfakes.QNBPassword)
	_, err := p.ListInbox(context.Background(), window(1))
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Code != CodeUnexpectedResponse || pe.Kind != provider.KindUnknown || !strings.Contains(pe.Message, "gelenBelgeleriListeleResponse") {
		t.Fatalf("got %#v", err)
	}

	// An empty SOAP body is not an empty list either.
	empty := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<S:Envelope xmlns:S="http://schemas.xmlsoap.org/soap/envelope/"><S:Body></S:Body></S:Envelope>`))
	})
	p = open(t, empty, testfakes.QNBUsername, testfakes.QNBPassword)
	if _, err := p.ListInbox(context.Background(), window(1)); !errors.As(err, &pe) || pe.Code != CodeUnexpectedResponse {
		t.Fatalf("empty body: %#v", err)
	}

	// A listed document without an ETTN cannot be indexed.
	noETTN := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<S:Envelope xmlns:S="http://schemas.xmlsoap.org/soap/envelope/"><S:Body><ns2:gelenBelgeleriListeleResponse xmlns:ns2="x">` +
			`<return><belgeNumarasi>QNB2026000000001</belgeNumarasi></return></ns2:gelenBelgeleriListeleResponse></S:Body></S:Envelope>`))
	})
	p = open(t, noETTN, testfakes.QNBUsername, testfakes.QNBPassword)
	if _, err := p.ListInbox(context.Background(), window(1)); !errors.As(err, &pe) || pe.Code != CodeUnexpectedResponse {
		t.Fatalf("no ETTN: %#v", err)
	}
}

func TestUnknownOperationFault(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<S:Envelope xmlns:S="http://schemas.xmlsoap.org/soap/envelope/"><S:Body><S:Fault><faultcode>S:Client</faultcode>` +
			`<faultstring>Cannot find dispatch method for {http://service.connector.uut.cs.com.tr/}gelenBelgeleriListele</faultstring></S:Fault></S:Body></S:Envelope>`))
	})
	p := open(t, h, testfakes.QNBUsername, testfakes.QNBPassword)
	_, err := p.ListInbox(context.Background(), window(1))
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Code != CodeUnexpectedResponse || pe.Retryable {
		t.Fatalf("got %#v", err)
	}
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	p, err := New(Config{Username: "u", Password: "p", VKN: ownVKN, Endpoint: srv.URL, HTTP: &http.Client{Timeout: 200 * time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = p.ListInbox(context.Background(), window(1))
	if provider.KindOf(err) != provider.KindTimeout {
		t.Fatalf("got %v (%s)", err, provider.KindOf(err))
	}
	if time.Since(start) > 1500*time.Millisecond {
		t.Fatal("did not stop at the client timeout")
	}
}

func TestEndpoints(t *testing.T) {
	if _, err := New(Config{Username: "u", Password: "p", VKN: ownVKN}); err == nil || !strings.Contains(err.Error(), "canlı servis adresi") {
		t.Fatalf("live without address: %v", err)
	} else {
		var pe *provider.Error
		if !errors.As(err, &pe) || pe.Code != CodeEndpointMissing {
			t.Fatalf("%#v", err)
		}
	}
	p, err := New(Config{Username: "u", Password: "p", VKN: ownVKN, Test: true})
	if err != nil || p.ws.URL != TestEndpoint || p.earsiv.URL != EArchiveTestEndpoint {
		t.Fatalf("test endpoints: %v", err)
	}
	pp, err := Open(provider.Config{Username: "u", Password: "p", VKN: ownVKN, Options: map[string]string{"endpoint": "https://connector.efinans.com.tr/ws"}})
	if err != nil || pp.(*Provider).ws.URL != "https://connector.efinans.com.tr/ws" || pp.(*Provider).earsiv != nil {
		t.Fatalf("live from options: %v", err)
	}
	if _, err := pp.(*Provider).Fetch(context.Background(), provider.FetchQuery{Kind: provider.EArchive, UUID: "x"}); err == nil {
		t.Fatal("e-Arşiv without address")
	}
	if _, err := New(Config{Username: "u", Password: "p", Test: true}); provider.KindOf(err) != provider.KindInvalidRequest {
		t.Fatalf("no VKN: %v", err)
	}
	if _, err := New(Config{Username: "u", VKN: ownVKN, Test: true}); provider.KindOf(err) != provider.KindAuth {
		t.Fatalf("no password: %v", err)
	}
}

func TestFaultKinds(t *testing.T) {
	cases := []struct {
		msg  string
		want provider.ErrorKind
	}{
		{"Kullanıcı adı veya şifre hatalı", provider.KindAuth},
		{"Authentication failed", provider.KindAuth},
		{"Bu kullanıcının web servis yetkisi yok", provider.KindPermission},
		{"Belge bulunamadı", provider.KindNotFound},
		{"İşlem zaman aşımına uğradı", provider.KindTimeout},
		{"Cannot find dispatch method for {x}y", provider.KindUnknown},
		{"beklenmeyen", provider.KindUnknown},
	}
	for _, c := range cases {
		if got := faultKind(c.msg); got != c.want {
			t.Errorf("%q: %s, want %s", c.msg, got, c.want)
		}
	}
}

// "Kayıt bulunamadı" hatası bir yanıttır (boş gün); yanlış adresin 404'ü ise
// boş liste sayılmaz.
func TestNotFoundFaultVersusWrongAddress(t *testing.T) {
	fault := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<S:Envelope xmlns:S="http://schemas.xmlsoap.org/soap/envelope/"><S:Body><S:Fault><faultcode>S:Server</faultcode>` +
			`<faultstring>Kayıt bulunamadı</faultstring></S:Fault></S:Body></S:Envelope>`))
	})
	p := open(t, fault, testfakes.QNBUsername, testfakes.QNBPassword)
	page, err := p.ListInbox(context.Background(), window(1))
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("not found fault: %+v %v", page, err)
	}
	p = open(t, http.NotFoundHandler(), testfakes.QNBUsername, testfakes.QNBPassword)
	if _, err := p.ListInbox(context.Background(), window(1)); err == nil {
		t.Fatal("HTTP 404 listed as empty")
	}
}
