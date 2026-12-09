package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/build"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/mapping"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/parse"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/target"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

type lockingTarget struct {
	confirmed *bool
}

func (lockingTarget) Heuristic(parse.Layout) mapping.Mapping { return mapping.Mapping{} }

func (t lockingTarget) Commit(_ context.Context, in target.Input) (target.Result, error) {
	*t.confirmed = in.ConfirmLocked
	if !in.ConfirmLocked {
		return target.Result{}, &target.LockedError{Rows: 1, Periods: []string{"2026-10"}}
	}
	return target.Result{Added: 1, Held: 1, HeldPeriods: []string{"2026-10"}}, nil
}

// #1130: an expense / Z report module that holds rows of a locked period
// stops the commit with the invoice rows' confirmation error; confirmed,
// the held rows are in the summary.
func TestCommitRecordsLockedRowsNeedConfirmation(t *testing.T) {
	var confirmed bool
	s := &Service{targets: map[string]target.Target{}}
	s.WithTarget(mapping.Expenses, lockingTarget{confirmed: &confirmed})
	rec, _ := json.Marshal(map[string]string{"date": "2026-10-03", "total": "120.00"})
	row := db.ExcelImport{DataType: text(mapping.Expenses), Mapping: []byte(`{}`)}
	rows := []db.ExcelImportRow{{RowNo: 2, Result: build.ResultOK, Record: rec}}

	var sum Summary
	err := s.commitRecords(context.Background(), engagementctx.Scope{}, 1, row, rows, &sum, false)
	var locked *LockedPeriodError
	if !errors.As(err, &locked) || locked.Rows != 1 || locked.Periods[0] != "2026-10" || confirmed {
		t.Fatalf("unconfirmed: %v", err)
	}
	if err := s.commitRecords(context.Background(), engagementctx.Scope{}, 1, row, rows, &sum, true); err != nil || !confirmed {
		t.Fatalf("confirmed: %v", err)
	}
	if sum.Added != 1 || sum.Held != 1 || len(sum.HeldPeriods) != 1 {
		t.Fatalf("summary %+v", sum)
	}
}
