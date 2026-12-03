package gateway

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type rig struct {
	srv  *Server
	key  ed25519.PrivateKey
	id   string
	now  time.Time
	logs []AuditEntry
	dir  string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC), dir: t.TempDir()}
	keys, err := LoadKeys(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	keys.now = func() time.Time { return r.now }
	r.srv = &Server{Client: client(newPage()), Keys: keys, Now: keys.now, Audit: func(a AuditEntry) { r.logs = append(r.logs, a) }}
	_, r.key, _ = ed25519.GenerateKey(rand.Reader)
	code, _, err := keys.BeginPair()
	if err != nil {
		t.Fatal(err)
	}
	c, err := keys.Pair(SignPair(r.key, code, "Uzantı"))
	if err != nil {
		t.Fatal(err)
	}
	r.id = c.ID
	return r
}

func (r *rig) send(t *testing.T, e Envelope) Reply {
	t.Helper()
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	rep := r.srv.Handle(t.Context(), b)
	pub, _ := base64.StdEncoding.DecodeString(r.srv.Keys.PublicKey())
	if !rep.Verify(pub, e) {
		t.Fatalf("yanıt imzası tutmuyor: %+v", rep)
	}
	return rep
}

func (r *rig) env(op, body string) Envelope { return Sign(r.key, r.id, op, body, r.now) }

func TestSignedCall(t *testing.T) {
	r := newRig(t)
	e := r.env("companies.list", "")
	if rep := r.send(t, e); rep.Code != CodeForbidden {
		t.Fatalf("onaysız istemci çalıştı: %+v", rep)
	}
	if err := r.srv.Keys.Approve(r.id); err != nil {
		t.Fatal(err)
	}
	e = r.env("companies.list", "")
	rep := r.send(t, e)
	if rep.Code != "" || !strings.Contains(rep.Body, "ÖRNEK A") {
		t.Fatalf("%+v", rep)
	}
	if rep := r.send(t, e); rep.Code != CodeReplay {
		t.Fatalf("aynı istek ikinci kez çalıştı: %+v", rep)
	}
	last := r.logs[len(r.logs)-2]
	if last.Client != r.id || last.Op != "companies.list" || last.Code != "" {
		t.Fatalf("%+v", last)
	}
	if err := r.srv.Keys.Remove(r.id); err != nil {
		t.Fatal(err)
	}
	if rep := r.send(t, r.env("companies.list", "")); rep.Code != CodeUnknownClient {
		t.Fatalf("silinen istemci çalıştı: %+v", rep)
	}
}

func TestTamperedEnvelope(t *testing.T) {
	r := newRig(t)
	_ = r.srv.Keys.Approve(r.id)
	for name, change := range map[string]func(*Envelope){
		"işlem": func(e *Envelope) { e.Op = "accounts.list" },
		"gövde": func(e *Envelope) { e.Body = `{"id":"2"}` },
		"saat":  func(e *Envelope) { e.TS++ },
		"nonce": func(e *Envelope) { e.Nonce = base64.StdEncoding.EncodeToString(make([]byte, 16)) },
	} {
		e := r.env("session.active", "")
		change(&e)
		if rep := r.send(t, e); rep.Code != CodeBadSignature {
			t.Fatalf("%s değişince: %+v", name, rep)
		}
		if a := r.logs[len(r.logs)-1]; a.Client != "" || a.Op != "" {
			t.Fatalf("doğrulanmamış istek günlüğe ad yazdı: %+v", a)
		}
	}
	old := r.env("session.active", "")
	r.now = r.now.Add(clockSkew + time.Second)
	if rep := r.send(t, old); rep.Code != CodeStale {
		t.Fatalf("eski istek: %+v", rep)
	}
	if rep := r.send(t, r.env("sayfa.ac", "")); rep.Code != CodeUnknownOperation {
		t.Fatalf("%+v", rep)
	}
	if rep := r.send(t, r.env("companies.list", `{"url":"x"}`)); rep.Code != CodeInvalidParams {
		t.Fatalf("bilinmeyen alan: %+v", rep)
	}
	if rep := r.srv.Handle(t.Context(), []byte("{")); rep.Code != CodeBadEnvelope {
		t.Fatalf("%+v", rep)
	}
}

func TestPairing(t *testing.T) {
	dir := t.TempDir()
	k, err := LoadKeys(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	k.now = func() time.Time { return now }
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	_, err = k.Pair(SignPair(key, "", "x"))
	wantCode(t, err, CodePairExpired)

	code, _, _ := k.BeginPair()
	for range pairTries {
		_, err = k.Pair(SignPair(key, "yanlış", "x"))
		wantCode(t, err, CodePairWrong)
	}
	_, err = k.Pair(SignPair(key, code, "x"))
	wantCode(t, err, CodePairExpired)

	code, until, _ := k.BeginPair()
	now = until.Add(time.Second)
	_, err = k.Pair(SignPair(key, code, "x"))
	wantCode(t, err, CodePairExpired)

	// Başkasının açık anahtarıyla eşleşilemez.
	code, _, _ = k.BeginPair()
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	req := SignPair(key, code, "Uzantı")
	req.PublicKey = SignPair(other, code, "Uzantı").PublicKey
	_, err = k.Pair(req)
	wantCode(t, err, CodeBadSignature)

	c, err := k.Pair(SignPair(key, code, "Uzantı"))
	if err != nil || c.Approved || len(c.Kinds) != 1 || c.Kinds[0] != Read {
		t.Fatalf("%+v %v", c, err)
	}
	_, err = k.Pair(SignPair(key, code, "Uzantı"))
	wantCode(t, err, CodePairExpired) // kod tek kullanımlık

	again, err := LoadKeys(dir)
	if err != nil || again.PublicKey() != k.PublicKey() || len(again.Clients()) != 1 {
		t.Fatalf("yeniden okuma: %v", err)
	}
	file := filepath.Join(dir, "gateway-keys.json")
	if st, _ := os.Stat(file); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("dosya izni %v", st.Mode())
	}
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKeys(dir); err == nil {
		t.Fatal("bozuk anahtar dosyası sessizce yenilendi")
	}
}

// Katalogda bugün yazma işlemi yok: Luca'da denenmemiş bir yazma yanlışlıkla
// açılmasın.
func TestCatalogIsReadOnly(t *testing.T) {
	for _, o := range Operations() {
		if o.Kind != Read {
			t.Fatalf("%s yazıyor", o.Name)
		}
	}
}
