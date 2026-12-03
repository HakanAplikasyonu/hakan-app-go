package gateway

// İşlem kataloğu: dışarıdan yalnız buradaki adlar çağrılabilir. Serbest
// adres, serbest sorgu ya da sayfa kodu çalıştırma yoktur.

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
)

// Kind işlemin türü; istemciye verilen izin buna göredir.
type Kind string

// İşlem türleri. Yazma işlemleri Luca'da deneme şirketinde doğrulanana kadar
// kataloğa girmez: bugün bütün işlemler okumadır.
const (
	Read  Kind = "read"
	Write Kind = "write"
)

// Operation kataloğdaki bir işlem.
type Operation struct {
	Name string `json:"name"`
	Kind Kind   `json:"kind"`

	run func(ctx context.Context, c *Client, params json.RawMessage) (any, error)
}

// op girdisi tipli bir işlem kurar; bilinmeyen alan reddedilir.
func op[T any](name string, fn func(ctx context.Context, c *Client, in T) (any, error)) Operation {
	return Operation{Name: name, Kind: Read, run: func(ctx context.Context, c *Client, raw json.RawMessage) (any, error) {
		var in T
		if len(bytes.TrimSpace(raw)) > 0 {
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if err := d.Decode(&in); err != nil || d.More() {
				return nil, fail(CodeInvalidParams, "")
			}
		}
		return fn(ctx, c, in)
	}}
}

type none struct{}

var catalog = func() map[string]Operation {
	m := map[string]Operation{}
	for _, o := range []Operation{
		op("session.active", func(ctx context.Context, c *Client, _ none) (any, error) { return c.Active(ctx) }),
		op("companies.list", func(ctx context.Context, c *Client, _ none) (any, error) { return items(c.Companies(ctx)) }),
		op("accounts.list", func(ctx context.Context, c *Client, in Target) (any, error) { return items(c.Accounts(ctx, in)) }),
		op("trial_balance.get", func(ctx context.Context, c *Client, in struct {
			Target
			Range
		}) (any, error) {
			return items(c.TrialBalance(ctx, in.Target, in.Range))
		}),
		op("vouchers.list", func(ctx context.Context, c *Client, in struct {
			Target
			VoucherQuery
		}) (any, error) {
			return items(c.Vouchers(ctx, in.Target, in.VoucherQuery))
		}),
		op("vouchers.get", func(ctx context.Context, c *Client, in struct {
			Target
			ID string `json:"id"`
		}) (any, error) {
			return c.Voucher(ctx, in.Target, in.ID)
		}),
	} {
		m[o.Name] = o
	}
	return m
}()

func items[T any](v []T, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if v == nil {
		v = []T{}
	}
	return map[string]any{"items": v}, nil
}

// Operations kataloğun tamamı, ada göre sıralı.
func Operations() []Operation {
	out := make([]Operation, 0, len(catalog))
	for _, o := range catalog {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Run kataloğdaki işlemi çalıştırır (süreç içinden; imza Server'dadır).
func (c *Client) Run(ctx context.Context, name string, params json.RawMessage) (any, error) {
	o, ok := catalog[name]
	if !ok {
		return nil, fail(CodeUnknownOperation, "")
	}
	return o.run(ctx, c, params)
}
