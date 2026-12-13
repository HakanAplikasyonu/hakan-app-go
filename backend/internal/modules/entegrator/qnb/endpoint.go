package qnb

import (
	"net"
	"net/url"
	"strings"

	"github.com/furkanmeclis/go-ubltr/provider"
)

// CodeEndpointInvalid: a service address entered in the connection form is
// not an https address on a QNB eFinans host.
const CodeEndpointInvalid = "ENDPOINT_INVALID"

// endpointDomains are the QNB eFinans service domains. The live addresses
// are typed in by the office (connection form), so they are held to these
// domains: the server never calls an arbitrary address on a user's behalf
// (no request forgery towards internal hosts or cloud metadata).
var endpointDomains = []string{"efinans.com.tr", "qnbefinans.com", "cs.com.tr"}

// ValidEndpoint reports whether raw is an acceptable QNB eFinans service
// address: https, no user info, a host name (not an IP literal) on one of
// the QNB eFinans domains, on the default or the 8443 port.
func ValidEndpoint(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \\\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || net.ParseIP(host) != nil {
		return false
	}
	if p := u.Port(); p != "" && p != "443" && p != "8443" {
		return false
	}
	for _, d := range endpointDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// checkEndpoint is the error of a non-empty address ValidEndpoint refuses.
func checkEndpoint(op, raw string) error {
	if strings.TrimSpace(raw) == "" || ValidEndpoint(raw) {
		return nil
	}
	return perr(provider.KindInvalidRequest, op, CodeEndpointInvalid, "QNB eFinans servis adresi geçersiz: yalnız QNB eFinans'ın https adresleri kabul edilir")
}
