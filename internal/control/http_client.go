package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
)

// CallHTTP performs one query against the daemon HTTP API.
func CallHTTP(base, token string, req Request) (Response, error) {
	base = strings.TrimRight(base, "/")
	method, path, body, err := httpRequest(req)
	if err != nil {
		return Response{}, err
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return Response{}, err
		}
		reader = bytes.NewReader(encoded)
	}
	httpReq, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		return Response{}, err
	}
	if token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Response{}, err
	}
	if resp.StatusCode == http.StatusNoContent {
		return Response{}, nil
	}
	if resp.StatusCode >= 300 {
		var failed struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &failed)
		if failed.Error == "" {
			failed.Error = resp.Status
		}
		return Response{}, fmt.Errorf("%s", failed.Error)
	}
	return decodeHTTP(req.Op, payload)
}

func httpRequest(req Request) (string, string, any, error) {
	switch req.Op {
	case "status":
		return http.MethodGet, "/api/v1/status", nil, nil
	case "devices":
		return http.MethodGet, "/api/v1/devices?" + deviceQuery(req.Filter), nil, nil
	case "device":
		return http.MethodGet, "/api/v1/devices/" + url.PathEscape(req.ID), nil, nil
	case "history":
		return http.MethodGet, "/api/v1/devices/" + url.PathEscape(req.ID) + "/history?" + pageQuery(req.Limit, req.Offset), nil, nil
	case "sessions":
		return http.MethodGet, "/api/v1/devices/" + url.PathEscape(req.ID) + "/sessions", nil, nil
	case "events":
		values := url.Values{}
		if req.Events.Type != "" {
			values.Set("type", req.Events.Type)
		}
		if req.Events.DeviceID != "" {
			values.Set("device_id", req.Events.DeviceID)
		}
		values.Set("limit", strconv.Itoa(req.Events.Limit))
		values.Set("offset", strconv.Itoa(req.Events.Offset))
		return http.MethodGet, "/api/v1/events?" + values.Encode(), nil, nil
	case "interfaces":
		return http.MethodGet, "/api/v1/interfaces", nil, nil
	case "stats":
		return http.MethodGet, "/api/v1/networks/stats", nil, nil
	case "refresh":
		return http.MethodPost, "/api/v1/discovery/refresh", nil, nil
	case "update":
		return http.MethodPatch, "/api/v1/devices/" + url.PathEscape(req.ID), req.Patch, nil
	case "delete":
		return http.MethodDelete, "/api/v1/devices/" + url.PathEscape(req.ID), nil, nil
	case "merge":
		return http.MethodPost, "/api/v1/devices/" + url.PathEscape(req.ID) + "/merge", map[string]string{"into": req.Into}, nil
	default:
		return "", "", nil, fmt.Errorf("unknown operation %q", req.Op)
	}
}

func deviceQuery(filter model.DeviceFilter) string {
	values := url.Values{}
	if filter.Online != nil {
		values.Set("online", strconv.FormatBool(*filter.Online))
	}
	if filter.Type != "" {
		values.Set("type", filter.Type)
	}
	if filter.Vendor != "" {
		values.Set("vendor", filter.Vendor)
	}
	if filter.Hostname != "" {
		values.Set("hostname", filter.Hostname)
	}
	if filter.IP != "" {
		values.Set("ip", filter.IP)
	}
	values.Set("limit", strconv.Itoa(filter.Limit))
	values.Set("offset", strconv.Itoa(filter.Offset))
	return values.Encode()
}

func pageQuery(limit, offset int) string {
	return url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}.Encode()
}

func decodeHTTP(op string, payload []byte) (Response, error) {
	var resp Response
	switch op {
	case "status":
		var status Status
		if err := json.Unmarshal(payload, &status); err != nil {
			return resp, err
		}
		resp.Status = &status
	case "stats":
		var stats model.Stats
		if err := json.Unmarshal(payload, &stats); err != nil {
			return resp, err
		}
		resp.Stats = &stats
	default:
		if err := json.Unmarshal(payload, &resp); err != nil {
			return resp, err
		}
	}
	return resp, nil
}
