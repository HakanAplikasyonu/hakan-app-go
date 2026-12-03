package methods

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/gateway"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// gatewayClient arayüzün gördüğü istemci; açık anahtar yerine kısa izi gider.
type gatewayClient struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Fingerprint string    `json:"fingerprint"`
	Approved    bool      `json:"approved"`
	CreatedAt   time.Time `json:"created_at"`
}

// RegisterGateway Luca ara katmanının yöntemlerini bağlar. gateway.call ve
// gateway.pair dış istemcinin isteğidir (imzalı); ötekiler kullanıcının kararı.
func RegisterGateway(s *rpc.Server, g *gateway.Server) {
	status := func() any {
		out := []gatewayClient{}
		for _, c := range g.Keys.Clients() {
			out = append(out, gatewayClient{ID: c.ID, Name: c.Name, Fingerprint: c.Fingerprint(), Approved: c.Approved, CreatedAt: c.CreatedAt})
		}
		return map[string]any{"public_key": g.Keys.PublicKey(), "operations": gateway.Operations(), "clients": out}
	}
	s.Handle("gateway.status", func(context.Context, json.RawMessage) (any, error) { return status(), nil })
	s.Handle("gateway.call", func(ctx context.Context, params json.RawMessage) (any, error) { return g.Handle(ctx, params), nil })
	s.Handle("gateway.pair_begin", func(context.Context, json.RawMessage) (any, error) {
		code, until, err := g.Keys.BeginPair()
		if err != nil {
			return nil, gatewayErr(err)
		}
		return map[string]any{"code": code, "expires_at": until}, nil
	})
	s.Handle("gateway.pair", func(_ context.Context, params json.RawMessage) (any, error) {
		var p gateway.PairRequest
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		c, err := g.Keys.Pair(p)
		if err != nil {
			return nil, gatewayErr(err)
		}
		return map[string]any{"client": c.ID, "fingerprint": c.Fingerprint(), "public_key": g.Keys.PublicKey()}, nil
	})
	for name, fn := range map[string]func(string) error{"gateway.client_approve": g.Keys.Approve, "gateway.client_remove": g.Keys.Remove} {
		s.Handle(name, func(_ context.Context, params json.RawMessage) (any, error) {
			var p struct {
				ID string `json:"id"`
			}
			if err := rpc.Decode(params, &p); err != nil {
				return nil, err
			}
			if err := fn(p.ID); err != nil {
				return nil, gatewayErr(err)
			}
			return status(), nil
		})
	}
}

func gatewayErr(err error) error {
	var e *gateway.Error
	if errors.As(err, &e) {
		return rpc.Errorf(e.Code, "%s", e.Error())
	}
	return rpc.Errorf(rpc.CodeInternal, "%v", err)
}
