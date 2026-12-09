package posting

import "testing"

// #39 denetim: the screen gets a code for every proposal, never only the
// stored text.
func TestReasonCodeOf(t *testing.T) {
	for _, c := range []struct {
		source, code string
		market       bool
		want         string
	}{
		{"", "", false, ""},
		{SourceManual, "120.01", false, ReasonManual},
		{SourceAlias, "320.05", false, ReasonAlias},
		{SourceInvoiceMatch, "120.01", false, ReasonInvoiceCari},
		{SourceCounterpartyAccount, "120.01", false, ReasonTaxIDCari},
		{SourceCounterpartyAccount, "120.09", true, ReasonMarketplace},
		{SourceKindDefault, "120", false, ReasonKindPickSub},
		{SourceKindDefault, "770", false, ReasonKindDefault},
		{"future_source", "770", false, ReasonOtherSuggest},
	} {
		if got := ReasonCodeOf(c.source, c.code, c.market); got != c.want {
			t.Errorf("%s/%s/%v: %q, want %q", c.source, c.code, c.market, got, c.want)
		}
	}
}
