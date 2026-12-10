package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Due date per kind (#1145, denetim 48): the legal day, moved to the next
// working day on a weekend or public holiday (VUK 18).
func TestKindDueDate(t *testing.T) {
	cases := []struct {
		kind, period, want string
		rolled             bool
	}{
		{"kdv1", "2026-09", "2026-10-28", false},   // 28 Ekim yarım gün: kaymaz
		{"kdv2", "2026-09", "2026-10-28", false},   // KDV2 de 28'i
		{"muhsgk", "2026-09", "2026-10-26", false}, // 26'sı
		{"damga", "2026-09", "2026-10-26", false},  // damga 26'sı
		{"kdv1", "2026-04", "2026-06-01", true},    // 28 Mayıs Kurban Bayramı, 31 Pazar
		{"muhsgk", "2026-04", "2026-05-26", false}, // arife tatil değil
		{"babs", "2026-01", "2026-03-02", true},    // 28 Şubat Cumartesi
		{"babs", "2026-09", "2026-11-02", true},    // 31 Ekim Cumartesi
		{"gecici", "2026-03", "2026-05-18", true},  // 17 Mayıs Pazar
		{"gecici", "2026-06", "2026-08-17", false},
		{"gecici", "2026-09", "2026-11-17", false},
	}
	for _, c := range cases {
		due, rolled, err := KindDueDate(c.kind, c.period)
		if err != nil {
			t.Fatalf("%s %s: %v", c.kind, c.period, err)
		}
		if got := due.Format(time.DateOnly); got != c.want || rolled != c.rolled {
			t.Errorf("%s %s: %s rolled=%v, want %s rolled=%v", c.kind, c.period, got, rolled, c.want, c.rolled)
		}
	}
	// Geçici vergi only for quarters ending in March, June, September.
	for _, p := range []string{"2026-04", "2026-12"} {
		if _, _, err := KindDueDate(KindGecici, p); !errors.Is(err, ErrNoDeadline) {
			t.Errorf("gecici %s: %v, want ErrNoDeadline", p, err)
		}
	}
	if _, _, err := KindDueDate("yillik", "2026-03"); err == nil {
		t.Error("unknown kind has a due date")
	}
}

func TestParseAssignee(t *testing.T) {
	id := uuid.New()
	for in, want := range map[string]AssigneeFilter{
		"": {}, "all": {}, "me": {UserID: 7}, "none": {Unassigned: true}, id.String(): {User: id},
	} {
		got, err := ParseAssignee(in, 7)
		if err != nil || got != want {
			t.Errorf("%q: %+v %v, want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"x", uuid.Nil.String()} {
		if _, err := ParseAssignee(bad, 7); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := ParseAssignee("me", 0); !errors.Is(err, ErrInvalid) {
		t.Error("me without a user accepted")
	}
}

func TestObligationOf(t *testing.T) {
	kinds := []ReturnKind{{Kind: "kdv1", FirstPeriod: "2026-03"}}
	for _, c := range []struct {
		kinds        []ReturnKind
		kind, period string
		record       bool
		want         string
	}{
		{nil, "kdv1", "2026-09", false, ObligationUnknown},
		{kinds, "kdv1", "2026-09", false, ObligationYes},
		{kinds, "kdv1", "2026-02", false, ObligationUnknown},
		{kinds, "muhsgk", "2026-09", false, ObligationNo},
		{kinds, "muhsgk", "2026-09", true, ObligationYes},
		{kinds, KindGecici, "2026-09", false, ObligationUnknown},
	} {
		if got := obligationOf(c.kinds, c.kind, c.period, c.record); got != c.want {
			t.Errorf("%s %s record=%v: %s, want %s", c.kind, c.period, c.record, got, c.want)
		}
	}
}

// deadlineStore serves only the deadline reads.
type deadlineStore struct {
	Store
	engs []MatrixEngagement
	rec  DeadlineRecords
	// periods: the periods the service asked records for.
	periods *[]string
}

func (d deadlineStore) DeadlineEngagements(context.Context, DeadlineFilter) ([]MatrixEngagement, error) {
	return d.engs, nil
}

func (d deadlineStore) DeadlineRecords(_ context.Context, _ int64, _ []int64, periods []string) (DeadlineRecords, error) {
	if d.periods != nil {
		*d.periods = periods
	}
	return d.rec, nil
}

func TestOfficeDeadlines(t *testing.T) {
	alfa := MatrixEngagement{ID: 1, UUID: uuid.New(), TaxpayerTitle: "Alfa Ticaret"}
	beta := MatrixEngagement{ID: 2, UUID: uuid.New(), TaxpayerTitle: "Beta Yapı"}
	filed := "100.00"
	staff := []Assignee{{UserUUID: uuid.New(), Name: "Deneme Personel"}}
	var asked []string
	st := deadlineStore{
		engs: []MatrixEngagement{alfa, beta},
		rec: DeadlineRecords{
			ReturnKinds: map[int64][]ReturnKind{1: {{Kind: "kdv1", FirstPeriod: "2026-01"}, {Kind: "muhsgk", FirstPeriod: "2026-01"}}},
			Returns:     map[MatrixKey][]CellReturn{{EngagementID: 1, Period: "2026-09"}: {{Kind: "kdv1", Status: "filed", PayableAmount: &filed}}},
			Assignees:   map[int64][]Assignee{1: staff},
		},
		periods: &asked,
	}
	svc := New(st).WithClock(func() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) })
	ctx := context.Background()
	d, err := svc.Deadlines(ctx, DeadlineFilter{OrganizationID: 1, AllEngagements: true, From: "2026-10-01", To: "2026-11-30"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Today != "2026-11-10" || d.From != "2026-10-01" || d.To != "2026-11-30" || d.Truncated {
		t.Fatalf("window: %+v", d)
	}
	got := map[string]DeadlineRow{}
	for _, r := range d.Items {
		got[r.TaxpayerTitle+" "+r.Kind+" "+r.Period] = r
	}
	if int(d.Total) != len(d.Items) || len(got) != len(d.Items) {
		t.Fatalf("total %d, items %d", d.Total, len(d.Items))
	}
	want := map[string]struct {
		due, status, ob string
		left            int
	}{
		"Alfa Ticaret kdv1 2026-09":   {"2026-10-28", DeadlineFiled, ObligationYes, -13},
		"Alfa Ticaret muhsgk 2026-09": {"2026-10-26", DeadlineNotFiled, ObligationYes, -15},
		"Alfa Ticaret gecici 2026-09": {"2026-11-17", DeadlineUnknown, ObligationUnknown, 7},
		"Alfa Ticaret kdv1 2026-10":   {"2026-11-30", DeadlineNotFiled, ObligationYes, 20},
		"Alfa Ticaret muhsgk 2026-10": {"2026-11-26", DeadlineNotFiled, ObligationYes, 16},
		// Beta has no record: every kind is unknown, passed ones too
		// (never late; the client hides them).
		"Beta Yapı muhsgk 2026-09": {"2026-10-26", DeadlineUnknown, ObligationUnknown, -15},
		"Beta Yapı damga 2026-09":  {"2026-10-26", DeadlineUnknown, ObligationUnknown, -15},
		"Beta Yapı kdv1 2026-09":   {"2026-10-28", DeadlineUnknown, ObligationUnknown, -13},
		"Beta Yapı kdv2 2026-09":   {"2026-10-28", DeadlineUnknown, ObligationUnknown, -13},
		"Beta Yapı babs 2026-09":   {"2026-11-02", DeadlineUnknown, ObligationUnknown, -8},
		"Beta Yapı gecici 2026-09": {"2026-11-17", DeadlineUnknown, ObligationUnknown, 7},
		"Beta Yapı muhsgk 2026-10": {"2026-11-26", DeadlineUnknown, ObligationUnknown, 16},
		"Beta Yapı damga 2026-10":  {"2026-11-26", DeadlineUnknown, ObligationUnknown, 16},
		"Beta Yapı kdv1 2026-10":   {"2026-11-30", DeadlineUnknown, ObligationUnknown, 20},
		"Beta Yapı kdv2 2026-10":   {"2026-11-30", DeadlineUnknown, ObligationUnknown, 20},
		"Beta Yapı babs 2026-10":   {"2026-11-30", DeadlineUnknown, ObligationUnknown, 20},
	}
	for k, w := range want {
		r, ok := got[k]
		if !ok {
			t.Errorf("missing %s", k)
			continue
		}
		if r.DueDate != w.due || r.Status != w.status || r.Obligation != w.ob || r.DaysLeft != w.left {
			t.Errorf("%s: %+v, want %+v", k, r, w)
		}
	}
	if len(got) != len(want) {
		// Alfa does not file kdv2 / damga / babs (no): not listed.
		t.Errorf("rows: %d, want %d: %v", len(got), len(want), got)
	}
	if r := got["Alfa Ticaret kdv1 2026-09"]; r.PayableAmount == nil || *r.PayableAmount != filed || r.ReturnStatus == nil || *r.ReturnStatus != "filed" {
		t.Errorf("filed row: %+v", r)
	}
	if r := got["Alfa Ticaret kdv1 2026-10"]; len(r.Assignees) != 1 || r.Assignees[0].Name != "Deneme Personel" {
		t.Errorf("assignees: %+v", r.Assignees)
	}
	if r := got["Beta Yapı kdv1 2026-10"]; r.Assignees == nil || len(r.Assignees) != 0 {
		t.Errorf("unassigned row: %+v", r.Assignees)
	}
	// By due date, then taxpayer, then kind order.
	for i := 1; i < len(d.Items); i++ {
		if d.Items[i-1].DueDate > d.Items[i].DueDate {
			t.Fatalf("not by due date: %v then %v", d.Items[i-1], d.Items[i])
		}
	}
	if first := d.Items[0]; first.Kind != "muhsgk" || first.DueDate != "2026-10-26" {
		t.Errorf("first row: %+v", first)
	}
	// Records are read only for the periods whose deadline is in the window.
	for _, p := range asked {
		if p < "2026-08" || p > "2026-11" {
			t.Errorf("records read for %s", p)
		}
	}

	// Paging keeps the total.
	pg, err := svc.Deadlines(ctx, DeadlineFilter{OrganizationID: 1, From: "2026-10-01", To: "2026-11-30", Limit: 2, Offset: 1})
	if err != nil || pg.Total != d.Total || len(pg.Items) != 2 || pg.Items[0].EngagementUUID != d.Items[1].EngagementUUID || pg.Items[0].Kind != d.Items[1].Kind {
		t.Fatalf("page: %+v %v", pg, err)
	}
	// One kind.
	g, err := svc.Deadlines(ctx, DeadlineFilter{OrganizationID: 1, From: "2026-10-01", To: "2026-11-30", Kind: KindGecici})
	if err != nil || g.Total != 2 || len(g.Kinds) != 1 {
		t.Fatalf("gecici: %+v %v", g, err)
	}
	// Default window: today .. 30 days on.
	def, err := svc.Deadlines(ctx, DeadlineFilter{OrganizationID: 1})
	if err != nil || def.From != "2026-11-10" || def.To != "2026-12-10" {
		t.Fatalf("default window: %+v %v", def, err)
	}
	for _, r := range def.Items {
		if r.DaysLeft < 0 || r.DaysLeft > 30 {
			t.Errorf("outside the default window: %+v", r)
		}
	}
}

func TestDeadlinesWindowBounds(t *testing.T) {
	svc := New(deadlineStore{}).WithClock(func() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) })
	ctx := context.Background()
	for _, f := range []DeadlineFilter{
		{From: "2026-11-30", To: "2026-11-01"}, // to before from
		{From: "2026-01-01", To: "2026-12-31"}, // more than 200 days
		{From: "10.11.2026"},                   // not YYYY-MM-DD
		{To: "2026-13-01"},
		{Kind: "yillik"},
	} {
		f.OrganizationID = 1
		if _, err := svc.Deadlines(ctx, f); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v, want ErrInvalid", f, err)
		}
	}
	if _, err := svc.Deadlines(ctx, DeadlineFilter{}); !errors.Is(err, ErrEngagementScoped) {
		t.Errorf("no office: %v", err)
	}
	// Exactly 200 days is allowed; limit is capped.
	d, err := svc.Deadlines(ctx, DeadlineFilter{OrganizationID: 1, From: "2026-06-01", To: "2026-12-18", Limit: 100000})
	if err != nil || d.Limit != MaxDeadlineLimit {
		t.Fatalf("200 days: %+v %v", d, err)
	}
}
