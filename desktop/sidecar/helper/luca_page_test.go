package helper

// Ara katmanın Luca penceresi: gerçek Luca'nın çerçeve düzeni (frm4'te şirket
// ve dönem kutuları, "Tamam", musteriBilgileri.do). Uydurma değerler.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/gateway"
)

// frameLuca seçimi yalnız "Tamam" ile sunucuya giden Luca.
type frameLuca struct {
	srv *httptest.Server

	mu       sync.Mutex
	company  string
	period   string
	switches int
	// deaf Luca "Tamam"a uymaz (eski şirkette kalır).
	deaf bool
	// renewed "Yenile"ye basıldı.
	renewed chan struct{}
	// ended bitti.jq'nun yanıtı.
	ended func(w http.ResponseWriter)
}

func (c *frameLuca) vkn() string {
	if c.company == "222" {
		return "2222222222"
	}
	return "1111111111"
}

func newFrameLuca(t *testing.T) *frameLuca {
	t.Helper()
	c := &frameLuca{company: "111", period: "1126"}
	mux := http.NewServeMux()
	mux.HandleFunc("/Luca/luca.do", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, `<div id="oturum">Luca</div><iframe id="frm1" src="headerFrame.do"></iframe><iframe id="frm4" src="TopFrameAction.do"></iframe>`)
	})
	mux.HandleFunc("/Luca/headerFrame.do", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, `<p>Şu an ESKI FIRMA şirketinin 01/01/2020-31/12/2020 döneminde çalışıyorsunuz! Vergi No: 9999999999</p>`)
	})
	mux.HandleFunc("/Luca/TopFrameAction.do", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if id := r.URL.Query().Get("SIRKET_ID"); id != "" {
			c.switches++
			if !c.deaf {
				c.company, c.period = id, r.URL.Query().Get("DONEM_ID")
			}
		}
		htmlPage(w, `<form><select id="SirketCombo" name="SirketCombo" onchange="loadDonem();showButton()"></select><select id="DonemCombo" name="DonemCombo" onchange="showButton()"></select></form><div id="SirName"></div>
<script>
var sirketDonem=new Array();
sirketDonem[0]=new Array('0','','0','');
sirketDonem[1]=new Array('111','ORNEK BIR','0','','','1125','01/01/2025','31/12/2025','1','1126','01/01/2026','31/12/2026','1');
sirketDonem[2]=new Array('222','ORNEK IKI','0','','','2226','01/01/2026','31/12/2026','2');
var s=document.forms[0].SirketCombo,d=document.forms[0].DonemCombo;
for(var m=0;m<sirketDonem.length;m++)s.options[m]=new Option(sirketDonem[m][1],sirketDonem[m][0]);
function loadDonem(){d.options.length=0;d.options[0]=new Option('','0');var r=sirketDonem[s.selectedIndex];for(var m=5,i=1;m<r.length;m+=4,i++)d.options[i]=new Option(r[m+1]+' - '+r[m+2],r[m]);d.selectedIndex=d.length>1?1:0}
function showButton(){document.getElementById('SirName').innerHTML="<button type='button' class='green' onclick='formSubmit()'>Tamam</button>"}
function formSubmit(){location='TopFrameAction.do?SIRKET_ID='+s.value+'&DONEM_ID='+d.value}
s.value='`+c.company+`';loadDonem();d.value='`+c.period+`';
</script>`)
	})
	mux.HandleFunc("/Luca/musteriBilgileri.do", func(w http.ResponseWriter, _ *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		year := "20" + c.period[2:]
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<script>var __SESSION = {"DONEM_BAS":"01/01/%[1]s","DONEM_BIT":"31/12/%[1]s","DONEM_ID":"%[2]s","SIRKET_ID":"%[3]s","SINIF":"1"}</script>Şu an <b>ORNEK</b> şirketinin <b>01/01/%[1]s-31/12/%[1]s</b> döneminde çalışıyorsunuz! Vergi No: <b>%[4]s</b>`, year, c.period, c.company, c.vkn())
	})
	mux.HandleFunc("/Luca/yenile.do", func(http.ResponseWriter, *http.Request) { c.renewed <- struct{}{} })
	mux.HandleFunc("/Luca/bitti.jq", func(w http.ResponseWriter, _ *http.Request) { c.ended(w) })
	mux.HandleFunc("/Luca/yanki.jq", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte{0, 255, 128, 10})
		_, _ = fmt.Fprint(w, r.Method, " ", r.Header.Get("Content-Type"))
	})
	c.srv = httptest.NewServer(mux)
	t.Cleanup(c.srv.Close)
	return c
}

func frameHelper(t *testing.T, c *frameLuca) *Helper {
	t.Helper()
	h := newTestHelper(t, &fakeLuca{srv: c.srv}, make(chan Event, 64))
	h.Map.StartURL = c.srv.URL + "/Luca/luca.do"
	h.Map.Company.Select = "#frm4 >> select[name='SirketCombo']"
	h.Map.Company.PeriodSelect = "#frm4 >> select[name='DonemCombo']"
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	if err := h.EnsureSession(testCtx(t)); err != nil {
		t.Fatal(err)
	}
	if err := h.withOp(testCtx(t), func(ctx context.Context) error { return h.waitFor(ctx, "#frm4 >> #SirketCombo") }); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLucaPageGatewayOps(t *testing.T) {
	c := newFrameLuca(t)
	h := frameHelper(t, c)
	ctx := testCtx(t)
	g := &gateway.Client{Page: LucaPage{H: h}}
	all, err := g.Companies(ctx)
	if err != nil || len(all) != 2 || len(all[0].Periods) != 2 || all[1].Periods[0].ID != "2226" {
		t.Fatalf("%+v %v", all, err)
	}
	a, err := g.Active(ctx)
	if err != nil || a.CompanyID != "111" || a.PeriodID != "1126" || a.VKN != "1111111111" {
		t.Fatalf("%+v %v", a, err)
	}
	p := LucaPage{H: h}
	if err := p.Switch(ctx, "222", "2226"); err != nil {
		t.Fatal(err)
	}
	if a, err = g.Active(ctx); err != nil || a.CompanyID != "222" || a.VKN != "2222222222" {
		t.Fatalf("%+v %v", a, err)
	}
	if err := p.Switch(ctx, "111", "2226"); gateway.CodeOf(err) != gateway.CodePeriodNotFound {
		t.Fatalf("olmayan dönem: %v", err)
	}
	if err := p.Switch(ctx, "333", "1"); gateway.CodeOf(err) != gateway.CodeCompanyNotFound {
		t.Fatalf("olmayan şirket: %v", err)
	}
	r, err := p.Fetch(ctx, gateway.Request{Method: "POST", Path: "yanki.jq", ContentType: "application/json", Body: `{}`})
	if err != nil || r.Status != 200 || string(r.Body) != "\x00\xff\x80\nPOST application/json" {
		t.Fatalf("%q %v", r.Body, err)
	}
	for _, bad := range []string{"", "/LUCASSO/x", "//baska.example/x", "https://baska.example/", "../LUCASSO/x", `..\x`} {
		if _, err := p.Fetch(ctx, gateway.Request{Path: bad}); gateway.CodeOf(err) != gateway.CodeInvalidParams {
			t.Errorf("%q gitmemeli: %v", bad, err)
		}
	}
}

// Görev Luca'yı kullanırken ara katman araya giremez; iş bitince çalışır.
func TestLucaPageBusyDuringTask(t *testing.T) {
	c := newFrameLuca(t)
	h := frameHelper(t, c)
	ctx := testCtx(t)
	release, err := h.Hold(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Hold(ctx, time.Millisecond); !errors.Is(err, ErrBusy) {
		t.Fatalf("ikinci iş beklemeli: %v", err)
	}
	release()
	done, err := LucaPage{H: h}.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done()
}

// Oturum yoksa ve açılamıyorsa kod açık: giriş gerekli.
func TestLucaPageNoSession(t *testing.T) {
	h := New(&Map{}, Options{}, nil)
	_, err := LucaPage{H: h}.Begin(testCtx(t))
	if gateway.CodeOf(err) != gateway.CodeLoginRequired {
		t.Fatal(err)
	}
	entered := 0
	_, err = LucaPage{H: h, Enter: func(context.Context) error { entered++; return nil }}.Begin(testCtx(t))
	if gateway.CodeOf(err) != gateway.CodeLoginRequired || entered != 1 {
		t.Fatal(entered, err)
	}
}

// Görev akışı: seçim "Tamam" ile onaylanır; ekranda kalan eski yazıya değil
// Luca'nın sunucusuna inanılır.
func TestVerifyFirmPressesOK(t *testing.T) {
	c := newFrameLuca(t)
	h := frameHelper(t, c)
	ctx := testCtx(t)
	info, err := h.VerifyFirm(ctx, FirmTarget{TaxID: "2222222222", Label: "ORNEK IKI"})
	if err != nil || !info.Switched || info.VKN != "2222222222" {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err := h.VerifyFirm(ctx, FirmTarget{TaxID: "1111111111", Label: "ORNEK BIR"}); err != nil {
		t.Fatal(err)
	}
	// Luca ilk dönemi (2025) seçti; görev 2026 ister.
	if err := h.VerifyPeriod(ctx, "2026"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.company != "111" || c.period != "1126" || c.switches != 3 {
		t.Fatalf("şirket %s dönem %s basış %d", c.company, c.period, c.switches)
	}
}

// Luca şirketi değiştirmediyse kutudaki yazıya bakıp devam edilmez.
func TestVerifyFirmStopsWhenLucaKeepsFirm(t *testing.T) {
	c := newFrameLuca(t)
	c.deaf = true
	h := frameHelper(t, c)
	if _, err := h.VerifyFirm(testCtx(t), FirmTarget{TaxID: "2222222222", Label: "ORNEK IKI"}); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatal(err)
	}
}
