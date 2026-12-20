// Package client is a JSON-RPC 2.0 client for the JetKVM HTTP API (POST /api/rpc).
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Error codes the JetKVM API returns. See API.md in github.com/jetkvm/kvm.
const (
	CodeParseError     = -32700
	CodeInvalidParams  = -32602
	CodeMethodNotFound = -32601
	CodeInternal       = -32603
	CodeUnauthorized   = -32001
	CodeForbidden      = -32002
	CodeAPIAccessOff   = -32004
	CodePersonActive   = -32005
)

// RPCError is a JSON-RPC error object returned by the device.
type RPCError struct {
	HTTPStatus int             `json:"-"`
	Code       int             `json:"code"`
	Message    string          `json:"message"`
	Data       json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	msg := fmt.Sprintf("jetkvm: rpc error %d: %s", e.Code, e.Message)
	if len(e.Data) > 0 && string(e.Data) != "null" {
		msg += ": " + string(e.Data)
	}
	switch e.Code {
	case CodeUnauthorized:
		msg += " (check api_token: it may be revoked or expired)"
	case CodeForbidden:
		msg += " (the token's role does not allow this method; settings need an Admin token)"
	case CodeAPIAccessOff:
		msg += " (turn on Settings > Agents and API > Allow agents and API access)"
	}
	return msg
}

// Client calls JSON-RPC methods on one JetKVM.
type Client struct {
	endpoint string
	token    string
	http     *http.Client
	nextID   atomic.Int64
	// mu serializes calls. Terraform applies resources in parallel, and
	// settings writes on the device rewrite one shared config file.
	mu sync.Mutex
}

// New returns a client for host, which may be "10.0.0.5" or "http://10.0.0.5".
func New(host, token string) *Client {
	host = strings.TrimRight(host, "/")
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	return &Client{
		endpoint: host + "/api/rpc",
		token:    token,
		http:     &http.Client{Timeout: 30 * time.Second},
	}
}

type request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type response struct {
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
	Hint   string          `json:"hint"`
}

// Call invokes method with named params (a map or struct, or nil) and decodes
// the result into out (a pointer, or nil to discard it).
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	body, err := json.Marshal(request{JSONRPC: "2.0", ID: c.nextID.Add(1), Method: method, Params: params})
	if err != nil {
		return fmt.Errorf("jetkvm: encoding %s request: %w", method, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("jetkvm: calling %s: %w", method, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("jetkvm: reading %s response: %w", method, err)
	}

	var r response
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("jetkvm: %s: HTTP %d, response is not JSON: %.200s", method, resp.StatusCode, raw)
	}

	if len(r.Error) > 0 && string(r.Error) != "null" {
		// HTTP 421 returns {"error":"Unknown host","hint":"..."}, not a JSON-RPC error object.
		var msg string
		if json.Unmarshal(r.Error, &msg) == nil {
			return fmt.Errorf("jetkvm: %s: HTTP %d: %s. %s", method, resp.StatusCode, msg, r.Hint)
		}
		rpcErr := &RPCError{HTTPStatus: resp.StatusCode}
		if err := json.Unmarshal(r.Error, rpcErr); err != nil {
			return fmt.Errorf("jetkvm: %s: HTTP %d: %.200s", method, resp.StatusCode, r.Error)
		}
		return rpcErr
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jetkvm: %s: unexpected HTTP %d", method, resp.StatusCode)
	}

	if out == nil || len(r.Result) == 0 {
		return nil
	}
	if err := json.Unmarshal(r.Result, out); err != nil {
		return fmt.Errorf("jetkvm: decoding %s result: %w", method, err)
	}
	return nil
}
