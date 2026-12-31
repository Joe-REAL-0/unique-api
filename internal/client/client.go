// Package client speaks both the Unique API management and OpenAI wire formats.
package client

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type Error struct {
	Exit       int    `json:"-"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
	Retryable  bool   `json:"retryable"`
}

func (e *Error) Error() string { return e.Message }

type Client struct {
	base, token string
	http        *http.Client
}

func New(base, token string, timeout time.Duration) *Client {
	return &Client{base, token, &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) Request(method, path string, body, out any, headers map[string]string) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	safe := method == http.MethodGet && !strings.Contains(path, "update_balance")
	network := &Error{5, "NETWORK_ERROR", "Request failed or timed out", "Check connectivity and verify the current state before retrying writes", safe}
	res, err := c.http.Do(req)
	if err != nil {
		return network
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return &Error{3, "UNAUTHORIZED", "Authentication or scope denied", "Check UAPI_TOKEN and agent permissions", false}
	case 404:
		return &Error{4, "NOT_FOUND", "Resource or endpoint not found", "Check the resource ID and server version", false}
	case 409, 412, 428:
		return &Error{6, "CONFLICT", "Configuration changed or is missing a version", "Read the latest configuration and review the changes", false}
	case 429:
		return &Error{1, "RATE_LIMITED", "Rate limit exceeded", "Wait before retrying", safe}
	case 400, 422:
		return &Error{2, "INVALID_REQUEST", "Server rejected the input", "Check uapi schema and the selected resource", false}
	}
	const max = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return network
	}
	bad := &Error{1, "INVALID_RESPONSE", "Invalid or oversized server response", "Check the server URL and version", false}
	if len(raw) > max {
		return bad
	}
	var envelope struct {
		Success *bool           `json:"success"`
		Data    json.RawMessage `json:"data"`
		Message string          `json:"message"`
		Error   json.RawMessage `json:"error"`
	}
	decodeErr := json.Unmarshal(raw, &envelope)
	// Never forward arbitrary upstream response text, even on HTTP 200.
	if res.StatusCode < 200 || res.StatusCode >= 300 || (envelope.Success != nil && !*envelope.Success) || (len(envelope.Error) > 0 && string(envelope.Error) != "null") {
		if strings.Contains(envelope.Message, "无权") || strings.Contains(envelope.Message, "Token 无效") || envelope.Message == "无效的令牌" || envelope.Message == "未提供令牌" {
			return &Error{3, "UNAUTHORIZED", "Access denied", "Check the credential", false}
		}
		if res.StatusCode == 503 && bytes.Contains(envelope.Error, []byte("virtual_model_unavailable")) {
			return &Error{1, "VIRTUAL_MODEL_UNAVAILABLE", "No virtual candidate available", "Use uapi virtual inspect NAME", false}
		}
		return &Error{1, "API_ERROR", "Request rejected by the server", "Check configuration and server status", safe && res.StatusCode >= 500}
	}
	if decodeErr != nil || (strings.HasPrefix(path, "/api/") && envelope.Success == nil) {
		return bad
	}
	if out == nil {
		return nil
	}
	data := envelope.Data
	if path == "/v1/chat/completions" {
		data = raw
	}
	if len(data) == 0 || json.Unmarshal(data, out) != nil {
		return bad
	}
	return nil
}
