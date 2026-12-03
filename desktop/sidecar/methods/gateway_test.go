package methods

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/gateway"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// Tanınmayan istemcinin imzalı isteği bile Luca'ya ulaşmadan döner; yanıt
// imzalıdır. Gizli anahtar hiçbir yanıtta yoktur.
func TestGatewayYontemleri(t *testing.T) {
	keys, err := gateway.LoadKeys(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s := rpc.NewServer(&out)
	RegisterGateway(s, &gateway.Server{Client: &gateway.Client{}, Keys: keys})
	in := strings.NewReader(`{"id":1,"method":"gateway.status"}
{"id":2,"method":"gateway.call","params":{"v":1,"client":"x","op":"companies.list","ts":1,"nonce":"AAAAAAAAAAAAAAAAAAAAAA==","body":"","sig":""}}
{"id":3,"method":"gateway.client_approve","params":{"id":"yok"}}
`)
	if err := s.Serve(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{keys.PublicKey(), `"companies.list"`, `"clients":[]`, gateway.CodeUnknownClient, `"sig":"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s yok: %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "seed") || !json.Valid(bytes.SplitN(out.Bytes(), []byte("\n"), 2)[0]) {
		t.Error(out.String())
	}
}
