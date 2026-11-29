package entegrator

import (
	"context"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testfakes"
)

// "Bağlantıyı test et" QNB eFinans'ta (doğrulanmadı): doğru kullanıcı → ok;
// yanlış şifre → auth; yanıt beklenen biçimde değilse sessizce boş liste
// değil unexpected_response; canlı ortamda servis adresi girilmemişse
// endpoint_missing. Katalog ve bağlantı görünümü "doğrulanmadı" der.
func TestQNBConnectionTest(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", ownVKN)
	d.Engagement(t, org, tp)
	svc := NewConnections(d.Pool, nil, nil)
	c, err := svc.Create(ctx, tp, "qnb", "test")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Unverified || c.IntegratorName != "QNB eFinans" {
		t.Fatalf("view: %+v", c)
	}
	good := map[string]string{"username": testfakes.QNBUsername, "password": testfakes.QNBPassword}

	f := &testfakes.QNB{}
	srv := testfakes.Serve(t, f)
	svc.WithTest(srv.Client(), map[string]string{"qnb": srv.URL})
	res, err := svc.Test(ctx, tp, c.UUID, good)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || len(f.Calls) != 1 {
		t.Fatalf("ok: %+v calls=%v", res, f.Calls)
	}

	res, err = svc.Test(ctx, tp, c.UUID, map[string]string{"username": testfakes.QNBUsername, "password": "yanlis"})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Kind != TestAuth {
		t.Fatalf("wrong password: %+v", res)
	}

	f.Odd = true
	res, err = svc.Test(ctx, tp, c.UUID, good)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Kind != TestUnexpected || res.Code != "unknown:"+CodeUnexpectedResponse {
		t.Fatalf("unexpected answer: %+v", res)
	}
}

func TestQNBLiveNeedsEndpoint(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", ownVKN)
	d.Engagement(t, org, tp)
	svc := NewConnections(d.Pool, nil, nil)
	c, err := svc.Create(ctx, tp, "qnb", "production")
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Test(ctx, tp, c.UUID, map[string]string{"username": testfakes.QNBUsername, "password": testfakes.QNBPassword})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Kind != TestEndpointMissing {
		t.Fatalf("live without address: %+v", res)
	}
}
