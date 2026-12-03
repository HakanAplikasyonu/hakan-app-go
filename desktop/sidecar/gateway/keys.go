package gateway

// Gateway anahtarı ve tanınan istemciler (gateway-keys.json, yalnız kullanıcı
// okur). İstemcilerin yalnız açık anahtarı tutulur. Yeni istemci, arayüzde
// üretilen kısa ömürlü bir kodla eşleşir ve kullanıcı onaylayana kadar hiçbir
// işlem yapamaz.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// pairTTL eşleşme kodunun ömrü; pairTries yanlış deneme sınırı.
	pairTTL   = 2 * time.Minute
	pairTries = 5
	// maxClients tanınan istemci üst sınırı.
	maxClients = 20
)

// Eşleşme hata kodları.
const (
	CodePairExpired = "PAIR_CODE_EXPIRED"
	CodePairWrong   = "PAIR_CODE_WRONG"
	CodePairInvalid = "PAIR_INVALID"
)

// KnownClient tanınan istemci.
type KnownClient struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	PublicKey string    `json:"public_key"`
	Kinds     []Kind    `json:"kinds"`
	Approved  bool      `json:"approved"`
	CreatedAt time.Time `json:"created_at"`

	key ed25519.PublicKey
}

func (c KnownClient) allows(k Kind) bool { return c.Approved && slices.Contains(c.Kinds, k) }

// Fingerprint kullanıcının iki ekranda karşılaştırdığı kısa iz.
func (c KnownClient) Fingerprint() string { return fingerprint(c.PublicKey) }

func fingerprint(pub string) string {
	d := strings.ToUpper(digest(pub)[:16])
	return d[:4] + " " + d[4:8] + " " + d[8:12] + " " + d[12:]
}

// Keys anahtar dosyası.
type Keys struct {
	path string
	now  func() time.Time

	mu      sync.Mutex
	private ed25519.PrivateKey
	clients map[string]KnownClient
	pair    struct {
		code  string
		until time.Time
		tries int
	}
}

type keyFile struct {
	Seed    string        `json:"seed"`
	Clients []KnownClient `json:"clients"`
}

// LoadKeys dosyayı okur; yoksa yeni anahtar üretir. Bozuk dosyada durur:
// sessizce yeni anahtar üretmek eşleşmiş istemcileri kimliksiz bırakırdı.
func LoadKeys(dir string) (*Keys, error) {
	k := &Keys{path: filepath.Join(dir, "gateway-keys.json"), now: time.Now, clients: map[string]KnownClient{}}
	raw, err := os.ReadFile(k.path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, k.private, err = ed25519.GenerateKey(rand.Reader); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		return k, k.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	var f keyFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("gateway anahtar dosyası bozuk: %w", err)
	}
	seed, err := base64.StdEncoding.DecodeString(f.Seed)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("gateway anahtar dosyası bozuk")
	}
	k.private = ed25519.NewKeyFromSeed(seed)
	for _, c := range f.Clients {
		if c.key, err = publicKey(c.PublicKey); err != nil {
			return nil, errors.New("gateway anahtar dosyası bozuk")
		}
		k.clients[c.ID] = c
	}
	return k, nil
}

func publicKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, fail(CodePairInvalid, "public_key")
	}
	return b, nil
}

func (k *Keys) saveLocked() error {
	f := keyFile{Seed: base64.StdEncoding.EncodeToString(k.private.Seed()), Clients: k.listLocked()}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := k.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, k.path)
}

func (k *Keys) listLocked() []KnownClient {
	out := make([]KnownClient, 0, len(k.clients))
	for _, c := range k.clients {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b KnownClient) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out
}

func (k *Keys) sign(msg []byte) []byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	return ed25519.Sign(k.private, msg)
}

// PublicKey gateway'in açık anahtarı (base64).
func (k *Keys) PublicKey() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return base64.StdEncoding.EncodeToString(k.private.Public().(ed25519.PublicKey))
}

func (k *Keys) client(id string) (KnownClient, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	c, ok := k.clients[id]
	return c, ok
}

// Clients tanınan istemciler, eskiden yeniye.
func (k *Keys) Clients() []KnownClient {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.listLocked()
}

// BeginPair arayüzde gösterilen 8 haneli kodu üretir; eski kod düşer.
func (k *Keys) BeginPair() (code string, until time.Time, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		return "", time.Time{}, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.pair.code, k.pair.until, k.pair.tries = fmt.Sprintf("%08d", n), k.now().Add(pairTTL), 0
	return k.pair.code, k.pair.until, nil
}

// PairRequest yeni istemcinin eşleşme isteği. Sig, istemcinin gizli
// anahtarıyla kodun ve adın imzasıdır: anahtar gerçekten onundur.
type PairRequest struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	Sig       string `json:"sig"`
}

func pairMessage(code, name, pub string) []byte { return message(pairDomain, code, name, pub) }

// SignPair istemci tarafı.
func SignPair(key ed25519.PrivateKey, code, name string) PairRequest {
	pub := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	return PairRequest{Code: code, Name: name, PublicKey: pub,
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(key, pairMessage(code, name, pub)))}
}

// Pair kodu denetler ve istemciyi ONAYSIZ kaydeder. Kullanıcı izi karşılaştırıp
// Approve demeden istemci hiçbir işlem yapamaz.
func (k *Keys) Pair(r PairRequest) (KnownClient, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.pair.code == "" || k.now().After(k.pair.until) || k.pair.tries >= pairTries {
		k.pair.code = ""
		return KnownClient{}, fail(CodePairExpired, "")
	}
	if subtle.ConstantTimeCompare([]byte(r.Code), []byte(k.pair.code)) != 1 {
		k.pair.tries++
		return KnownClient{}, fail(CodePairWrong, "")
	}
	if r.Name != strings.TrimSpace(r.Name) || r.Name == "" || len([]rune(r.Name)) > 60 || strings.ContainsAny(r.Name, "\n\r") {
		return KnownClient{}, fail(CodePairInvalid, "name")
	}
	key, err := publicKey(r.PublicKey)
	if err != nil {
		return KnownClient{}, err
	}
	sig, err := base64.StdEncoding.DecodeString(r.Sig)
	if err != nil || !ed25519.Verify(key, pairMessage(r.Code, r.Name, r.PublicKey), sig) {
		return KnownClient{}, fail(CodeBadSignature, "")
	}
	if len(k.clients) >= maxClients {
		return KnownClient{}, fail(CodePairInvalid, "istemci sınırı")
	}
	k.pair.code = ""
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return KnownClient{}, err
	}
	c := KnownClient{ID: hex.EncodeToString(id[:]), Name: r.Name, PublicKey: r.PublicKey, Kinds: []Kind{Read}, CreatedAt: k.now().UTC(), key: key}
	k.clients[c.ID] = c
	if err := k.saveLocked(); err != nil {
		delete(k.clients, c.ID)
		return KnownClient{}, err
	}
	return c, nil
}

// Approve kullanıcının onayı; yalnız okuma izni verir.
func (k *Keys) Approve(id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	c, ok := k.clients[id]
	if !ok {
		return fail(CodeUnknownClient, "")
	}
	old := c
	c.Approved = true
	k.clients[id] = c
	if err := k.saveLocked(); err != nil {
		k.clients[id] = old
		return err
	}
	return nil
}

// Remove istemciyi siler; sonraki isteği reddedilir.
func (k *Keys) Remove(id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	c, ok := k.clients[id]
	if !ok {
		return fail(CodeUnknownClient, "")
	}
	delete(k.clients, id)
	if err := k.saveLocked(); err != nil {
		k.clients[id] = c
		return err
	}
	return nil
}
