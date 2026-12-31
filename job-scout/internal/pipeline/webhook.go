package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jobscout/jobscout/internal/config"
)

// NotifyPayload is the JSON body POSTed to the notify webhook.
type NotifyPayload struct {
	Message string   `json:"message"`
	Count   int      `json:"count"`
	URLs    []string `json:"urls"`
}

// WebhookClient POSTs one JSON payload to the notify webhook.
type WebhookClient struct {
	Target   string
	APIToken string
	Client   *http.Client
}

func NewWebhookClient(cfg config.Config) *WebhookClient {
	timeout := time.Duration(cfg.HTTPTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &WebhookClient{
		Target:   cfg.NotifyWebhookTarget(),
		APIToken: cfg.NotifyWebhookToken,
		Client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// PostMessage POSTs {"message","count","urls"} once. Success is any HTTP 2xx.
func (c *WebhookClient) PostMessage(ctx context.Context, payload NotifyPayload) error {
	if c == nil || strings.TrimSpace(c.Target) == "" {
		return fmt.Errorf("webhook delivery is not configured")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIToken)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook HTTP %d", resp.StatusCode)
	}
	return nil
}
