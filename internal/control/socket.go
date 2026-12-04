package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
)

// Socket serves Querier on a Unix socket. Each connection is one JSON line
// in and one JSON line out.
type Socket struct {
	Path    string
	Querier Querier
}

// Serve listens until ctx is cancelled.
func (s *Socket) Serve(ctx context.Context) error {
	if s == nil || s.Path == "" {
		return errors.New("control socket path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fmt.Errorf("create socket directory: %w", err)
	}
	_ = os.Remove(s.Path)
	ln, err := net.Listen("unix", s.Path)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.Path, err)
	}
	_ = os.Chmod(s.Path, 0o600)
	defer ln.Close()
	defer os.Remove(s.Path)
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go s.handle(conn)
	}
}

func (s *Socket) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReaderSize(conn, 1<<20)
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return
	}
	if len(line) > 1<<20 {
		writeResponse(conn, Response{Error: "request is too large"})
		return
	}
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		writeResponse(conn, Response{Error: "invalid request"})
		return
	}
	writeResponse(conn, dispatch(context.Background(), s.Querier, req))
}

func dispatch(ctx context.Context, q Querier, req Request) Response {
	if q == nil {
		return Response{Error: "query service is unavailable"}
	}
	switch req.Op {
	case "status":
		status, err := q.Status(ctx)
		if err != nil {
			return Response{Error: err.Error()}
		}
		return Response{Status: &status}
	case "devices":
		devices, err := q.Devices(ctx, req.Filter)
		return devicesResponse(devices, err)
	case "device":
		device, err := q.Device(ctx, req.ID)
		return deviceResponse(device, err)
	case "history":
		events, err := q.History(ctx, req.ID, req.Limit, req.Offset)
		return eventsResponse(events, err)
	case "sessions":
		sessions, err := q.Sessions(ctx, req.ID)
		if err != nil {
			return Response{Error: err.Error()}
		}
		return Response{Sessions: sessions}
	case "events":
		events, err := q.Events(ctx, req.Events)
		return eventsResponse(events, err)
	case "interfaces":
		ifaces, err := q.Interfaces(ctx)
		if err != nil {
			return Response{Error: err.Error()}
		}
		return Response{Interfaces: ifaces}
	case "stats":
		stats, err := q.Stats(ctx)
		if err != nil {
			return Response{Error: err.Error()}
		}
		return Response{Stats: &stats}
	case "refresh":
		if err := q.Refresh(ctx); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{}
	case "update":
		device, err := q.Update(ctx, req.ID, req.Patch)
		return deviceResponse(device, err)
	case "delete":
		if err := q.Delete(ctx, req.ID); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{}
	case "merge":
		device, err := q.Merge(ctx, req.ID, req.Into)
		return deviceResponse(device, err)
	default:
		return Response{Error: "unknown operation"}
	}
}

func devicesResponse(devices []model.Device, err error) Response {
	if err != nil {
		return Response{Error: err.Error()}
	}
	if devices == nil {
		devices = []model.Device{}
	}
	return Response{Devices: devices}
}

func deviceResponse(device model.Device, err error) Response {
	if err != nil {
		return Response{Error: err.Error()}
	}
	return Response{Device: &device}
}

func eventsResponse(events []model.Event, err error) Response {
	if err != nil {
		return Response{Error: err.Error()}
	}
	if events == nil {
		events = []model.Event{}
	}
	return Response{Events: events}
}

func writeResponse(conn net.Conn, resp Response) {
	encoded, err := json.Marshal(resp)
	if err != nil {
		return
	}
	_, _ = conn.Write(append(encoded, '\n'))
}

// Call sends one request to a Unix socket.
func Call(path string, req Request) (Response, error) {
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("connect to %s: %w", path, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	encoded, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	if _, err := conn.Write(append(encoded, '\n')); err != nil {
		return Response{}, err
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return Response{}, err
	}
	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}
