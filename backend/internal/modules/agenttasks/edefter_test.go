package agenttasks

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestEdefterPeriod(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	if p, err := EdefterPeriod(" 2026-10 ", now); err != nil || p != "2026-10" {
		t.Fatalf("valid month = %q %v", p, err)
	}
	if p, err := EdefterPeriod("2026-11", now); err != nil || p != "2026-11" {
		t.Fatalf("this month = %q %v", p, err)
	}
	for _, bad := range []string{"", "2026-13", "2026/10", "2026-12"} {
		if _, err := EdefterPeriod(bad, now); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q = %v", bad, err)
		}
	}
}

func TestCheckEdefterResult(t *testing.T) {
	if _, err := CheckEdefterResult(nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nil result = %v", err)
	}
	neg := -1
	for _, bad := range []EdefterResult{
		{UncompliantCount: -1},
		{UncompliantCount: MaxEdefterCount + 1},
		{UncompliantCount: 1, DuplicateCount: &neg},
	} {
		if _, err := CheckEdefterResult(&bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v = %v", bad, err)
		}
	}
	two := 2
	details := make([]EdefterDetail, MaxEdefterDetails+5)
	for i := range details {
		details[i] = EdefterDetail{DocumentNo: " F-1 ", Reason: strings.Repeat("x", 500)}
	}
	got, err := CheckEdefterResult(&EdefterResult{UncompliantCount: 3, DuplicateCount: &two, Details: details})
	if err != nil {
		t.Fatal(err)
	}
	if got.UncompliantCount != 3 || got.DuplicateCount == nil || *got.DuplicateCount != 2 || len(got.Details) != MaxEdefterDetails {
		t.Fatalf("result %+v", got)
	}
	if got.Details[0].DocumentNo != "F-1" || len([]rune(got.Details[0].Reason)) > maxEdefterText {
		t.Fatalf("detail %+v", got.Details[0])
	}
	// Mükerrer denetimi yoksa null kalır; ayrıntı boş liste.
	plain, err := CheckEdefterResult(&EdefterResult{})
	if err != nil || plain.DuplicateCount != nil || plain.Details == nil || len(plain.Details) != 0 {
		t.Fatalf("plain %+v %v", plain, err)
	}
}

func TestEdefterView(t *testing.T) {
	if edefterView(nil) != nil || edefterView([]byte("bozuk")) != nil {
		t.Fatal("empty or broken result must be nil")
	}
	v := edefterView([]byte(`{"uncompliant_count":4,"duplicate_count":null}`))
	if v == nil || v.UncompliantCount != 4 || v.DuplicateCount != nil || v.Details == nil {
		t.Fatalf("view %+v", v)
	}
}
