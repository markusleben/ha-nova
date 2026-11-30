package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// ha-nova serve on 2026-07-28 (mcp_serve_modern.go): mirrored headers must
// match the body, and errors carry a 4xx status; legacy answers keep 200.
func TestServeModernHTTPRules(t *testing.T) {
	s := newServe(t, newFakeHA(), `{"allowed_users":["`+userA+`"]}`)
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	modern := func(extra map[string]string) map[string][]string {
		h := s.as(userA)
		h["Mcp-Protocol-Version"] = []string{mcpModernVersion}
		for k, v := range extra {
			h[k] = []string{v}
		}
		return h
	}
	errorOf := func(body string) (code int, id any) {
		var msg struct {
			ID    any       `json:"id"`
			Error *rpcError `json:"error"`
		}
		if json.Unmarshal([]byte(body), &msg) != nil || msg.Error == nil {
			return 0, nil
		}
		return msg.Error.Code, msg.ID
	}
	for _, c := range []struct {
		name    string
		headers map[string]string
		body    string
		status  int
		code    int
	}{
		{"discover, all headers", map[string]string{"Mcp-Method": "server/discover"}, `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + meta + `}}`, http.StatusOK, 0},
		{"tools/list, no Mcp-Method", nil, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{` + meta + `}}`, http.StatusOK, 0},
		{"Mcp-Method mismatch", map[string]string{"Mcp-Method": "tools/call"}, `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{` + meta + `}}`, http.StatusBadRequest, rpcHeaderMismatch},
		{"protocol version mismatch", nil, `{"jsonrpc":"2.0","id":4,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2025-11-25","io.modelcontextprotocol/clientCapabilities":{}}}}`, http.StatusBadRequest, rpcHeaderMismatch},
		{"Mcp-Name mismatch", map[string]string{"Mcp-Method": "prompts/get", "Mcp-Name": "ha-nova-write"}, `{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{"name":"ha-nova-review",` + meta + `}}`, http.StatusBadRequest, rpcHeaderMismatch},
		{"Mcp-Name base64", map[string]string{"Mcp-Method": "resources/read", "Mcp-Name": "=?base64?aGEtbm92YTovL3NraWxscy9ub3BlLm1k?="}, `{"jsonrpc":"2.0","id":6,"method":"resources/read","params":{"uri":"ha-nova://skills/nope.md",` + meta + `}}`, http.StatusBadRequest, rpcInvalidParams},
		{"unknown method", nil, `{"jsonrpc":"2.0","id":7,"method":"tasks/list","params":{` + meta + `}}`, http.StatusNotFound, rpcMethodNotFound},
		{"no _meta", nil, `{"jsonrpc":"2.0","id":8,"method":"tools/list"}`, http.StatusBadRequest, rpcInvalidParams},
	} {
		status, body := s.raw(http.MethodPost, modern(c.headers), c.body)
		if code, _ := errorOf(body); status != c.status || code != c.code {
			t.Fatalf("%s: HTTP %d code %d, want %d %d: %s", c.name, status, code, c.status, c.code, body)
		}
	}
	// An unknown revision: 400 with the versions this bridge speaks, under the request's id.
	h := s.as(userA)
	h["Mcp-Protocol-Version"] = []string{"2099-01-01"}
	status, body := s.raw(http.MethodPost, h, `{"jsonrpc":"2.0","id":"x","method":"server/discover"}`)
	if code, id := errorOf(body); status != http.StatusBadRequest || code != rpcUnsupportedProto || id != "x" || !strings.Contains(body, `"supported":["2026-07-28","2025-11-25"`) {
		t.Fatalf("unknown revision: %d %s", status, body)
	}
	// Legacy era: a JSON-RPC error stays HTTP 200, as before.
	h = s.as(userA)
	h["Mcp-Protocol-Version"] = []string{"2025-06-18"}
	if status, body := s.raw(http.MethodPost, h, `{"jsonrpc":"2.0","id":9,"method":"tasks/list"}`); status != http.StatusOK || !strings.Contains(body, "method not found") {
		t.Fatalf("legacy unknown method: %d %s", status, body)
	}
}
