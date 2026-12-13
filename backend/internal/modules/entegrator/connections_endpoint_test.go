package entegrator

import (
	"errors"
	"testing"
)

// A service address typed into the connection form is held to the
// integrator's own hosts before it is stored or called.
func TestBuildCredentialsRefusesForeignEndpoint(t *testing.T) {
	info, ok := integrator("qnb")
	if !ok {
		t.Fatal("qnb not in catalog")
	}
	for _, ep := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"https://127.0.0.1/ws",
		"https://internal-service.local/ws",
		"http://connector.efinans.com.tr/ws",
	} {
		for _, key := range []string{"endpoint", "earchive_endpoint"} {
			_, err := buildCredentials(info, map[string]string{"username": "u", "password": "p", key: ep}, false)
			if !errors.Is(err, ErrBadCredentials) {
				t.Errorf("%s=%q accepted: %v", key, ep, err)
			}
		}
	}
	cr, err := buildCredentials(info, map[string]string{
		"username": "u", "password": "p",
		"endpoint":          "https://connector.efinans.com.tr/connector/ws/connectorService",
		"earchive_endpoint": "https://earsiv.efinans.com.tr/earsiv/ws/EarsivWebService",
	}, false)
	if err != nil || cr.Options["endpoint"] == "" || cr.Options["earchive_endpoint"] == "" {
		t.Fatalf("QNB address refused: %v", err)
	}
}
