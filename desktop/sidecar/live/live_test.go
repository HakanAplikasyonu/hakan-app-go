package live

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// fakeServer Centrifugo'nun JSON protokolünün bu paketin kullandığı kısmı.
type fakeServer struct {
	*httptest.Server
	mu    sync.Mutex
	conns map[*websocket.Conn]bool
	dials atomic.Int32
	// subs abone olunan kanallar ve belirteçleri.
	subs []string
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	s := &fakeServer{conns: map[*websocket.Conn]bool{}}
	s.Server = httptest.NewServer(websocket.Server{Handler: s.serve}) // Origin istemez
	t.Cleanup(func() { s.drop(); s.Close() })
	return s
}

func (s *fakeServer) wsURL() string { return "ws" + strings.TrimPrefix(s.URL, "http") }

func (s *fakeServer) serve(c *websocket.Conn) {
	s.dials.Add(1)
	for {
		var raw string
		if websocket.Message.Receive(c, &raw) != nil {
			return
		}
		for line := range strings.SplitSeq(raw, "\n") {
			var cmd struct {
				ID        int             `json:"id"`
				Connect   json.RawMessage `json:"connect"`
				Subscribe *struct {
					Channel string `json:"channel"`
					Token   string `json:"token"`
				} `json:"subscribe"`
			}
			if json.Unmarshal([]byte(line), &cmd) != nil || cmd.ID == 0 {
				continue
			}
			reply := map[string]any{"id": cmd.ID}
			switch {
			case cmd.Subscribe != nil:
				s.mu.Lock()
				s.subs = append(s.subs, cmd.Subscribe.Channel+" "+cmd.Subscribe.Token)
				s.conns[c] = true
				s.mu.Unlock()
				reply["subscribe"] = map[string]any{}
			case cmd.Connect != nil:
				reply["connect"] = map[string]any{"client": "c", "version": "v", "ping": 25, "pong": true}
			}
			if websocket.JSON.Send(c, reply) != nil {
				return
			}
		}
	}
}

func (s *fakeServer) publish(channel, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		_ = websocket.JSON.Send(c, map[string]any{"push": map[string]any{
			"channel": channel, "pub": map[string]any{"data": json.RawMessage(data)},
		}})
	}
}

// drop açık bağlantıları koparır.
func (s *fakeServer) drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		_ = c.Close()
		delete(s.conns, c)
	}
}

type fakeAPI struct {
	url   func() string
	err   atomic.Value // error kutusu
	calls atomic.Int32
}

type errBox struct{ error }

func (a *fakeAPI) fail() error {
	if b, ok := a.err.Load().(errBox); ok {
		return b.error
	}
	return nil
}

func (a *fakeAPI) RealtimeConnection(context.Context) (string, string, error) {
	a.calls.Add(1)
	return "conn", a.url(), a.fail()
}

func (a *fakeAPI) RealtimeSubscription(_ context.Context, channel string) (string, error) {
	return "sub-" + strings.TrimPrefix(channel, "agent:"), a.fail()
}

type harness struct {
	*Follower
	api    *fakeAPI
	events chan string
	agent  atomic.Value
	clock  atomic.Int64 // saat kayması
}

func start(t *testing.T, url string) *harness {
	t.Helper()
	h := &harness{api: &fakeAPI{url: func() string { return url }}, events: make(chan string, 64)}
	h.agent.Store("a1")
	h.Follower = &Follower{
		API: h.api, AgentUUID: func() string { return h.agent.Load().(string) },
		OnEvent: func(e string) { h.events <- e },
		check:   10 * time.Millisecond, spread: 10 * time.Millisecond, retry: 10 * time.Millisecond,
		now: func() time.Time { return time.Now().Add(time.Duration(h.clock.Load())) },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); h.Loop(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("döngü durmadı")
		}
	})
	return h
}

