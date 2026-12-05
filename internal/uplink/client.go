// Package uplink is the agent-side client for nethra hub.
//
// Run stays off the discovery path. When the hub cannot be reached the
// client retries on its own and local discovery continues. The oldest unsent
// hub copies are dropped only after they are durable in the local database.
package uplink

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/hub"
	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/storage"
)

const backlogLimit = 256

// Client pushes a copy of the local inventory to nethra hub.
type Client struct {
	URL      string
	Token    string
	AgentID  string
	Name     string
	Version  string
	Cursor   string
	Store    *storage.Store
	Bus      *events.Bus
	Networks func() []string
	Client   *http.Client
}

// Run registers, heartbeats, and pushes until ctx is cancelled.
// A hub outage returns control to the retry loop instead of stopping discovery.
func (c *Client) Run(ctx context.Context) error {
	if c == nil || strings.TrimSpace(c.URL) == "" {
		return nil
	}
	if c.Client == nil {
		c.Client = &http.Client{Timeout: 5 * time.Second}
	}
	c.Cursor = readCursor(c.cursorPath())
	live, cancel := c.Bus.Subscribe(backlogLimit)
	defer cancel()
	pending := make([]events.Event, 0, 32)
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	retry := time.NewTimer(0)
	defer retry.Stop()
	registered := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-live:
			if len(pending) == backlogLimit {
				pending = pending[1:]
			}
			pending = append(pending, event)
		case <-heartbeat.C:
			if registered {
				_ = c.heartbeat(ctx)
			}
		case <-retry.C:
			if !registered {
				if err := c.register(ctx); err != nil {
					retry.Reset(5 * time.Second)
					continue
				}
				registered = true
				caught, err := c.catchUp(ctx)
				if err != nil {
					registered = false
					retry.Reset(5 * time.Second)
					continue
				}
				pending = append(caught, pending...)
			}
			if len(pending) > 0 {
				batch := pending
				if err := c.push(ctx, batch); err != nil {
					registered = false
					retry.Reset(5 * time.Second)
					continue
				}
				pending = nil
			}
			retry.Reset(2 * time.Second)
		}
	}
}

// Announce sends the registration once.
func (c *Client) Announce(ctx context.Context, reg hub.Registration) error {
	if reg.Agent.ID != "" {
		c.AgentID = reg.Agent.ID
	}
	return c.register(ctx)
}

func (c *Client) register(ctx context.Context) error {
	var networks []string
	if c.Networks != nil {
		networks = c.Networks()
	}
	body, _ := json.Marshal(hub.Registration{Agent: hub.Agent{ID: c.AgentID, Name: c.Name, Version: c.Version}, Networks: networks})
	return c.post(ctx, "/api/v1/register", body, nil)
}

func (c *Client) heartbeat(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"agent_id": c.AgentID})
	return c.post(ctx, "/api/v1/heartbeat", body, nil)
}

func (c *Client) catchUp(ctx context.Context) ([]events.Event, error) {
	if c.Store == nil {
		return nil, nil
	}
	stored, err := c.Store.ListEvents(model.EventFilter{AfterID: c.Cursor, Limit: 200})
	if err != nil {
		return nil, err
	}
	devices, err := c.Store.ListDevices(model.DeviceFilter{Limit: 1000})
	if err != nil {
		return nil, err
	}
	if len(stored) == 0 && len(devices) == 0 {
		return nil, nil
	}
	if err := c.pushModels(ctx, devices, stored); err != nil {
		return nil, err
	}
	return nil, nil
}

func (c *Client) push(ctx context.Context, batch []events.Event) error {
	devices, err := c.Store.ListDevices(model.DeviceFilter{Limit: 1000})
	if err != nil {
		return err
	}
	eventsOut := make([]model.Event, 0, len(batch))
	for _, event := range batch {
		eventsOut = append(eventsOut, model.Event{
			ID: event.ID, Type: event.Type, DeviceID: event.DeviceID, Timestamp: event.Timestamp, Metadata: event.Metadata,
		})
	}
	return c.pushModels(ctx, devices, eventsOut)
}

// PushBatch sends one durable copy to the hub.
func (c *Client) PushBatch(ctx context.Context, devices []model.Device, events []model.Event) error {
	return c.pushModels(ctx, devices, events)
}

func (c *Client) pushModels(ctx context.Context, devices []model.Device, batch []model.Event) error {
	body, err := json.Marshal(hub.Push{AgentID: c.AgentID, Cursor: c.Cursor, Events: batch, Devices: devices})
	if err != nil {
		return err
	}
	var ack struct {
		Cursor string `json:"cursor"`
	}
	if err := c.post(ctx, "/api/v1/push", body, &ack); err != nil {
		return err
	}
	if ack.Cursor != "" {
		c.Cursor = ack.Cursor
		_ = os.WriteFile(c.cursorPath(), []byte(c.Cursor), 0o600)
	}
	return nil
}

func (c *Client) post(ctx context.Context, path string, body []byte, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("hub %s: %s", path, bytes.TrimSpace(payload))
	}
	if dest != nil && len(payload) > 0 {
		return json.Unmarshal(payload, dest)
	}
	return nil
}

func (c *Client) cursorPath() string {
	if c.Store == nil {
		return ""
	}
	return c.Store.Path() + ".cursor"
}

func readCursor(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
