package gateway

// İmzalı zarf. Luca oturumuna giden her dış istek Ed25519 ile imzalıdır:
// kim istedi, ne istedi, ne zaman istedi değiştirilemez; aynı istek ikinci kez
// çalışmaz. Yanıt da gateway'in anahtarıyla imzalanır; istemci yanıtın bu
// bilgisayardaki HAKAN'dan geldiğini bilir.
//
// Zarf taşıyıcıdan bağımsızdır. Bugün masaüstü kabuğu kullanır; tarayıcı
// uzantısı aynı zarfı tarayıcının yerel ileti kanalıyla gönderir (ağ portu
// açılmaz). Gövde metin olarak imzalanır: JSON'u yeniden yazıp imzayı bozan
// bir dil farkı olmaz.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// EnvelopeVersion zarf biçiminin sürümü.
const EnvelopeVersion = 1

const (
	// clockSkew istek saatinin en çok farkı; nonce'lar bu sürenin iki katı
	// saklanır.
	clockSkew = 2 * time.Minute
	// maxEnvelope zarfın üst sınırı.
	maxEnvelope = 64 << 10
	// maxNonces bellekteki nonce üst sınırı (dolunca istek reddedilir).
	maxNonces = 100_000

	requestDomain  = "HAKAN-LUCA-GATEWAY-REQUEST"
	responseDomain = "HAKAN-LUCA-GATEWAY-RESPONSE"
	pairDomain     = "HAKAN-LUCA-GATEWAY-PAIR"
)

// İmza katmanının hata kodları.
const (
	CodeBadEnvelope   = "BAD_ENVELOPE"
	CodeUnknownClient = "UNKNOWN_CLIENT"
	CodeBadSignature  = "BAD_SIGNATURE"
	CodeStale         = "STALE_REQUEST"
	CodeReplay        = "REPLAYED_REQUEST"
	CodeForbidden     = "OPERATION_NOT_ALLOWED"
	CodeInternal      = "INTERNAL_ERROR"
)

// Envelope imzalı istek. TS milisaniye, Nonce 16 bayt (base64), Body JSON
// metni, Sig imza (base64).
type Envelope struct {
	V      int    `json:"v"`
	Client string `json:"client"`
	Op     string `json:"op"`
	TS     int64  `json:"ts"`
	Nonce  string `json:"nonce"`
	Body   string `json:"body"`
	Sig    string `json:"sig"`
}

// Reply imzalı yanıt. Nonce isteğin nonce'udur. Code boşsa başarılıdır.
type Reply struct {
	V     int    `json:"v"`
	Nonce string `json:"nonce"`
	TS    int64  `json:"ts"`
	Code  string `json:"code,omitempty"`
	Body  string `json:"body"`
	Sig   string `json:"sig"`
}

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// message imzalanan metin: alanlar satır satır; hiçbirinde satır sonu olamaz.
func message(parts ...string) []byte { return []byte(strings.Join(parts, "\n")) }

func (e Envelope) message() []byte {
	return message(requestDomain, strconv.Itoa(e.V), e.Client, e.Op, strconv.FormatInt(e.TS, 10), e.Nonce, digest(e.Body))
}

func (r Reply) message() []byte {
	return message(responseDomain, strconv.Itoa(r.V), r.Nonce, strconv.FormatInt(r.TS, 10), r.Code, digest(r.Body))
}

// Sign istemci tarafı: zarfı doldurup imzalar.
func Sign(key ed25519.PrivateKey, client, op, body string, now time.Time) Envelope {
	var n [16]byte
	_, _ = rand.Read(n[:])
	e := Envelope{V: EnvelopeVersion, Client: client, Op: op, TS: now.UnixMilli(), Nonce: base64.StdEncoding.EncodeToString(n[:]), Body: body}
	e.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(key, e.message()))
	return e
}

// Verify yanıtın bu isteğe, bu gateway anahtarıyla verildiğini doğrular.
func (r Reply) Verify(pub ed25519.PublicKey, req Envelope) bool {
	sig, err := base64.StdEncoding.DecodeString(r.Sig)
	return err == nil && r.V == EnvelopeVersion && r.Nonce == req.Nonce && ed25519.Verify(pub, r.message(), sig)
}

