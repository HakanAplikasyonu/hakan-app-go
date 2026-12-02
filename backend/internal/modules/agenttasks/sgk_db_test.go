package agenttasks

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/archive"
	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// fakeNotify keeps the notification kinds (the payload "kind").
type fakeNotify struct {
	mu    sync.Mutex
	kinds []string
	texts []string
}

func (f *fakeNotify) Enqueue(_ context.Context, in notifmodel.EnqueueInput) ([]notifmodel.Notification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k, _ := in.Payload["kind"].(string)
	f.kinds = append(f.kinds, k)
	f.texts = append(f.texts, in.Title+" "+in.Body)
	return nil, nil
}

func (f *fakeNotify) has(kind string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range f.kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// fakeArchive keeps the uploaded document.
type fakeArchive struct {
	calls int
	in    archive.Input
	file  string
	data  []byte
}

func (f *fakeArchive) Upload(_ context.Context, _, _ int64, fileName string, data []byte, in archive.Input) (archive.Document, error) {
	f.calls++
	f.in, f.file, f.data = in, fileName, data
	return archive.Document{UUID: uuid.New(), Category: in.Category, Title: in.Title, FileName: fileName}, nil
}

// A tiny made-up image: the PNG signature is enough for the content check.
var samplePNG = base64.StdEncoding.EncodeToString(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 24)...))

type sgkEnv struct {
	env
	notify *fakeNotify
	arch   *fakeArchive
}

func sgkSetup(t *testing.T) sgkEnv {
	t.Helper()
	e := setup(t)
	n, a := &fakeNotify{}, &fakeArchive{}
	e.svc.WithSGK(n, a, "https://ofis.example.test", nil)
	return sgkEnv{env: e, notify: n, arch: a}
}

func (e sgkEnv) enableSGK(t *testing.T) {
	t.Helper()
	if _, err := e.svc.PutSettings(context.Background(), e.sc, Settings{SGKEnabled: true}); err != nil {
		t.Fatal(err)
	}
}

