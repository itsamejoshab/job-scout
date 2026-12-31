package pipeline

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jobscout/jobscout/internal/config"
)

func samplePayload() NotifyPayload {
	return NotifyPayload{
		Message: "there are 1 new jobs ready for review:\nhttps://jobs.example/1",
		Count:   1,
		URLs:    []string{"https://jobs.example/1"},
	}
}

func TestPostMessage_PostsJSONToNotifyWebhookURL(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotCT     string
		gotAuth   string
		gotBody   []byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotCT = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`not-json <html>`))
	}))
	defer srv.Close()

	cfg := config.Config{
		NotifyWebhookURL:   srv.URL + "/api/webhook",
		HTTPTimeoutSeconds: 30,
	}
	client := NewWebhookClient(cfg)
	if client.Client == nil || client.Client.Timeout != 30*time.Second {
		t.Fatalf("webhook HTTP timeout = %v, want 30s from HTTP_TIMEOUT_SECONDS", client.Client.Timeout)
	}
	if client.Target != cfg.NotifyWebhookURL {
		t.Errorf("client target = %q, want NOTIFY_WEBHOOK_URL %q", client.Target, cfg.NotifyWebhookURL)
	}

	payload := samplePayload()
	if err := client.PostMessage(context.Background(), payload); err != nil {
		t.Fatalf("PostMessage 200: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/api/webhook" {
		t.Errorf("path = %q, want /api/webhook", gotPath)
	}
	if gotCT != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotCT)
	}
	if gotAuth != "" {
		t.Errorf("Authorization = %q, want empty when NOTIFY_WEBHOOK_TOKEN is unset", gotAuth)
	}
	var got NotifyPayload
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("body JSON: %v (%q)", err, gotBody)
	}
	if got.Message != payload.Message || got.Count != payload.Count || len(got.URLs) != 1 || got.URLs[0] != payload.URLs[0] {
		t.Errorf("JSON payload = %+v, want %+v", got, payload)
	}
	var raw map[string]any
	if err := json.Unmarshal(gotBody, &raw); err != nil {
		t.Fatalf("raw JSON: %v", err)
	}
	if len(raw) != 3 {
		t.Errorf("JSON object keys = %v, want message, count, and urls", raw)
	}
}

func TestPostMessage_HTTP302IsErrorAndDoesNotFollowTo200(t *testing.T) {
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		if r.URL.Path == "/hook" {
			http.Redirect(w, r, "/ok", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	client := NewWebhookClient(config.Config{
		NotifyWebhookURL:   srv.URL + "/hook",
		HTTPTimeoutSeconds: 5,
	})
	if err := client.PostMessage(context.Background(), samplePayload()); err == nil {
		t.Fatal("HTTP 302 must not count as success even if a follow-up path returns 200")
	}
	for _, p := range hits {
		if p == "/ok" {
			t.Fatalf("POST must not follow redirects, hits=%v", hits)
		}
	}
}

func TestPostMessage_UsesNonDefaultHTTPTimeout(t *testing.T) {
	client := NewWebhookClient(config.Config{
		NotifyWebhookURL:   "http://127.0.0.1:9",
		HTTPTimeoutSeconds: 7,
	})
	if client.Client == nil || client.Client.Timeout != 7*time.Second {
		t.Fatalf("HTTP timeout = %v, want 7s from HTTP_TIMEOUT_SECONDS", client.Client.Timeout)
	}
}

func TestPostMessage_HTTP2xxSucceeds(t *testing.T) {
	t.Parallel()
	cases := []int{http.StatusOK, http.StatusCreated, http.StatusNoContent}
	for _, status := range cases {
		status := status
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			t.Cleanup(srv.Close)
			client := NewWebhookClient(config.Config{
				NotifyWebhookURL:   srv.URL,
				HTTPTimeoutSeconds: 5,
			})
			if err := client.PostMessage(context.Background(), samplePayload()); err != nil {
				t.Fatalf("HTTP %d must count as success: %v", status, err)
			}
		})
	}
}

func TestPostMessage_Non2xxAreErrors(t *testing.T) {
	t.Parallel()
	cases := []int{http.StatusMultipleChoices, http.StatusBadRequest, http.StatusInternalServerError}
	for _, status := range cases {
		status := status
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			t.Cleanup(srv.Close)
			client := NewWebhookClient(config.Config{
				NotifyWebhookURL:   srv.URL,
				HTTPTimeoutSeconds: 5,
			})
			err := client.PostMessage(context.Background(), samplePayload())
			if err == nil {
				t.Fatalf("HTTP %d must not count as success", status)
			}
		})
	}
}

func TestPostMessage_TransportErrorIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	client := NewWebhookClient(config.Config{
		NotifyWebhookURL:   srv.URL,
		HTTPTimeoutSeconds: 5,
	})
	srv.Close()
	if err := client.PostMessage(context.Background(), samplePayload()); err == nil {
		t.Fatal("transport error must fail the POST")
	}
}

func TestPostMessage_EmptyURLIsError(t *testing.T) {
	client := NewWebhookClient(config.Config{})
	err := client.PostMessage(context.Background(), samplePayload())
	if err == nil {
		t.Fatal("empty NOTIFY_WEBHOOK_URL must fail before HTTP")
	}
	if !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("empty webhook error = %v, want not configured", err)
	}
}

func TestPostMessage_BearerFromNotifyWebhookToken(t *testing.T) {
	var (
		gotAuth string
		gotPath string
		gotBody []byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewWebhookClient(config.Config{
		NotifyWebhookURL:   srv.URL + "/api/webhook",
		NotifyWebhookToken: "hook-token",
		HTTPTimeoutSeconds: 5,
	})
	payload := samplePayload()
	if err := client.PostMessage(context.Background(), payload); err != nil {
		t.Fatalf("PostMessage token: %v", err)
	}
	if gotPath != "/api/webhook" {
		t.Errorf("webhook path = %q, want /api/webhook", gotPath)
	}
	if gotAuth != "Bearer hook-token" {
		t.Errorf("Authorization = %q, want Bearer hook-token", gotAuth)
	}
	var got NotifyPayload
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("webhook JSON: %v (%q)", err, gotBody)
	}
	if got.Message != payload.Message || got.Count != payload.Count {
		t.Errorf("webhook JSON = %+v, want %+v", got, payload)
	}
}
