package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/events"
)

// Sender posts events to a webhook and Telegram. Both are optional.
// A failed delivery is logged and does not stop discovery.
type Sender struct {
	WebhookURL    string
	TelegramToken string
	TelegramChat  string
	TelegramURL   string
	Client        *http.Client
	Log           *slog.Logger
}

// Enabled reports whether any destination is configured.
func (s Sender) Enabled() bool {
	return strings.TrimSpace(s.WebhookURL) != "" || (strings.TrimSpace(s.TelegramToken) != "" && strings.TrimSpace(s.TelegramChat) != "")
}

// Run reads events until ctx is cancelled or the channel closes.
func (s Sender) Run(ctx context.Context, ch <-chan events.Event) {
	if !s.Enabled() || ch == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-ch:
			if !ok {
				return
			}
			s.deliver(ctx, event)
		}
	}
}

func (s Sender) deliver(ctx context.Context, event events.Event) {
	if url := strings.TrimSpace(s.WebhookURL); url != "" {
		body, err := json.Marshal(payloadFrom(event))
		if err != nil {
			s.logger().Warn("notify webhook", "err", err)
		} else if err := s.post(ctx, url, "application/json", body); err != nil {
			s.logger().Warn("notify webhook", "err", err)
		}
	}
	token := strings.TrimSpace(s.TelegramToken)
	chat := strings.TrimSpace(s.TelegramChat)
	if token == "" || chat == "" {
		return
	}
	form := url.Values{}
	form.Set("chat_id", chat)
	form.Set("text", textFrom(event))
	endpoint := s.TelegramURL
	if endpoint == "" {
		endpoint = "https://api.telegram.org/bot" + token + "/sendMessage"
	}
	if err := s.post(ctx, endpoint, "application/x-www-form-urlencoded", []byte(form.Encode())); err != nil {
		s.logger().Warn("notify telegram", "err", err)
	}
}

func (s Sender) post(ctx context.Context, endpoint, contentType string, body []byte) error {
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(call, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("status %s", resp.Status)
	}
	return nil
}

func (s Sender) logger() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

type payload struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	DeviceID  string            `json:"device_id,omitempty"`
	Timestamp time.Time         `json:"timestamp"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

func payloadFrom(event events.Event) payload {
	return payload{
		ID: event.ID, Type: event.Type, DeviceID: event.DeviceID,
		Timestamp: event.Timestamp, Metadata: event.Metadata,
	}
}

func textFrom(event events.Event) string {
	text := event.Type
	if event.DeviceID != "" {
		text += "\n" + event.DeviceID
	}
	return text
}