// Server imzayı, süreyi, tekrarı ve izni denetler; sonra işlemi çalıştırır.
type Server struct {
	Client *Client
	Keys   *Keys
	// Audit her isteğin özetini alır (veri içermez); nil olabilir.
	Audit func(AuditEntry)
	Now   func() time.Time

	mu     sync.Mutex
	nonces map[string]time.Time
}

// AuditEntry kim, hangi işlemi, ne zaman, ne sonuçla. Parametre ve yanıt
// içeriği yazılmaz.
type AuditEntry struct {
	At         time.Time `json:"at"`
	Client     string    `json:"client"`
	Op         string    `json:"op"`
	Code       string    `json:"code,omitempty"`
	DurationMS int64     `json:"duration_ms"`
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Handle ham zarfı işler; yanıt her zaman imzalıdır.
func (s *Server) Handle(ctx context.Context, raw []byte) Reply {
	start := s.now()
	var e Envelope
	result, err := s.handle(ctx, raw, &e)
	r := Reply{V: EnvelopeVersion, Nonce: e.Nonce, TS: s.now().UnixMilli(), Body: "{}"}
	if err == nil {
		b, merr := json.Marshal(result)
		if merr != nil {
			err = merr
		} else {
			r.Body = string(b)
		}
	}
	if err != nil {
		r.Code = CodeInternal
		var ge *Error
		if errors.As(err, &ge) {
			r.Code = ge.Code
			b, _ := json.Marshal(map[string]string{"detail": ge.Detail})
			r.Body = string(b)
		}
	}
	r.Sig = base64.StdEncoding.EncodeToString(s.Keys.sign(r.message()))
	if s.Audit != nil {
		// Doğrulanmamış istekte ad yazılmaz: günlüğe yabancı metin girmesin.
		a := AuditEntry{At: start, Code: r.Code, DurationMS: s.now().Sub(start).Milliseconds()}
		switch r.Code {
		case CodeBadEnvelope, CodeUnknownClient, CodeBadSignature:
		default:
			a.Client, a.Op = e.Client, e.Op
		}
		s.Audit(a)
	}
	return r
}

func (s *Server) handle(ctx context.Context, raw []byte, e *Envelope) (any, error) {
	if len(raw) > maxEnvelope || json.Unmarshal(raw, e) != nil || e.V != EnvelopeVersion ||
		strings.ContainsAny(e.Client+e.Op+e.Nonce, "\n\r") {
		return nil, fail(CodeBadEnvelope, "")
	}
	if n, err := base64.StdEncoding.DecodeString(e.Nonce); err != nil || len(n) != 16 {
		return nil, fail(CodeBadEnvelope, "nonce")
	}
	sig, err := base64.StdEncoding.DecodeString(e.Sig)
	if err != nil {
		return nil, fail(CodeBadEnvelope, "sig")
	}
	cl, ok := s.Keys.client(e.Client)
	if !ok {
		return nil, fail(CodeUnknownClient, "")
	}
	if !ed25519.Verify(cl.key, e.message(), sig) {
		return nil, fail(CodeBadSignature, "")
	}
	now := s.now()
	if d := now.Sub(time.UnixMilli(e.TS)); d > clockSkew || d < -clockSkew {
		return nil, fail(CodeStale, "")
	}
	if !s.fresh(e.Client+" "+e.Nonce, now) {
		return nil, fail(CodeReplay, "")
	}
	o, ok := catalog[e.Op]
	if !ok {
		return nil, fail(CodeUnknownOperation, "")
	}
	if !cl.allows(o.Kind) {
		return nil, fail(CodeForbidden, "")
	}
	return o.run(ctx, s.Client, json.RawMessage(e.Body))
}

// fresh nonce ilk kez mi görülüyor.
func (s *Server) fresh(key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nonces == nil {
		s.nonces = map[string]time.Time{}
	}
	for k, t := range s.nonces {
		if now.Sub(t) > 2*clockSkew {
			delete(s.nonces, k)
		}
	}
	if _, seen := s.nonces[key]; seen || len(s.nonces) >= maxNonces {
		return false
	}
	s.nonces[key] = now
	return true
}
