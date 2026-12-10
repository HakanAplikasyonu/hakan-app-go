package usecase

import (
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
)

// The #1167 review settings: black list objects, the kuruş farkı eşiği's
// range and a positive high amount limit. Tax ids are synthetic.
func TestValidateSpecialParams(t *testing.T) {
	cases := []struct {
		code, key string
		v         any
		ok        bool
	}{
		{rules.CodeBlacklisted, rules.ParamParties, []any{map[string]any{"tax_id": "1000000001", "reason": "x"}}, true},
		{rules.CodeBlacklisted, rules.ParamParties, []any{}, true},
		{rules.CodeBlacklisted, rules.ParamParties, []any{map[string]any{"tax_id": "12"}}, false},
		{rules.CodeRounding, rules.ParamTolerance, "0.25", true},
		{rules.CodeRounding, rules.ParamTolerance, "0", true},
		{rules.CodeRounding, rules.ParamTolerance, "-0.01", false},
		{rules.CodeRounding, rules.ParamTolerance, "5.01", false},
		{rules.CodeRounding, rules.ParamTolerance, nil, false},
		{rules.CodeHighAmount, rules.ParamAmountLimit, "100000", true},
		{rules.CodeHighAmount, rules.ParamAmountLimit, nil, true},
		{rules.CodeHighAmount, rules.ParamAmountLimit, "0", false},
	}
	for _, c := range cases {
		handled, err := validateSpecial(c.code, c.key, c.v)
		if !handled || (err == nil) != c.ok {
			t.Errorf("%s.%s %v: handled %v err %v", c.code, c.key, c.v, handled, err)
		}
	}
	if handled, _ := validateSpecial("UNUSUAL_AMOUNT", "multiplier", "3"); handled {
		t.Error("other params use the generic check")
	}
}
