package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
)

// Publisher sends messages to Centrifugo channels.
type Publisher interface {
	Publish(ctx context.Context, channel string, data any) error
}

// CentrifugoClient talks to Centrifugo HTTP API.
type CentrifugoClient struct {
	apiURL     string
	apiKey     string
	httpClient *http.Client
}

// NewCentrifugoClient builds a publisher from config. Returns nil when disabled.
func NewCentrifugoClient(cfg config.CentrifugoConfig) *CentrifugoClient {
	if !cfg.Enabled {
		return nil
	}
	apiURL := strings.TrimRight(cfg.APIURL, "/")
	if apiURL == "" {
		apiURL = "http://127.0.0.1:8000"
	}
	return &CentrifugoClient{
		apiURL: apiURL,
		apiKey: cfg.APIKey,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

type publishRequest struct {
	Method string        `json:"method"`
	Params publishParams `json:"params"`
}

type publishParams struct {
	Channel string `json:"channel"`
	Data    any    `json:"data"`
}

// Publish pushes a JSON payload to a Centrifugo channel.
func (c *CentrifugoClient) Publish(ctx context.Context, channel string, data any) error {
	if c == nil {
		return nil
	}
	if channel == "" {
		return fmt.Errorf("realtime: channel is required")
	}
	body, err := json.Marshal(publishRequest{
		Method: "publish",
		Params: publishParams{Channel: channel, Data: data},
	})
	if err != nil {
		return fmt.Errorf("realtime: marshal publish: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/api", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("realtime: new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "apikey "+c.apiKey)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("realtime: publish request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("realtime: publish status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

type channelsRequest struct {
	Method string         `json:"method"`
	Params channelsParams `json:"params"`
}

type channelsParams struct {
	Pattern string `json:"pattern"`
}

type channelsResponse struct {
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		Channels map[string]json.RawMessage `json:"channels"`
	} `json:"result"`
}

// maxChannelsBody caps the channels answer (about 50 bytes per channel).
const maxChannelsBody = 8 << 20

// ActiveChannels returns the channels matching pattern (e.g. "agent:*") that
// have at least one subscriber now, on any Centrifugo node.
func (c *CentrifugoClient) ActiveChannels(ctx context.Context, pattern string) ([]string, error) {
	if c == nil {
		return nil, fmt.Errorf("realtime: centrifugo is disabled")
	}
	body, err := json.Marshal(channelsRequest{Method: "channels", Params: channelsParams{Pattern: pattern}})
	if err != nil {
		return nil, fmt.Errorf("realtime: marshal channels: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/api", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("realtime: new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "apikey "+c.apiKey)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("realtime: channels request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxChannelsBody+1))
	if err != nil {
		return nil, fmt.Errorf("realtime: channels read: %w", err)
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("realtime: channels status %d", resp.StatusCode)
	}
	if len(raw) > maxChannelsBody {
		return nil, fmt.Errorf("realtime: channels answer is too large")
	}
	var out channelsResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("realtime: channels decode: %w", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("realtime: channels error %d: %s", out.Error.Code, out.Error.Message)
	}
	channels := make([]string, 0, len(out.Result.Channels))
	for name := range out.Result.Channels {
		channels = append(channels, name)
	}
	return channels, nil
}

// NoopPublisher discards publishes (tests / disabled realtime).
type NoopPublisher struct{}

// Publish implements Publisher.
func (NoopPublisher) Publish(context.Context, string, any) error { return nil }

var (
	_ Publisher = (*CentrifugoClient)(nil)
	_ Publisher = NoopPublisher{}
)
