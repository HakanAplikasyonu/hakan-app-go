package posting

import "testing"

// #780: kabul edilmiş fiş kuralı "rule" kaynağıyla önerilir.
func TestSuggestWithReceiptRule(t *testing.T) {
	cats := []Category{{Code: FallbackCategory, Name: "Genel", AccountCode: "770"}}
	s, ok := SuggestWith(cats, "okc_receipt", "Örnek", "", &Memory{AccountCode: "770.05", Rule: true}, nil, nil)
	if !ok || s.Source != SourceRule || s.AccountCode != "770.05" || !s.Confidence.Equal(confRule) {
		t.Fatalf("suggestion %+v", s)
	}
	s, _ = SuggestWith(cats, "okc_receipt", "Örnek", "", &Memory{AccountCode: "770.05"}, nil, nil)
	if s.Source != SourceVendorMemory {
		t.Fatalf("memory %+v", s)
	}
}
