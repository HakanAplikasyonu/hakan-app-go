package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

// matrixStore serves only the two matrix reads; every other method panics.
type matrixStore struct {
	Store
	engs   []MatrixEngagement
	counts MatrixCounts
}

func (m matrixStore) MatrixEngagements(context.Context, MatrixFilter) ([]MatrixEngagement, int64, error) {
	return m.engs, int64(len(m.engs)), nil
}

func (m matrixStore) MatrixCounts(context.Context, int64, []int64, []string) (MatrixCounts, error) {
	return m.counts, nil
}

// #34 denetim: a period with no record and no return is not "ready for the
// return"; a period with data and nothing open is; a prepared return alone
// counts as data.
func TestMatrixReadyNeedsData(t *testing.T) {
	const p = "2026-10"
	empty := MatrixEngagement{ID: 1, UUID: uuid.New(), TaxpayerTitle: "Boş"}
	loaded := MatrixEngagement{ID: 2, UUID: uuid.New(), TaxpayerTitle: "Dolu"}
	filed := MatrixEngagement{ID: 3, UUID: uuid.New(), TaxpayerTitle: "Beyanlı"}
	pending := MatrixEngagement{ID: 4, UUID: uuid.New(), TaxpayerTitle: "Bekleyen"}
	st := matrixStore{
		engs: []MatrixEngagement{empty, loaded, filed, pending},
		counts: MatrixCounts{
			HasData: map[MatrixKey]bool{{EngagementID: 2, Period: p}: true, {EngagementID: 4, Period: p}: true},
			Returns: map[MatrixKey][]CellReturn{{EngagementID: 3, Period: p}: {{Kind: "kdv1", Status: "draft"}}},
			Pending: map[MatrixKey]PendingWork{{EngagementID: 4, Period: p}: {BankTransactions: 2}},
		},
	}
	svc := New(st).WithClock(func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) })
	m, err := svc.Matrix(context.Background(), MatrixFilter{OrganizationID: 1, AllEngagements: true, Limit: 10}, p, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Cell{}
	for _, row := range m.Items {
		got[row.TaxpayerTitle] = row.Cells[0]
	}
	for title, want := range map[string][2]bool{
		"Boş": {false, false}, "Dolu": {true, true}, "Beyanlı": {true, true}, "Bekleyen": {true, false},
	} {
		c := got[title]
		if c.HasData != want[0] || c.Ready != want[1] {
			t.Errorf("%s: has_data=%v ready=%v, want %v %v", title, c.HasData, c.Ready, want[0], want[1])
		}
	}
}

// #1145: each row carries the return kinds the engagement has records of
// (the calendar tracks only those); a row without any gets an empty list,
// never null.
func TestMatrixReturnKinds(t *testing.T) {
	a := MatrixEngagement{ID: 1, UUID: uuid.New(), TaxpayerTitle: "A"}
	b := MatrixEngagement{ID: 2, UUID: uuid.New(), TaxpayerTitle: "B"}
	st := matrixStore{
		engs: []MatrixEngagement{a, b},
		counts: MatrixCounts{ReturnKinds: map[int64][]ReturnKind{
			1: {{Kind: "kdv1", FirstPeriod: "2026-03"}, {Kind: "muhsgk", FirstPeriod: "2026-05"}},
		}},
	}
	svc := New(st).WithClock(func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) })
	m, err := svc.Matrix(context.Background(), MatrixFilter{OrganizationID: 1, AllEngagements: true, Limit: 10}, "2026-10", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Items[0].ReturnKinds; len(got) != 2 || got[0].Kind != "kdv1" || got[1].FirstPeriod != "2026-05" {
		t.Errorf("A return kinds = %+v", got)
	}
	if got := m.Items[1].ReturnKinds; got == nil || len(got) != 0 {
		t.Errorf("B return kinds = %#v, want empty list", got)
	}
}