func (e sgkEnv) workplace(t *testing.T, eng uuid.UUID, suffix string) SGKWorkplace {
	t.Helper()
	w, err := e.svc.SaveSGKWorkplace(context.Background(), e.sc, SGKWorkplaceInput{
		EngagementUUID: eng, SicilSuffix: suffix, Label: "Merkez", TextVersion: "1", Authorized: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (e sgkEnv) captchaRows(t *testing.T) int {
	t.Helper()
	var n int
	err := rls.System(context.Background(), e.d.Pool, "test: count code images", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM sgk_captcha_challenges WHERE organization_id = $1`, e.sc.OrganizationID).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// age moves the waiting code image 10 minutes into the past.
func (e sgkEnv) age(t *testing.T) {
	t.Helper()
	err := rls.System(context.Background(), e.d.Pool, "test: age code images", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE sgk_captcha_challenges SET created_at = NOW() - INTERVAL '10 minutes',
			expires_at = NOW() - INTERVAL '5 minutes' WHERE organization_id = $1`, e.sc.OrganizationID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (e sgkEnv) request(t *testing.T, engs ...uuid.UUID) SGKRun {
	t.Helper()
	run, err := e.svc.RequestSGK(context.Background(), e.sc, SGKRequestInput{EngagementUUIDs: engs})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// SGK anahtarı kapalıyken görev açılmaz; "yetkiliyim" onayı olmadan işyeri
// kaydedilmez; işyeri olmayan mükellefe görev açılmaz.
func TestSGKSwitchAndAuthorization(t *testing.T) {
	e := sgkSetup(t)
	ctx := context.Background()
	if _, err := e.svc.RequestSGK(ctx, e.sc, SGKRequestInput{EngagementUUIDs: []uuid.UUID{e.engID}}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("request while off = %v", err)
	}
	e.enableSGK(t)
	if _, err := e.svc.SaveSGKWorkplace(ctx, e.sc, SGKWorkplaceInput{EngagementUUID: e.engID, SicilSuffix: "4821", TextVersion: "1"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("save without authorization = %v", err)
	}
	for _, bad := range []string{"12", "12a4", "123456789"} {
		if _, err := e.svc.SaveSGKWorkplace(ctx, e.sc, SGKWorkplaceInput{EngagementUUID: e.engID, SicilSuffix: bad, TextVersion: "1", Authorized: true}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("suffix %q = %v", bad, err)
		}
	}
	if _, err := e.svc.RequestSGK(ctx, e.sc, SGKRequestInput{EngagementUUIDs: []uuid.UUID{e.engID}}); !errors.Is(err, ErrSGKNoWorkplace) {
		t.Fatalf("request without workplace = %v", err)
	}
	w := e.workplace(t, e.engID, "4821")
	if w.SicilSuffix != "4821" || w.EngagementUUID != e.engID || w.AuthorizedAt == nil || w.TextVersion != "1" {
		t.Fatalf("workplace %+v", w)
	}
	// Same workplace again: one row, renewed authorization.
	again := e.workplace(t, e.engID, "4821")
	if again.UUID != w.UUID {
		t.Fatalf("second save made a new workplace")
	}
	list, err := e.svc.ListSGKWorkplaces(ctx, e.sc, nil)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v %v", list, err)
	}
	if err := e.svc.RevokeSGKWorkplace(ctx, e.sc, w.UUID); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.ListSGKWorkplaces(ctx, e.sc, nil); len(list) != 0 {
		t.Fatalf("revoked workplace listed: %+v", list)
	}
}

// Toplu istek: işyeri başına bir görev; aynı işyerinde açık görev varsa yeni
// görev açılmaz (SGK_TASK_OPEN); ofis bilgisayarı çevrimdışıysa bildirim.
func TestSGKOneOpenTaskPerWorkplace(t *testing.T) {
	e := sgkSetup(t)
	e.enableSGK(t)
	ctx := context.Background()
	// A second taxpayer with no workplace.
	tp2 := e.d.Taxpayer(t, "legal", "1288331522")
	eng2 := e.d.Engagement(t, e.sc.OrganizationID, tp2)
	var eng2UUID uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `SELECT uuid FROM engagements WHERE id = $1`, eng2).Scan(&eng2UUID); err != nil {
		t.Fatal(err)
	}
	e.workplace(t, e.engID, "4821")
	e.workplace(t, e.engID, "7730")
	run := e.request(t, e.engID, eng2UUID)
	if len(run.Items) != 2 || len(run.Skipped) != 1 || run.Skipped[0].Reason != SkipNoWorkplace {
		t.Fatalf("run %+v", run)
	}
	for _, it := range run.Items {
		if it.Kind != KindSGKDebt || !it.Approved || it.Status != StatusQueued || it.SGK == nil || it.SGK.Captcha != nil {
			t.Fatalf("item %+v", it)
		}
	}
	if run.RunnerOnline || !e.notify.has("sgk_offline") {
		t.Fatalf("offline: online=%v kinds=%v", run.RunnerOnline, e.notify.kinds)
	}
	if _, err := e.svc.RequestSGK(ctx, e.sc, SGKRequestInput{EngagementUUIDs: []uuid.UUID{e.engID}}); !errors.Is(err, ErrSGKTaskOpen) {
		t.Fatalf("second request = %v", err)
	}
	// A new workplace still gets its own task; the open ones are skipped.
	e.workplace(t, e.engID, "9001")
	more := e.request(t, e.engID)
	if len(more.Items) != 1 || more.Items[0].SGK.SicilSuffix != "9001" || len(more.Skipped) != 2 || more.Skipped[0].Reason != SkipOpenTask {
		t.Fatalf("more %+v", more)
	}
	// Cancelled: the workplace is free again.
	if _, err := e.svc.Cancel(ctx, e.sc, more.Items[0].UUID); err != nil {
		t.Fatal(err)
	}
	if again := e.request(t, e.engID); len(again.Items) != 1 {
		t.Fatalf("after cancel %+v", again)
	}
}

// Kod akışı: yardımcı resmi yükler, telefon görür, kullanıcı yazar, yardımcı
// bir kez alır ve satır silinir; yanlış kodda yeni resim; PDF arşive gider.
func TestSGKCaptchaFlowAndDocument(t *testing.T) {
	e := sgkSetup(t)
	e.enableSGK(t)
	ctx := context.Background()
	e.workplace(t, e.engID, "4821")
	task := e.request(t, e.engID).Items[0]
	ag := e.agent(t, "machine-sgk-flow")
	c, err := e.svc.Claim(ctx, e.sc, task.UUID, ag)
	if err != nil || c.Status != StatusClaimed {
		t.Fatalf("claim %+v %v", c, err)
	}
	if _, err := e.svc.SubmitCaptcha(ctx, e.sc, task.UUID, CaptchaInput{AgentUUID: ag, ImageBase64: base64.StdEncoding.EncodeToString([]byte("not an image"))}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("text as image = %v", err)
	}
	other := e.agent(t, "machine-sgk-other")
	if _, err := e.svc.SubmitCaptcha(ctx, e.sc, task.UUID, CaptchaInput{AgentUUID: other, ImageBase64: samplePNG}); !errors.Is(err, ErrState) {
		t.Fatalf("other agent image = %v", err)
	}
	first, err := e.svc.SubmitCaptcha(ctx, e.sc, task.UUID, CaptchaInput{AgentUUID: ag, ImageBase64: samplePNG})
	if err != nil || first.Attempt != 1 || first.ExpiresAt == nil {
		t.Fatalf("submit %+v %v", first, err)
	}
	if !e.notify.has("sgk_captcha") {
		t.Fatalf("no code notification: %v", e.notify.kinds)
	}
	got, err := e.svc.Get(ctx, e.sc, task.UUID)
	if err != nil || got.Status != StatusWaitingUser || got.SGK == nil || got.SGK.Captcha == nil || got.SGK.Captcha.UUID != first.UUID {
		t.Fatalf("task while waiting %+v %v", got, err)
	}
	img, err := e.svc.Captcha(ctx, e.sc, task.UUID)
	if err != nil || img.ImageBase64 != samplePNG || img.ContentType != "image/png" || img.Answered {
		t.Fatalf("image %+v %v", img, err)
	}
	if tk, err := e.svc.TakeCaptcha(ctx, e.sc, task.UUID, first.UUID, ag); err != nil || tk.Status != CaptchaWaiting || tk.Code != "" {
		t.Fatalf("take before typing %+v %v", tk, err)
	}
	if err := e.svc.AnswerCaptcha(ctx, e.sc, task.UUID, first.UUID, "a!"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad code = %v", err)
	}
	if err := e.svc.AnswerCaptcha(ctx, e.sc, task.UUID, first.UUID, " ab 12c "); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.AnswerCaptcha(ctx, e.sc, task.UUID, first.UUID, "zz99"); !errors.Is(err, ErrCaptchaAnswered) {
		t.Fatalf("second answer = %v", err)
	}
	tk, err := e.svc.TakeCaptcha(ctx, e.sc, task.UUID, first.UUID, ag)
	if err != nil || tk.Status != CaptchaAnswered || tk.Code != "ab12c" {
		t.Fatalf("take %+v %v", tk, err)
	}
	if n := e.captchaRows(t); n != 0 {
		t.Fatalf("code kept after take: %d rows", n)
	}
	if _, err := e.svc.TakeCaptcha(ctx, e.sc, task.UUID, first.UUID, ag); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second take = %v", err)
	}
	// SGK refused the code: a new image through the same flow.
	second, err := e.svc.SubmitCaptcha(ctx, e.sc, task.UUID, CaptchaInput{AgentUUID: ag, ImageBase64: samplePNG})
	if err != nil || second.Attempt != 2 || second.UUID == first.UUID {
		t.Fatalf("second image %+v %v", second, err)
	}
	if err := e.svc.AnswerCaptcha(ctx, e.sc, task.UUID, first.UUID, "ab12c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("answer to the old image = %v", err)
	}
	// Finish through /result as done is refused: done comes with the PDF.
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("finish done = %v", err)
	}
	if _, err := e.svc.SaveSGKDocument(ctx, e.sc, task.UUID, SGKDocumentInput{AgentUUID: ag, ContentBase64: samplePNG}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("image as PDF = %v", err)
	}
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\nsahte belge\n%%EOF\n"))
	done, err := e.svc.SaveSGKDocument(ctx, e.sc, task.UUID, SGKDocumentInput{AgentUUID: ag, ContentBase64: pdf})
	if err != nil || done.Status != StatusDone || done.SGK == nil || done.SGK.Document == nil {
		t.Fatalf("document %+v %v", done, err)
	}
	if e.arch.calls != 1 || e.arch.in.Category != "sgk" || !strings.HasPrefix(e.arch.in.Title, "SGK e-Borcu Yoktur – ") ||
		!strings.HasSuffix(e.arch.file, "-4821.pdf") || done.SGK.Document.Title != e.arch.in.Title {
		t.Fatalf("archive %+v %q", e.arch.in, e.arch.file)
	}
	if n := e.captchaRows(t); n != 0 {
		t.Fatalf("code image kept after done: %d rows", n)
	}
	if !e.notify.has("sgk_done") {
		t.Fatalf("no done notification: %v", e.notify.kinds)
	}
	// The code never reaches a notification text.
	for _, txt := range e.notify.texts {
		if strings.Contains(txt, "ab12c") {
			t.Fatalf("code in notification %q", txt)
		}
	}
}

// Kod zamanında yazılmazsa görev "kod bekleniyor" durumunda süresi dolarak
// biter; resim silinir. Telefon açınca ya da zamanlanmış süpürmede.
func TestSGKCaptchaExpires(t *testing.T) {
	e := sgkSetup(t)
	e.enableSGK(t)
	ctx := context.Background()
	e.workplace(t, e.engID, "4821")
	e.workplace(t, e.engID, "7730")
	run := e.request(t, e.engID)
	ag1, ag2 := e.agent(t, "machine-sgk-exp-1"), e.agent(t, "machine-sgk-exp-2")

	// Lazy: the phone opens an expired image.
	if _, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag1); err != nil {
		t.Fatal(err)
	}
	c, err := e.svc.SubmitCaptcha(ctx, e.sc, run.Items[0].UUID, CaptchaInput{AgentUUID: ag1, ImageBase64: samplePNG})
	if err != nil {
		t.Fatal(err)
	}
	e.age(t)
	if _, err := e.svc.Captcha(ctx, e.sc, run.Items[0].UUID); !errors.Is(err, ErrCaptchaExpired) {
		t.Fatalf("expired image = %v", err)
	}
	t1, err := e.svc.Get(ctx, e.sc, run.Items[0].UUID)
	if err != nil || t1.Status != StatusFailed || t1.ErrorCode != CodeSGKCaptchaExpired {
		t.Fatalf("expired task %+v %v", t1, err)
	}
	if tk, err := e.svc.TakeCaptcha(ctx, e.sc, run.Items[0].UUID, c.UUID, ag1); err != nil || tk.Status != CaptchaExpired {
		t.Fatalf("take after expiry %+v %v", tk, err)
	}
	if n := e.captchaRows(t); n != 0 {
		t.Fatalf("expired image kept: %d", n)
	}

	// Sweep: nobody opened the phone.
	if _, err := e.svc.Claim(ctx, e.sc, run.Items[1].UUID, ag2); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SubmitCaptcha(ctx, e.sc, run.Items[1].UUID, CaptchaInput{AgentUUID: ag2, ImageBase64: samplePNG}); err != nil {
		t.Fatal(err)
	}
	e.age(t)
	var n int
	err = rls.System(ctx, e.d.Pool, "test: SGK code sweep", func(ctx context.Context, _ pgx.Tx) error {
		var err error
		n, err = e.svc.SweepSGKCaptchas(ctx)
		return err
	})
	if err != nil || n != 1 {
		t.Fatalf("sweep %d %v", n, err)
	}
	t2, err := e.svc.Get(ctx, e.sc, run.Items[1].UUID)
	if err != nil || t2.Status != StatusFailed || t2.ErrorCode != CodeSGKCaptchaExpired {
		t.Fatalf("swept task %+v %v", t2, err)
	}
	if e.captchaRows(t) != 0 || !e.notify.has("sgk_failed") {
		t.Fatalf("after sweep rows=%d kinds=%v", e.captchaRows(t), e.notify.kinds)
	}
}

// Yanlış şifre: tek deneme, "SGK şifresini güncelleyin"; SGK'nın gerekçesi
// korunur; görev bitince kod resmi silinir; silinen işyerinin görevi alınınca
// biter.
func TestSGKFailuresAndRemovedLogin(t *testing.T) {
	e := sgkSetup(t)
	e.enableSGK(t)
	ctx := context.Background()
	e.workplace(t, e.engID, "4821")
	e.workplace(t, e.engID, "7730")
	run := e.request(t, e.engID)
	ag := e.agent(t, "machine-sgk-fail")
	first := run.Items[0]
	if _, err := e.svc.Claim(ctx, e.sc, first.UUID, ag); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SubmitCaptcha(ctx, e.sc, first.UUID, CaptchaInput{AgentUUID: ag, ImageBase64: samplePNG}); err != nil {
		t.Fatal(err)
	}
	f, err := e.svc.Finish(ctx, e.sc, first.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, ErrorCode: CodeSGKWrongPassword})
	if err != nil || f.Status != StatusFailed || !strings.Contains(f.ErrorMessage, "SGK şifresini güncelleyin") {
		t.Fatalf("wrong password %+v %v", f, err)
	}
	if n := e.captchaRows(t); n != 0 {
		t.Fatalf("code image kept after failure: %d", n)
	}
	if !e.notify.has("sgk_failed") {
		t.Fatalf("no failure notification: %v", e.notify.kinds)
	}
	if got := SGKErrorText(CodeSGKDebtFound, "Prim borcu bulunmaktadır"); !strings.Contains(got, "Prim borcu bulunmaktadır") {
		t.Fatalf("SGK reason dropped: %q", got)
	}
	// The second workplace's login was removed before the helper took it.
	second := run.Items[1]
	if err := e.svc.RevokeSGKWorkplace(ctx, e.sc, second.SGK.WorkplaceUUID); err != nil {
		t.Fatal(err)
	}
	g, err := e.svc.Claim(ctx, e.sc, second.UUID, ag)
	if err != nil || g.Status != StatusFailed || g.ErrorCode != CodeSGKLoginRemoved {
		t.Fatalf("removed login claim %+v %v", g, err)
	}
}

func TestSGKDocumentNameAndCode(t *testing.T) {
	day := time.Date(2026, 11, 28, 22, 30, 0, 0, time.UTC) // 29.11 in Türkiye
	title, file := SGKDocumentName(day, "4821")
	if title != "SGK e-Borcu Yoktur – 29.11.2026" || file != "sgk-e-borcu-yoktur-2026-11-29-4821.pdf" {
		t.Fatalf("%q %q", title, file)
	}
	if c, ok := NormalizeCaptchaCode(" 7k 2p9 "); !ok || c != "7k2p9" {
		t.Fatalf("%q %v", c, ok)
	}
	for _, bad := range []string{"", "ab", "abc-1", "ğüş12"} {
		if _, ok := NormalizeCaptchaCode(bad); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
	if got := SGKTaskLink("https://ofis.example.test", "ofis-a", uuid.Nil, uuid.Nil); !strings.Contains(got, "/t/ofis-a/sgk-borcu-yoktur/") {
		t.Fatalf("link %q", got)
	}
}

// Web panelin SGK uyarısı: aktarıcı bilgisayarın son heartbeat'indeki SGK
// ekran haritası ayarlarda döner; eski masaüstü (alan yok) null verir.
func TestSettingsSGKMapFromRunnerHeartbeat(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ag := e.agent(t, "machine-sgk-map")
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	beat := func(stats string) {
		t.Helper()
		err := rls.System(ctx, e.d.Pool, "test: heartbeat", func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE desktop_agents SET last_heartbeat = $2::jsonb WHERE uuid = $1`, ag, stats)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	beat(`{"watched_folders": 1}`)
	st, err := e.svc.GetSettings(ctx, e.sc)
	if err != nil || st.LucaRunner == nil || st.SGKMap != nil {
		t.Fatalf("old desktop: map = %+v runner = %+v %v", st.SGKMap, st.LucaRunner, err)
	}
	beat(`{"watched_folders": 1, "sgk_map": {"version": "placeholder-1", "placeholder": true}}`)
	st, err = e.svc.GetSettings(ctx, e.sc)
	if err != nil || st.SGKMap == nil || !st.SGKMap.Placeholder || st.SGKMap.Version != "placeholder-1" {
		t.Fatalf("placeholder map = %+v %v", st.SGKMap, err)
	}
	beat(`{"sgk_map": {"version": "2026-12-01", "placeholder": false}}`)
	st, err = e.svc.GetSettings(ctx, e.sc)
	if err != nil || st.SGKMap == nil || st.SGKMap.Placeholder || st.SGKMap.Version != "2026-12-01" {
		t.Fatalf("real map = %+v %v", st.SGKMap, err)
	}
	// Luca haritası: masaüstü bildirmezse sunucunun haritası; bildirirse o.
	server := serverLucaMap()
	if st.LucaMap == nil || server == nil || *st.LucaMap != *server {
		t.Fatalf("luca map fallback = %+v, server %+v", st.LucaMap, server)
	}
	beat(`{"luca_map": {"version": "placeholder-5", "placeholder": true}}`)
	st, err = e.svc.GetSettings(ctx, e.sc)
	if err != nil || st.LucaMap == nil || !st.LucaMap.Placeholder || st.LucaMap.Version != "placeholder-5" {
		t.Fatalf("luca placeholder map = %+v %v", st.LucaMap, err)
	}
}
