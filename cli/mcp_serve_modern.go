package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
)

// The 2026-07-28 Streamable HTTP rules for ha-nova serve
// (basic/transports/streamable-http): the headers a client mirrors from the
// body must match it, and an error answer carries a 4xx status, so a strict
// client tells a modern refusal from a legacy server.

const rpcHeaderMismatch = -32020

// headerMismatch: why a 2026-07-28 request's MCP-Protocol-Version, Mcp-Method,
// or Mcp-Name header disagrees with its body; "" when they agree. A missing
// Mcp-Method or Mcp-Name passes: not every chat app sends them.
func headerMismatch(h http.Header, body []byte) string {
	var msg struct {
		Method string `json:"method"`
		Params struct {
			Name string                     `json:"name"`
			URI  string                     `json:"uri"`
			Meta map[string]json.RawMessage `json:"_meta"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &msg) != nil {
		return "" // the server answers a body it can't read itself
	}
	version := ""
	_ = json.Unmarshal(msg.Params.Meta["io.modelcontextprotocol/protocolVersion"], &version)
	name := msg.Params.Name
	if msg.Method == "resources/read" {
		name = msg.Params.URI
	}
	method, named := h.Values("Mcp-Method"), h.Values("Mcp-Name")
	switch {
	case version != "" && version != h.Get("Mcp-Protocol-Version"):
		return "Header mismatch: MCP-Protocol-Version does not match _meta io.modelcontextprotocol/protocolVersion"
	case len(method) > 1 || len(method) == 1 && method[0] != msg.Method:
		return "Header mismatch: Mcp-Method does not match the request's method"
	case len(named) > 1 || len(named) == 1 && headerValue(named[0]) != name:
		return "Header mismatch: Mcp-Name does not match the request's name or uri"
	}
	return ""
}

// headerValue decodes the =?base64?…?= form a client uses for a value that
// isn't plain ASCII.
func headerValue(v string) string {
	inner, ok := strings.CutPrefix(v, "=?base64?")
	if inner, found := strings.CutSuffix(inner, "?="); ok && found {
		if raw, err := base64.StdEncoding.DecodeString(inner); err == nil {
			return string(raw)
		}
		return "\x00" // malformed: matches no body value
	}
	return v
}

// modernStatus: the HTTP status of a 2026-07-28 answer. A JSON-RPC error is
// 404 for an unknown method, 500 for an internal error, else 400.
func modernStatus(answer []byte) int {
	var msg struct {
		Error *rpcError `json:"error"`
	}
	switch {
	case json.Unmarshal(answer, &msg) != nil || msg.Error == nil:
		return http.StatusOK
	case msg.Error.Code == rpcMethodNotFound:
		return http.StatusNotFound
	case msg.Error.Code == rpcInternalError:
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}
