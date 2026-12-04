package notify

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/events"
)

func TestSenderPostsWebhookAndContinues(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(body))
		n := len(bodies)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	ch := make(chan events.Event, 2)
	ch <- events.Event{ID: "evt_1", Type: "device.joined", DeviceID: "aa:bb:cc:dd:ee:ff", Timestamp: time.Unix(1_700_000_000, 0).UTC()}
	ch <- events.Event{ID: "evt_2", Type: "device.offline", DeviceID: "aa:bb:cc:dd:ee:ff", Timestamp: time.Unix(1_700_000_100, 0).UTC()}
	close(ch)
	Sender{WebhookURL: server.URL, Client: server.Client()}.Run(t.Context(), ch)
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 || !strings.Contains(bodies[1], "device.offline") {
		t.Fatalf("bodies = %v", bodies)
	}
}

func TestSenderPostsTelegram(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	ch := make(chan events.Event, 1)
	ch <- events.Event{Type: "device.joined", DeviceID: "aa:bb:cc:dd:ee:ff"}
	close(ch)
	Sender{
		TelegramToken: "secret-token",
		TelegramChat:  "42",
		TelegramURL:   server.URL,
		Client:        server.Client(),
	}.Run(t.Context(), ch)
	if !strings.Contains(got, "chat_id=42") || !strings.Contains(got, "device.joined") || strings.Contains(got, "secret-token") {
		t.Fatalf("telegram = %s", got)
	}
}
