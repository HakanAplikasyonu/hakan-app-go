package officialnotices

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

type memStore map[string][]byte

func (m memStore) Upload(_ context.Context, f storage.File, path string) error {
	b, err := io.ReadAll(f.Body)
	m[path] = b
	return err
}

func (m memStore) Download(_ context.Context, path string) (io.ReadCloser, int64, error) {
	return io.NopCloser(bytes.NewReader(m[path])), int64(len(m[path])), nil
}

type sentTo struct {
	template string
	user     int64
	url      string
	vars     map[string]string
}

type notifier struct{ got []sentTo }

func (n *notifier) Enqueue(_ context.Context, in notifmodel.EnqueueInput) ([]notifmodel.Notification, error) {
	n.got = append(n.got, sentTo{in.TemplateCode, *in.UserID, *in.ActionURL, in.TemplateVars})
	return nil, nil
}

// take returns what was sent since the last call.
func (n *notifier) take() []sentTo {
	out := n.got
	n.got = nil
	return out
}

type world struct {
	d                       *testdb.DB
	svc                     *Service
	sent                    *notifier
	now                     time.Time
	org, eng, tp            int64
	owner, assigned, member int64
}

func setup(t *testing.T) *world {
	t.Helper()
	d := testdb.Open(t)
	w := &world{d: d, sent: &notifier{}, now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	w.org = d.Organization(t)
	w.owner, w.assigned, w.member = d.User(t), d.User(t), d.User(t)
	d.Member(t, w.org, w.owner, "owner")
	d.Member(t, w.org, w.assigned, "accountant")
	w.tp = d.Taxpayer(t, "legal", "9000000055")
	w.eng = d.Engagement(t, w.org, w.tp)
	w.exec(t, `INSERT INTO taxpayer_members (taxpayer_id, user_id, role) VALUES ($1, $2, 'owner')`, w.tp, w.member)
	w.svc = New(d.Pool, memStore{}, w.sent, "https://app.test/", nil).WithClock(func() time.Time { return w.now })
	return w
}

func (w *world) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := w.d.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (w *world) create(t *testing.T, by, delivered, due string) Notice {
	t.Helper()
	inst, subj := "  Örnek   Vergi Dairesi ", "Ödeme emri"
	n, err := w.svc.Create(context.Background(), w.tp, w.member, by, Input{Institution: &inst, Subject: &subj, DeliveredOn: &delivered, DueOn: &due})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (w *world) remind(t *testing.T) []sentTo {
	t.Helper()
	if _, err := w.svc.SendReminders(context.Background()); err != nil {
		t.Fatal(err)
	}
	return w.sent.take()
}

func TestRecordTellsTheOtherSide(t *testing.T) {
	w := setup(t)
	n := w.create(t, ByTaxpayer, "2026-11-28", "2026-12-20")
	if n.Institution != "Örnek Vergi Dairesi" || n.ServedOn != "2026-12-03" || *n.DueOn != "2026-12-20" || *n.DaysLeft != 19 {
		t.Fatalf("notice %+v", n)
	}
	// Nobody is assigned: the office owner hears about it.
	got := w.sent.take()
	if len(got) != 1 || got[0].user != w.owner || got[0].template != TemplateRecorded || !strings.Contains(got[0].url, "/t/") ||
		!strings.Contains(got[0].url, "/official-notices?engagement=") || !strings.HasSuffix(got[0].url, "&notice="+n.UUID.String()) {
		t.Fatalf("sent %+v", got)
	}
	if v := got[0].vars; v["served_on"] != "03.12.2026" || v["due_text_tr"] != "Cevap ya da dava için son gün: 20.12.2026." {
		t.Fatalf("vars %v", v)
	}

	w.exec(t, `INSERT INTO engagement_assignments (organization_id, engagement_id, user_id) VALUES ($1, $2, $3)`, w.org, w.eng, w.assigned)
	w.create(t, ByTaxpayer, "2026-11-28", "")
	if got = w.sent.take(); len(got) != 1 || got[0].user != w.assigned || got[0].vars["due_text_tr"] != "Son gün girilmedi." {
		t.Fatalf("with an assignee: %+v", got)
	}

	w.create(t, ByOffice, "2026-11-28", "")
	if got = w.sent.take(); len(got) != 1 || got[0].user != w.member || !strings.HasPrefix(got[0].url, "https://app.test/m/") {
		t.Fatalf("from the office: %+v", got)
	}
}

func TestRemindersGoOutOnce(t *testing.T) {
	w := setup(t)
	n := w.create(t, ByOffice, "2026-11-28", "2026-12-11")
	w.sent.take()
	days := func(from, to int) (total int) {
		for d := from; d <= to; d++ {
			w.now = time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC)
			total += len(w.remind(t))
			if again := w.remind(t); len(again) != 0 {
				t.Fatalf("%d December: sent again %+v", d, again)
			}
		}
		return total
	}
	// Two people (member and office owner) for each of 7, 3 and 1 days.
	if got := days(1, 3); got != 0 {
		t.Fatalf("more than a week before: %d", got)
	}
	if got := days(4, 4); got != 2 {
		t.Fatalf("7 days before: %d", got)
	}
	if got := days(5, 7); got != 0 {
		t.Fatalf("6 to 4 days before: %d", got)
	}
	if got := days(8, 9); got != 2 {
		t.Fatalf("3 days before: %d", got)
	}
	if got := days(10, 14); got != 2 {
		t.Fatalf("1 day before and after: %d", got)
	}

	// A new last day starts over.
	due := "2026-12-21"
	if _, err := w.svc.Update(context.Background(), w.tp, n.UUID, Input{DueOn: &due}); err != nil {
		t.Fatal(err)
	}
	if got := days(14, 14); got != 2 {
		t.Fatalf("after the last day moved: %d", got)
	}
	// Closed: silent. Open again: the next step goes out.
	yes, no := true, false
	if v, err := w.svc.Update(context.Background(), w.tp, n.UUID, Input{Closed: &yes}); err != nil || v.ClosedAt == nil || v.DaysLeft != nil {
		t.Fatalf("close: %+v %v", v, err)
	}
	if got := days(18, 18); got != 0 {
		t.Fatalf("closed: %d", got)
	}
	if v, err := w.svc.Update(context.Background(), w.tp, n.UUID, Input{Closed: &no}); err != nil || v.ClosedAt != nil {
		t.Fatalf("reopen: %+v %v", v, err)
	}
	if got := days(18, 18); got != 2 {
		t.Fatalf("open again: %d", got)
	}
}

func TestRemindersWaitForTheDay(t *testing.T) {
	w := setup(t)
	w.create(t, ByOffice, "2026-11-28", "2026-12-02")
	w.sent.take()
	w.now = time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC) // 04:00 in Türkiye
	if got := w.remind(t); len(got) != 0 {
		t.Fatalf("at night: %+v", got)
	}
	w.now = time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	if got := w.remind(t); len(got) != 2 || got[0].template != TemplateDue {
		t.Fatalf("in the morning: %+v", got)
	}
}

