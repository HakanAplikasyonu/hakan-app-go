package pushtext

import (
	"strings"
	"testing"
)

// SGK e-Borcu Yoktur bildirimleri kilit ekranında kendi metinleriyle görünür;
// mükellef adı ya da güvenlik kodu taşımaz.
func TestSGKKinds(t *testing.T) {
	for _, kind := range []string{"sgk_captcha", "sgk_done", "sgk_failed", "sgk_offline"} {
		tr, en := For(kind, "tr", map[string]string{"taxpayer_name": "Örnek Ltd"}), For(kind, "en", nil)
		if tr == fallback.tr || en == fallback.en || strings.Contains(tr.Body, "{{") || strings.Contains(tr.Body, "Örnek") {
			t.Errorf("%s: tr=%+v en=%+v", kind, tr, en)
		}
	}
}