func (h *harness) expect(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-h.events:
		if got != want {
			t.Fatalf("olay: %q, beklenen %q", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("%q gelmedi", want)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

func TestFollowerReceivesOnlyKnownEvents(t *testing.T) {
	s := newFakeServer(t)
	h := start(t, s.wsURL())
	h.expect(t, Resync)
	if !h.Connected() {
		t.Error("bağlı görünmüyor")
	}
	s.mu.Lock()
	subs := strings.Join(s.subs, ",")
	s.mu.Unlock()
	if subs != "agent:a1 sub-a1" {
		t.Errorf("abonelik: %s", subs)
	}
	started := time.Now()
	s.publish("agent:a1", `{"type":"desktop.something_new"}`)
	s.publish("agent:a1", `"bozuk"`)
	s.publish("agent:a1", `{"type":"desktop.tasks_changed"}`)
	h.expect(t, TasksChanged)
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("olay %s sürdü", took)
	}
}

// Bağlantı kopunca yoklama sıklaşır, dönünce her şey bir kez okunur.
func TestFollowerReconnects(t *testing.T) {
	s := newFakeServer(t)
	h := start(t, s.wsURL())
	h.expect(t, Resync)
	s.drop()
	eventually(t, "kopma görülmedi", func() bool { return !h.Connected() })
	eventually(t, "yeniden bağlanmadı", h.Connected)
	h.expect(t, Resync)
}

func TestFollowerResyncsAfterSleep(t *testing.T) {
	s := newFakeServer(t)
	h := start(t, s.wsURL())
	h.expect(t, Resync)
	h.clock.Store(int64(time.Hour))
	h.expect(t, Resync) // uyanma
	h.expect(t, Resync) // yeni bağlantı
	if n := s.dials.Load(); n < 2 {
		t.Errorf("uykudan sonra yeni bağlantı kurulmadı: %d", n)
	}
}

// Başka ofise geçilince yeni bilgisayar kaydının kanalı dinlenir; oturum
// kapanınca bağlantı da kapanır.
func TestFollowerFollowsTheAgent(t *testing.T) {
	s := newFakeServer(t)
	h := start(t, s.wsURL())
	h.expect(t, Resync)
	h.agent.Store("a2")
	h.expect(t, Resync)
	s.mu.Lock()
	last := s.subs[len(s.subs)-1]
	s.mu.Unlock()
	if last != "agent:a2 sub-a2" {
		t.Errorf("abonelik: %s", last)
	}
	h.agent.Store("")
	eventually(t, "oturum kapanınca bağlantı kaldı", func() bool { return !h.Connected() })
}

func TestFollowerWithoutRealtime(t *testing.T) {
	// Sunucuda kapalı: bir kez sorulur, olay üretilmez.
	h := start(t, "ws://127.0.0.1:1")
	h.api.err.Store(errBox{ErrDisabled})
	time.Sleep(300 * time.Millisecond)
	if h.Connected() || len(h.events) != 0 {
		t.Error("kapalı sunucuda olay geldi")
	}
	if n := h.api.calls.Load(); n > 3 {
		t.Errorf("kapalı sunucu %d kez soruldu", n)
	}
	// Uzak sunucuya şifresiz bağlanılmaz.
	if safeURL("ws://realtime.example.com/x") || !safeURL("wss://realtime.example.com/x") || safeURL("") {
		t.Error("adres denetimi")
	}
}

func TestNudgeJoinsCalls(t *testing.T) {
	var n atomic.Int32
	nd := Nudge{Gap: 100 * time.Millisecond, Fn: func() { n.Add(1) }}
	for range 20 {
		nd.Call()
	}
	eventually(t, "ilk çağrı yok", func() bool { return n.Load() == 1 })
	nd.Call()
	nd.Call()
	eventually(t, "ikinci çağrı yok", func() bool { return n.Load() == 2 })
	time.Sleep(150 * time.Millisecond)
	if n.Load() != 2 {
		t.Errorf("%d çağrı", n.Load())
	}
}
