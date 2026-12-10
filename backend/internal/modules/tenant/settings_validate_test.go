package tenant

import "testing"

func TestValidateSettings(t *testing.T) {
	cases := []struct {
		raw string
		ok  bool
	}{
		{`{"z_reports_auto_request": true}`, true},
		{`{"expenses_auto_request": false, "other": "x"}`, true},
		{`{"purchase_invoices_auto_request": true, "bank_statement_auto_request": false}`, true},
		{`{"unknown_key": 5}`, true},
		{`{"z_reports_auto_request": "true"}`, false},
		{`{"expenses_auto_request": 1}`, false},
		{`{"purchase_invoices_auto_request": "on"}`, false},
		{`{"bank_statement_auto_request": {}}`, false},
		{`[1]`, false},
		{`{"fuel_vendor_keywords": ["kuzey enerji", "Örnek Akaryakıt"], "fuel_vendor_tax_ids": ["1234567890", "12345678901"]}`, true},
		{`{"fuel_vendor_keywords": []}`, true},
		{`{"fuel_vendor_keywords": "petrol"}`, false},
		{`{"fuel_vendor_keywords": ["  -- "]}`, false},
		{`{"fuel_vendor_tax_ids": ["12345"]}`, false},
		{`{"fuel_vendor_tax_ids": [1234567890]}`, false},
	}
	for _, c := range cases {
		if err := validateSettings([]byte(c.raw)); (err == nil) != c.ok {
			t.Errorf("%s: err %v, want ok=%v", c.raw, err, c.ok)
		}
	}
}
