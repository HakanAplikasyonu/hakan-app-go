package methods

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/tur"
)

// RegisterGuide "Neler yapabiliyorum?" sayfasının yöntemlerini bağlar (#1036):
// senaryo kartları, gösteriyi başlatma, duraklatma, adım adım ilerletme,
// durdurma ve gerçek işin onayı. Olaylar: "guide" (durum), "guide.step" (adım).
func RegisterGuide(s *rpc.Server, t *tur.Tur) {
	t.Emit = func(d tur.Durum) { _ = s.Emit("guide", d) }
	t.EmitStep = func(ev helper.StepEvent) { _ = s.Emit("guide.step", ev) }
	durum := func(err error) (any, error) {
		if err != nil {
			return nil, guideErr(err)
		}
		return t.Durum(), nil
	}
	s.Handle("guide.list", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Lang string `json:"lang"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		kartlar, ekranlar := t.Kartlar(p.Lang)
		return map[string]any{"scenarios": kartlar, "screens": ekranlar}, nil
	})
	s.Handle("guide.start", func(_ context.Context, params json.RawMessage) (any, error) {
		var p tur.Istek
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return durum(t.Baslat(p))
	})
	s.Handle("guide.status", func(_ context.Context, params json.RawMessage) (any, error) {
		return map[string]any{"status": t.Durum(), "steps": t.Adimlar(0)}, nil
	})
	s.Handle("guide.pause", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			On bool `json:"on"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return durum(t.Duraklat(p.On))
	})
	s.Handle("guide.next", func(context.Context, json.RawMessage) (any, error) { return durum(t.Sonraki()) })
	s.Handle("guide.stop", func(context.Context, json.RawMessage) (any, error) { return durum(t.Durdur()) })
	s.Handle("guide.speed", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Speed string `json:"speed"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return durum(t.Hiz(p.Speed))
	})
	s.Handle("guide.approve", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Yes bool `json:"yes"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return durum(t.Onay(p.Yes))
	})
	s.Handle("guide.close", func(context.Context, json.RawMessage) (any, error) {
		t.PencereyiKapat()
		return t.Durum(), nil
	})
}

func guideErr(err error) error {
	for _, c := range []struct {
		err  error
		code string
	}{
		{tur.ErrSuruyor, "GUIDE_BUSY"},
		{tur.ErrBilinmez, "GUIDE_UNKNOWN"},
		{tur.ErrBitti, "GUIDE_ENDED"},
		{tur.ErrLucaYok, "GUIDE_NO_SESSION"},
		{tur.ErrHaritaYok, "GUIDE_NO_MAP"},
		{tur.ErrOnayYok, "GUIDE_NO_REVIEW"},
	} {
		if errors.Is(err, c.err) {
			return rpc.Errorf(c.code, "%v", c.err)
		}
	}
	return helperErr(err)
}
