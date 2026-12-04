package helper

import (
	"net/http"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/gateway"
)

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal(what)
}

// Gerçek Luca "süre doluyor" ve "parola" pencerelerini çalışma ekranının
// çerçevesinde açar. Üst sayfaya bakmak yetmez: oturum uzatılmaz, bitince de
// açık sanılır.
func TestKeepAliveSeesWindowsInsideFrames(t *testing.T) {
	old := keepAliveEvery
	keepAliveEvery = 100 * time.Millisecond
	t.Cleanup(func() { keepAliveEvery = old })
	renewed := make(chan struct{}, 8)
	c := newFrameLuca(t)
	c.renewed = renewed
	h := frameHelper(t, c)
	if !h.State().SignedIn {
		t.Fatal("oturum açık olmalı")
	}
	userJS(t, h, `(function(){var d=document.querySelector("#frm1").contentDocument;
d.body.insertAdjacentHTML("beforeend",'<div id="yenile_window"><button type="button" onclick="fetch(\'yenile.do\');this.parentNode.remove()">Yenile</button></div>')})()`)
	select {
	case <-renewed:
	case <-time.After(5 * time.Second):
		t.Fatal("Yenile'ye basılmadı")
	}
	if !h.State().SignedIn {
		t.Fatal("uzatılan oturum açık kalmalı")
	}
	userJS(t, h, `document.querySelector("#frm1").contentDocument.body.insertAdjacentHTML("beforeend",'<div id="parola_yenile_window">Parola</div>')`)
	eventually(t, "biten oturum açık sanılıyor", func() bool { return !h.State().SignedIn })
}

// Ekran açık görünür, sunucu oturumu tanımaz (başka yerden giriş): ilk istek
// bunu söyler, uygulama "girildi" demeyi bırakır ve sonraki iş yeniden girer.
func TestServerEndedSession(t *testing.T) {
	c := newFrameLuca(t)
	c.ended = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html; charset=ISO-8859-1")
		_, _ = w.Write([]byte(`{"online": "ok", "session": "err", "kullanici_id": null, "musteri_id": null}`))
	}
	h := frameHelper(t, c)
	ctx := testCtx(t)
	p := LucaPage{H: h}
	if _, err := p.Fetch(ctx, gateway.Request{Method: "POST", Path: "bitti.jq"}); gateway.CodeOf(err) != gateway.CodeLoginRequired {
		t.Fatal(err)
	}
	if h.State().SignedIn {
		t.Fatal("biten oturum açık görünüyor")
	}
	if _, err := p.Begin(ctx); gateway.CodeOf(err) != gateway.CodeLoginRequired {
		t.Fatalf("giriş istenmeli: %v", err)
	}
	// Giriş sayfasına dönülüp yeniden girilince sorun kalmaz.
	if err := h.EnsureSession(ctx); err != nil {
		t.Fatal(err)
	}
	done, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done()
}
