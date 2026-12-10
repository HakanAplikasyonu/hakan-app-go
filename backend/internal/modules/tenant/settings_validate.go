package tenant

import (
	"encoding/json"
	"fmt"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks/missingdocs"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
)

// boolSettings are the office settings a scheduled job reads as "true":
// the monthly automatic document requests (#780). They must be sent as
// JSON booleans, so "on" or 1 cannot look saved while the job ignores it.
var boolSettings = append([]string{banking.SettingStatementAutoRequest}, missingdocs.AutoRequestSettings...)

// validateSettings checks the known keys of a settings patch. Unknown keys
// stay free (the settings object is app-defined).
func validateSettings(raw []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("settings must be a JSON object")
	}
	for _, k := range boolSettings {
		v, ok := m[k]
		if !ok {
			continue
		}
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			return fmt.Errorf("settings.%s must be true or false", k)
		}
	}
	// The office's fuel station list (#1167): keywords and VKN / TCKN.
	return receiptposting.ValidateFuelVendorSettings(m)
}
