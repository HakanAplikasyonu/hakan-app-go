package methods

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// Denetim O7: kabukta saklanan ret işareti geri yüklenir (yanlış şifre
// uygulama yeniden açılınca da denenmez); Luca'nın reddi kabuğa giriş
// değeri taşımayan bir olayla bildirilir.
func TestHelperLoginRejectedSurvivesRestart(t *testing.T) {
	m, err := helper.DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	h := helper.New(m, helper.Options{}, nil)
	r := helper.NewRunner(h, helper.TaskClient{}, nil, func() string { return "" }, t.TempDir(), nil)
	var out bytes.Buffer
	srv := rpc.NewServer(&out)
	RegisterHelper(srv, r)

	in := strings.NewReader(`{"id":1,"method":"helper.set_login","params":{"user":"ali","password":"Gz-81","rejected":true}}` + "\n")
	if err := srv.Serve(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if li := h.LoginInfo(); !li.Saved || !li.Rejected {
		t.Fatalf("saklanan ret işareti geri yüklenmeli: %+v", li)
	}
	in = strings.NewReader(`{"id":2,"method":"helper.set_login","params":{"user":"ali","password":"Gz-82"}}` + "\n")
	if err := srv.Serve(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if li := h.LoginInfo(); !li.Saved || li.Rejected {
		t.Fatalf("yeniden kaydedince ret kalkmalı: %+v", li)
	}

	out.Reset()
	if h.OnCredsRejected == nil {
		t.Fatal("ret bildirimi bağlanmalı")
	}
	h.OnCredsRejected()
	got := out.String()
	if !strings.Contains(got, `"helper.luca_rejected"`) || strings.Contains(got, "Gz-8") || strings.Contains(got, "ali") {
		t.Fatalf("ret olayı = %q", got)
	}
}

// Adım kaydı ve duraklatma ön yüze açık; tarayıcı kapalıyken ekran denetimi
// hata döner.
func TestHelperStepMethods(t *testing.T) {
	m, err := helper.DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	h := helper.New(m, helper.Options{}, nil)
	r := helper.NewRunner(h, helper.TaskClient{}, nil, func() string { return "" }, t.TempDir(), nil)
	var out bytes.Buffer
	srv := rpc.NewServer(&out)
	RegisterHelper(srv, r)
	in := strings.NewReader(`{"id":1,"method":"helper.steps_pause","params":{"on":true}}` + "\n" +
		`{"id":2,"method":"helper.check_screens"}` + "\n")
	if err := srv.Serve(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !h.StepsPaused() || !strings.Contains(got, `"paused":true`) || !strings.Contains(got, `"error"`) {
		t.Fatalf("yanıt = %q", got)
	}
	h.OnStep(helper.StepEvent{Key: "yukle", State: helper.StepDone})
	if got := out.String(); !strings.Contains(got, `"helper.step"`) {
		t.Fatalf("adım olayı = %q", got)
	}
}
