package officialportals

import (
	"net/url"
	"strings"
	"testing"
)

// HAKAN opens the official address and nothing else (#957): no account, no
// parameter, no fragment in any link.
func TestLinksCarryOnlyTheAddress(t *testing.T) {
	if len(catalogue) == 0 {
		t.Fatal("no portals")
	}
	for _, p := range catalogue {
		u, err := url.Parse(p.URL)
		if err != nil {
			t.Fatalf("%s: %v", p.Key, err)
		}
		if u.Scheme != "https" || !strings.HasSuffix(u.Host, ".gov.tr") {
			t.Errorf("%s: %s is not an https .gov.tr address", p.Key, p.URL)
		}
		if got := "https://" + u.Host + u.Path; got != p.URL {
			t.Errorf("%s: %s carries more than %s", p.Key, p.URL, got)
		}
	}
}

func TestParseRefusesUnsafeAddresses(t *testing.T) {
	const tmpl = `[{"key":"a","name":"A","url":"%","description":{"tr":"a","en":"a"}}]`
	for _, bad := range []string{
		"http://dijital.gib.gov.tr/",
		"https://example.com/",
		"https://gov.tr.example.com/",
		"https://dijital.gib.gov.tr.example.com/",
		"https://user:pass@dijital.gib.gov.tr/",
		"https://dijital.gib.gov.tr:8443/",
		"https://dijital.gib.gov.tr/?vkn=1",
		"https://dijital.gib.gov.tr/?",
		"https://dijital.gib.gov.tr/#token",
		"",
	} {
		if _, err := parse([]byte(strings.Replace(tmpl, "%", bad, 1))); err == nil {
			t.Errorf("parse accepted %q", bad)
		}
	}
	if _, err := parse([]byte(strings.Replace(tmpl, "%", "https://dijital.gib.gov.tr/a", 1))); err != nil {
		t.Errorf("parse refused a plain address: %v", err)
	}
}

func shown(settings string) string {
	var keys []string
	for _, p := range ForOffice([]byte(settings)) {
		if p.Shown {
			keys = append(keys, p.Key)
		}
	}
	return strings.Join(keys, ",")
}

func TestForOffice(t *testing.T) {
	const defaults = "dijital_vergi_dairesi,earsiv_portal"
	for settings, want := range map[string]string{
		"":                                   defaults,
		"{}":                                 defaults,
		"not json":                           defaults,
		`{"taxpayer_official_portals":null}`: defaults,
		`{"taxpayer_official_portals":"x"}`:  defaults,
		`{"taxpayer_official_portals":[]}`:   "",
		`{"taxpayer_official_portals":["mersis","unknown","earsiv_portal"]}`: "earsiv_portal,mersis",
	} {
		if got := shown(settings); got != want {
			t.Errorf("ForOffice(%s) shows %q, want %q", settings, got, want)
		}
	}
	if n := len(ForOffice(nil)); n != len(catalogue) {
		t.Errorf("ForOffice lists %d of %d portals", n, len(catalogue))
	}
}
