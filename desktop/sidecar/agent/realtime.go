package agent

import (
	"context"
	"errors"
	"net/http"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/live"
)

// RealtimeConnection anlık bağlantı için kısa ömürlü belirteç ve adres (#1034).
func (c *Client) RealtimeConnection(ctx context.Context) (token, wsURL string, err error) {
	var out struct {
		Token string `json:"token"`
		WSURL string `json:"ws_url"`
	}
	err = c.do(ctx, http.MethodPost, "/v1/realtime/connection-token", nil, &out, true)
	return out.Token, out.WSURL, realtimeError(err)
}

// RealtimeSubscription bir kanalın abonelik belirteci; yetkiyi sunucu denetler.
func (c *Client) RealtimeSubscription(ctx context.Context, channel string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/realtime/subscription-token", map[string]string{"channel": channel}, &out, true)
	return out.Token, realtimeError(err)
}

func realtimeError(err error) error {
	var ae *APIError
	switch {
	case errors.Is(err, ErrSignedOut):
		return errors.Join(live.ErrDenied, err)
	case !errors.As(err, &ae):
		return err
	case ae.Code == "REALTIME_DISABLED":
		return errors.Join(live.ErrDisabled, err)
	case ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden:
		return errors.Join(live.ErrDenied, err)
	}
	return err
}
