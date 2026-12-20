package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func server(t *testing.T, status int, body string, check func(*http.Request, map[string]any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if check != nil {
			check(r, req)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCallSendsRequestAndDecodesResult(t *testing.T) {
	srv := server(t, 200, `{"jsonrpc":"2.0","id":1,"result":{"appVersion":"0.5.13"}}`, func(r *http.Request, req map[string]any) {
		if r.URL.Path != "/api/rpc" || r.Method != http.MethodPost {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer jk_test" {
			t.Errorf("Authorization = %q", got)
		}
		if req["jsonrpc"] != "2.0" || req["method"] != "setJigglerState" {
			t.Errorf("request = %v", req)
		}
		if p, _ := req["params"].(map[string]any); p["enabled"] != true {
			t.Errorf("params = %v", req["params"])
		}
	})

	var out struct {
		AppVersion string `json:"appVersion"`
	}
	c := New(srv.URL+"/", "jk_test")
	if err := c.Call(context.Background(), "setJigglerState", map[string]any{"enabled": true}, &out); err != nil {
		t.Fatal(err)
	}
	if out.AppVersion != "0.5.13" {
		t.Errorf("AppVersion = %q", out.AppVersion)
	}
}

func TestCallOmitsNilParams(t *testing.T) {
	srv := server(t, 200, `{"jsonrpc":"2.0","id":1,"result":"abc"}`, func(_ *http.Request, req map[string]any) {
		if _, ok := req["params"]; ok {
			t.Errorf("params sent: %v", req["params"])
		}
	})
	var id string
	if err := New(srv.URL, "t").Call(context.Background(), "getDeviceID", nil, &id); err != nil || id != "abc" {
		t.Fatalf("id=%q err=%v", id, err)
	}
}

func TestCallReturnsRPCError(t *testing.T) {
	srv := server(t, 403, `{"jsonrpc":"2.0","id":1,"error":{"code":-32002,"message":"role"}}`, nil)
	err := New(srv.URL, "t").Call(context.Background(), "setNetworkSettings", nil, nil)
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != CodeForbidden || rpcErr.HTTPStatus != 403 {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(err.Error(), "Admin token") {
		t.Errorf("message lacks hint: %v", err)
	}
}

func TestCallIncludesErrorData(t *testing.T) {
	srv := server(t, 200, `{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"failed","data":"bad netmask"}}`, nil)
	err := New(srv.URL, "t").Call(context.Background(), "x", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "bad netmask") {
		t.Fatalf("err = %v", err)
	}
}

func TestCallUnknownHost(t *testing.T) {
	srv := server(t, 421, `{"error":"Unknown host","hint":"Add the name"}`, nil)
	err := New(srv.URL, "t").Call(context.Background(), "x", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "421") || !strings.Contains(err.Error(), "Add the name") {
		t.Fatalf("err = %v", err)
	}
}

func TestCallNonJSON(t *testing.T) {
	srv := server(t, 502, `<html>bad gateway</html>`, nil)
	if err := New(srv.URL, "t").Call(context.Background(), "x", nil, nil); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewAddsScheme(t *testing.T) {
	if got := New("10.0.0.5", "t").endpoint; got != "http://10.0.0.5/api/rpc" {
		t.Errorf("endpoint = %q", got)
	}
	if got := New("https://kvm.lan/", "t").endpoint; got != "https://kvm.lan/api/rpc" {
		t.Errorf("endpoint = %q", got)
	}
}