func TestOfficeTurnsItOff(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	w.create(t, ByOffice, "2026-11-28", "2026-12-02")
	w.sent.take()
	for _, c := range []struct {
		value string
		on    bool
	}{{"false", false}, {"true", true}} {
		w.exec(t, `UPDATE organizations SET settings = jsonb_build_object('official_notices', $2::boolean) WHERE id = $1`, w.org, c.value)
		office, err := w.svc.OfficeEnabled(ctx, w.org)
		if err != nil || office != c.on {
			t.Fatalf("office %v %v", office, err)
		}
		mine, err := w.svc.TaxpayerEnabled(ctx, w.tp)
		if err != nil || mine != c.on {
			t.Fatalf("taxpayer %v %v", mine, err)
		}
		if got := w.remind(t); (len(got) > 0) != c.on {
			t.Fatalf("setting %s: sent %+v", c.value, got)
		}
	}
}

func TestListAndDocument(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	late := w.create(t, ByOffice, "2026-11-28", "2026-12-30")
	none := w.create(t, ByOffice, "2026-11-28", "")
	soon := w.create(t, ByTaxpayer, "2026-11-28", "2026-12-05")
	yes := true
	if _, err := w.svc.Update(ctx, w.tp, late.UUID, Input{Closed: &yes}); err != nil {
		t.Fatal(err)
	}
	mine, total, err := w.svc.List(ctx, w.tp, Filter{Limit: 10})
	if err != nil || total != 3 || mine[0].UUID != soon.UUID || mine[1].UUID != none.UUID || mine[2].UUID != late.UUID {
		t.Fatalf("list %d %+v %v", total, mine, err)
	}
	office, total, err := w.svc.ListOffice(ctx, w.org, Filter{Status: "open", Limit: 1})
	if err != nil || total != 2 || len(office) != 1 || office[0].UUID != soon.UUID || office[0].TaxpayerTitle == "" {
		t.Fatalf("office list %d %+v %v", total, office, err)
	}
	other := uuid.New()
	if _, total, err = w.svc.ListOffice(ctx, w.org, Filter{Engagement: &other, Limit: 10}); err != nil || total != 0 {
		t.Fatalf("another engagement: %d %v", total, err)
	}

	if _, err := w.svc.OpenDocument(ctx, w.tp, soon.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no document yet: %v", err)
	}
	if _, err := w.svc.SetDocument(ctx, w.tp, soon.UUID, "a.exe", []byte("MZ not a document")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("not a document: %v", err)
	}
	n, err := w.svc.SetDocument(ctx, w.tp, soon.UUID, `C:\belgeler\tebligat.pdf`, []byte("%PDF-1.4\nörnek"))
	if err != nil || n.Document == nil || n.Document.FileName != "tebligat.pdf" {
		t.Fatalf("document %+v %v", n.Document, err)
	}
	f, err := w.svc.OpenDocument(ctx, w.tp, soon.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(f.Body); string(b) != "%PDF-1.4\nörnek" || f.ContentType != "application/pdf" {
		t.Fatalf("file %q %s", b, f.ContentType)
	}
}

func TestInvalidInput(t *testing.T) {
	w := setup(t)
	s := func(v string) *string { return &v }
	ok := func() Input {
		return Input{Institution: s("Kurum"), Subject: s("Konu"), DeliveredOn: s("2026-12-01")}
	}
	yes := true
	for name, change := range map[string]func(*Input){
		"no institution":    func(in *Input) { in.Institution = nil },
		"blank subject":     func(in *Input) { in.Subject = s("  ") },
		"no delivery day":   func(in *Input) { in.DeliveredOn = nil },
		"tomorrow":          func(in *Input) { in.DeliveredOn = s("2026-12-02") },
		"not a date":        func(in *Input) { in.DeliveredOn = s("01.12.2026") },
		"due before":        func(in *Input) { in.DueOn = s("2026-11-30") },
		"long subject":      func(in *Input) { in.Subject = s(strings.Repeat("ş", MaxSubject+1)) },
		"closed on arrival": func(in *Input) { in.Closed = &yes },
	} {
		in := ok()
		change(&in)
		if _, err := w.svc.Create(context.Background(), w.tp, w.member, ByOffice, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := w.sent.take(); len(got) != 0 {
		t.Fatalf("a refused record was announced: %+v", got)
	}
}

// Another mükellef and another office see nothing.
func TestOnlyTheOwnMukellef(t *testing.T) {
	w := setup(t)
	n := w.create(t, ByOffice, "2026-11-28", "")
	stranger := w.d.Taxpayer(t, "legal", "9000000056")
	if _, err := w.svc.Get(context.Background(), stranger, n.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another taxpayer: %v", err)
	}
	for name, c := range map[string]struct {
		scope rls.Scope
		want  int
	}{
		"own":     {rls.Scope{TaxpayerIDs: []int64{w.tp}}, 1},
		"another": {rls.Scope{TaxpayerIDs: []int64{stranger}}, 0},
	} {
		var got int
		if err := rls.WithScope(context.Background(), w.d.Pool, c.scope, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM official_notices`).Scan(&got)
		}); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: row level security shows %d, want %d", name, got, c.want)
		}
	}
}

// In the API the mükellef's request runs in its own row level security scope,
// where the office's members are not visible; the office must still be told.
func TestRecordInTaxpayerScopeTellsTheOffice(t *testing.T) {
	w := setup(t)
	if err := rls.WithScope(context.Background(), w.d.Pool, rls.Scope{UserID: w.member, TaxpayerIDs: []int64{w.tp}}, func(ctx context.Context, _ pgx.Tx) error {
		if on, err := w.svc.TaxpayerEnabled(ctx, w.tp); err != nil || !on {
			t.Errorf("enabled %v %v", on, err)
		}
		inst, subj, day := "Kurum", "Konu", "2026-12-01"
		_, err := w.svc.Create(ctx, w.tp, w.member, ByTaxpayer, Input{Institution: &inst, Subject: &subj, DeliveredOn: &day})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.sent.take(); len(got) != 1 || got[0].user != w.owner {
		t.Fatalf("sent %+v", got)
	}
}
