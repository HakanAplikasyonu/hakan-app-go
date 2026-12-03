package methods

import (
	"context"
	"encoding/json"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// RegisterSGK SGK e-Borcu Yoktur yardımcısının yöntemlerini bağlar
// (sözleşme 1.7). Ön yüz yalnızca durumu görür (`helper.sgk_status`).
// e-Bildirge girişlerini kabuk (Rust) OS şifre kasasından okuyup verir;
// `helper.sgk_set_logins`, `helper.sgk_register` ve `helper.sgk_unregister`
// ALLOWED_METHODS'ta yok. Yanıtlar hiçbir giriş değeri içermez.
func RegisterSGK(s *rpc.Server, r *helper.SGKRunner) {
	s.Handle("helper.sgk_status", func(context.Context, json.RawMessage) (any, error) {
		return r.Status(), nil
	})
	s.Handle("helper.sgk_set_logins", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Logins []helper.SGKLogin `json:"logins"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalidParams, "SGK girişleri okunamadı")
		}
		if err := r.Logins.Set(p.Logins); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalidParams, "%v", err)
		}
		r.Kick()
		return r.Status(), nil
	})
	s.Handle("helper.sgk_register", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			EngagementUUID string `json:"engagement_uuid"`
			RegistrySuffix string `json:"sicil_suffix"`
			Label          string `json:"label"`
			Authorized     bool   `json:"authorized"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		if !p.Authorized {
			return nil, rpc.Errorf(rpc.CodeInvalidParams, "“Bu mükellefin SGK işlemleri için yetkiliyim” onayı gerekli")
		}
		w, err := r.RegisterWorkplace(ctx, p.EngagementUUID, p.RegistrySuffix, p.Label, p.Authorized)
		if err != nil {
			return nil, helperErr(err)
		}
		return w, nil
	})
	s.Handle("helper.sgk_unregister", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			WorkplaceUUID string `json:"workplace_uuid"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		if p.WorkplaceUUID == "" {
			return map[string]bool{"revoked": false}, nil
		}
		if err := r.UnregisterWorkplace(ctx, p.WorkplaceUUID); err != nil {
			return nil, helperErr(err)
		}
		return map[string]bool{"revoked": true}, nil
	})
}
