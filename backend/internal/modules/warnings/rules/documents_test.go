package rules

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Synthetic tax ids only (not real taxpayers).
const (
	listedID = "1000000001"
	otherID  = "1000000002"
)

func docCfg(limit any, parties []any, enabled bool) map[string]engine.Effective {
	return map[string]engine.Effective{
		CodeHighAmount:  {Code: CodeHighAmount, Enabled: true, Params: map[string]any{ParamAmountLimit: limit}},
		CodeBlacklisted: {Code: CodeBlacklisted, Enabled: enabled, Params: map[string]any{ParamParties: parties}},
	}
}

func codes(o engine.Outcome) []string {
	var out []string
	for _, f := range o.Findings {
		out = append(out, f.Code)
	}
	return out
}

func TestDocumentsHighAmountAndBlacklist(t *testing.T) {
	parties := []any{map[string]any{"tax_id": listedID, "reason": "test"}, otherID + " "}
	cfg := docCfg("50000", parties, true)
	in := DocumentInput{EntityType: catalog.EntityInvoice, EntityID: 7, Period: "2026-11", Amount: decimal.RequireFromString("50000.01"), PartyTaxID: listedID}
	outs, err := Documents{}.Check(in, cfg)
	if err != nil || len(outs) != 1 {
		t.Fatal(outs, err)
	}
	got := codes(outs[0])
	if len(got) != 2 || got[0] != CodeHighAmount || got[1] != CodeBlacklisted {
		t.Fatalf("findings %v", got)
	}
	if outs[0].Findings[1].Params["reason"] != "test" || outs[0].Findings[0].Params["limit"] != "50000.00" {
		t.Fatalf("params %+v", outs[0].Findings)
	}
	// Exactly at the limit and a party off the list: nothing, but both
	// codes stay owned (an earlier warning is resolved).
	in.Amount, in.PartyTaxID = decimal.RequireFromString("50000"), "1000000003"
	outs, _ = Documents{}.Check(in, cfg)
	if len(outs[0].Findings) != 0 || len(outs[0].Owned) != 2 {
		t.Fatalf("clean %+v", outs[0])
	}
	// A plain string entry matches too (trimmed).
	in.PartyTaxID = otherID
	outs, _ = Documents{}.Check(in, cfg)
	if got := codes(outs[0]); len(got) != 1 || got[0] != CodeBlacklisted {
		t.Fatalf("string entry %v", got)
	}
	// No limit (null) and the black list turned off.
	outs, _ = Documents{}.Check(DocumentInput{EntityType: catalog.EntityExpense, EntityID: 1, Amount: decimal.NewFromInt(1e9), PartyTaxID: listedID},
		docCfg(nil, parties, false))
	if len(outs[0].Findings) != 0 {
		t.Fatalf("off %+v", outs[0].Findings)
	}
}

func TestValidateParties(t *testing.T) {
	ok := []any{map[string]any{"tax_id": listedID, "reason": "x"}, map[string]any{"tax_id": "10000000021"}}
	if err := ValidateParties(ok); err != nil {
		t.Fatal(err)
	}
	bad := []any{
		"x",
		[]any{map[string]any{"tax_id": "123"}},
		[]any{map[string]any{"tax_id": listedID}, map[string]any{"tax_id": listedID}},
		[]any{map[string]any{"tax_id": listedID, "note": "x"}},
		[]any{map[string]any{"tax_id": listedID, "reason": 5.0}},
	}
	for i, b := range bad {
		if ValidateParties(b) == nil {
			t.Errorf("bad %d accepted", i)
		}
	}
}

func TestRoundingTolerance(t *testing.T) {
	if !RoundingTolerance(nil).Equal(DefaultRoundingTolerance) {
		t.Fatal("default")
	}
	cfg := func(v any) map[string]engine.Effective {
		return map[string]engine.Effective{CodeRounding: {Code: CodeRounding, Enabled: false, Params: map[string]any{ParamTolerance: v}}}
	}
	if got := RoundingTolerance(cfg("0.25")); got.String() != "0.25" {
		t.Fatalf("set %s", got)
	}
	if got := RoundingTolerance(cfg("0")); !got.IsZero() {
		t.Fatalf("zero %s", got)
	}
	for _, v := range []any{"-1", "6", nil, "x"} {
		if !RoundingTolerance(cfg(v)).Equal(DefaultRoundingTolerance) {
			t.Errorf("%v: want default", v)
		}
	}
	f := RoundingFinding(decimal.RequireFromString("-0.37"), decimal.RequireFromString("0.1"))
	if f.Params["difference"] != "0.37" || f.Params["tolerance"] != "0.10" {
		t.Fatalf("finding %+v", f)
	}
}

func TestZReport(t *testing.T) {
	cfg := map[string]engine.Effective{
		CodeHighAmount: {Code: CodeHighAmount, Enabled: true, Params: map[string]any{ParamAmountLimit: "1000"}},
		CodeRounding:   {Code: CodeRounding, Enabled: true, Params: map[string]any{ParamTolerance: "0.20"}},
	}
	diff := decimal.RequireFromString("0.25")
	in := ZReportInput{EntityID: 3, Period: "2026-11", Total: decimal.RequireFromString("1000.01"), Difference: &diff}
	high, rounding, err := ZReport(in, cfg)
	if err != nil || len(high) != 1 || len(rounding) != 1 {
		t.Fatalf("both %v %v %v", high, rounding, err)
	}
	if high[0].Params["limit"] != "1000.00" || rounding[0].Params["difference"] != "0.25" || rounding[0].Params["tolerance"] != "0.20" {
		t.Fatalf("params %+v %+v", high[0], rounding[0])
	}
	// Eşik içinde, tam sınırda ve fark ölçülemiyor: bulgu yok.
	small := decimal.RequireFromString("0.20")
	in.Total, in.Difference = decimal.RequireFromString("1000"), &small
	if high, rounding, _ = ZReport(in, cfg); len(high)+len(rounding) != 0 {
		t.Fatalf("clean %v %v", high, rounding)
	}
	in.Difference = nil
	if _, rounding, _ = ZReport(in, cfg); len(rounding) != 0 {
		t.Fatal("no difference")
	}
	// Reddedilen rapor: bulgu yok (açık uyarılar kapanır).
	in.Total, in.Difference, in.Rejected = decimal.RequireFromString("5000"), &diff, true
	if high, rounding, _ = ZReport(in, cfg); len(high)+len(rounding) != 0 {
		t.Fatalf("rejected %v %v", high, rounding)
	}
}
