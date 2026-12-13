package qnb

import (
	"testing"

	"github.com/furkanmeclis/go-ubltr/provider"
)

func TestValidEndpoint(t *testing.T) {
	ok := []string{
		"https://connector.efinans.com.tr/connector/ws/connectorService",
		"https://earsiv.efinans.com.tr/earsiv/ws/EarsivWebService",
		TestEndpoint,
		EArchiveTestEndpoint,
		"https://ws.qnbefinans.com/x",
	}
	for _, u := range ok {
		if !ValidEndpoint(u) {
			t.Errorf("refused %q", u)
		}
	}
	bad := []string{
		"http://connector.efinans.com.tr/ws",        // not https
		"https://169.254.169.254/latest/meta-data/", // cloud metadata
		"https://127.0.0.1:8443/ws",
		"https://[::1]/ws",
		"https://localhost/ws",
		"https://redis:6379/",
		"https://efinans.com.tr.attacker.example/ws", // suffix trick
		"https://attackerefinans.com.tr/ws",          // no dot boundary
		"https://user:pw@connector.efinans.com.tr/ws",
		"https://connector.efinans.com.tr:6379/ws", // odd port
		"file:///etc/passwd",
		"https://connector.efinans.com.tr\\@evil.example/",
		"//connector.efinans.com.tr/ws",
	}
	for _, u := range bad {
		if ValidEndpoint(u) {
			t.Errorf("accepted %q", u)
		}
	}
}

// A user-entered address outside QNB eFinans never becomes a client: the
// server makes no call to it.
func TestOpenRefusesForeignEndpoint(t *testing.T) {
	for _, opts := range []map[string]string{
		{"endpoint": "http://169.254.169.254/latest/meta-data/"},
		{"endpoint": "https://connector.efinans.com.tr/ws", "earchive_endpoint": "https://10.0.0.5/ws"},
	} {
		_, err := Open(provider.Config{Username: "u", Password: "p", VKN: "1234567890", Options: opts})
		pe, ok := err.(*provider.Error)
		if !ok || pe.Code != CodeEndpointInvalid {
			t.Fatalf("%v: %#v", opts, err)
		}
	}
}
