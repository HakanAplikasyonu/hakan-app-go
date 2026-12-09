package methods

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/guide"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// RegisterGuide "Neler yapabiliyorum?" sayfasının yöntemlerini bağlar (#1036):
// Luca ekranları ve örnek Luca kartları (guide.list), gösteriyi başlatma, duraklatma, adım adım ilerletme,
// durdurma ve gerçek işin onayı. Olaylar: "guide" (durum), "guide.step" (adım).
func RegisterGuide(s *rpc.Server, t *guide.Guide) {
	t.Emit = func(d guide.Status) { _ = s.Emit("guide", d) }
	t.EmitStep = func(ev helper.StepEvent) { _ = s.Emit("guide.step", ev) }
	status := func(err error) (any, error) {
		if err != nil {
			return nil, guideErr(err)
		}
		return t.Status(), nil
	}
	s.Handle("guide.list", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Lang string `json:"lang"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return map[string]any{"screens": t.Screens(p.Lang), "demos": guide.Demos(p.Lang)}, nil
	})
	s.Handle("guide.start", func(_ context.Context, params json.RawMessage) (any, error) {
		var p guide.Request
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return status(t.Start(p))
	})
	s.Handle("guide.status", func(_ context.Context, params json.RawMessage) (any, error) {
		return map[string]any{"status": t.Status(), "steps": t.Steps(0)}, nil
	})
	s.Handle("guide.pause", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			On bool `json:"on"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return status(t.Pause(p.On))
	})
	s.Handle("guide.next", func(context.Context, json.RawMessage) (any, error) { return status(t.Next()) })
	s.Handle("guide.stop", func(context.Context, json.RawMessage) (any, error) { return status(t.Stop()) })
	s.Handle("guide.speed", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Speed string `json:"speed"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return status(t.SetSpeed(p.Speed))
	})
	s.Handle("guide.approve", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Yes bool `json:"yes"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return status(t.Approve(p.Yes))
	})
	s.Handle("guide.close", func(context.Context, json.RawMessage) (any, error) {
		t.CloseWindow()
		return t.Status(), nil
	})
}

func guideErr(err error) error {
	for _, c := range []struct {
		err  error
		code string
	}{
		{guide.ErrBusy, "GUIDE_BUSY"},
		{guide.ErrUnknown, "GUIDE_UNKNOWN"},
		{guide.ErrEnded, "GUIDE_ENDED"},
		{guide.ErrNoLuca, "GUIDE_NO_SESSION"},
		{guide.ErrNoMap, "GUIDE_NO_MAP"},
		{guide.ErrNoReview, "GUIDE_NO_REVIEW"},
		{guide.ErrNotSample, "GUIDE_NOT_SAMPLE"},
	} {
		if errors.Is(err, c.err) {
			return rpc.Errorf(c.code, "%v", c.err)
		}
	}
	return helperErr(err)
}
