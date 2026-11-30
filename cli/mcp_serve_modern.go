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

// modernRequest: whether a request speaks 2026-07-28 (its header or its
// _meta says so), and why its MCP-Protocol-Version, Mcp-Method, or Mcp-Name
// header disagrees with the body ("" when they agree). Fields are read as
// dispatch reads them. A missing header passes: not every chat app sends
// them; one that is present must match a string in the body. A body
// without a version is left to dispatch, which refuses it.
func modernRequest(h http.Header, body []byte) (bool, string) {
	versions := h.Values("Mcp-Protocol-Version")
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return len(versions) == 1 && versions[0] == mcpModernVersion, "" // the server answers a body it can't read itself
	}
	var params struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	var named map[string]json.RawMessage
	_ = json.Unmarshal(fields["params"], &params)
	_ = json.Unmarshal(fields["params"], &named)
	method, _ := jsonString(fields["method"])
	version, _ := jsonString(params.Meta["io.modelcontextprotocol/protocolVersion"])
	modern := version == mcpModernVersion || len(versions) == 1 && versions[0] == mcpModernVersion
	if _, request := fields["id"]; !request || !modern {
		return modern, ""
	}
	nameKey := "name"
	if method == "resources/read" {
		nameKey = "uri"
	}
	name, _ := jsonString(named[nameKey])
	switch {
	case len(versions) > 1 || len(versions) == 1 && version != "" && versions[0] != version:
		return true, "Header mismatch: MCP-Protocol-Version does not match _meta io.modelcontextprotocol/protocolVersion"
	case !mirrors(h.Values("Mcp-Method"), method, false):
		return true, "Header mismatch: Mcp-Method does not match the request's method"
	case !mirrors(h.Values("Mcp-Name"), name, true):
		return true, "Header mismatch: Mcp-Name does not match the request's name or uri"
	}
	return true, ""
}

// mirrors: no header, or exactly one whose value (base64 decoded where the
// header allows it) equals a non-empty body value.
func mirrors(values []string, body string, encoded bool) bool {
	if len(values) == 0 {
		return true
	}
	value, ok := values[0], len(values) == 1 && body != ""
	if inner, sentinel := strings.CutPrefix(value, "=?base64?"); encoded && sentinel && strings.HasSuffix(inner, "?=") {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(inner, "?="))
		value, ok = string(raw), ok && err == nil
	}
	return ok && value == body
}

// jsonString: raw as a JSON string, false for anything else.
func jsonString(raw json.RawMessage) (string, bool) {
	var s string
	err := json.Unmarshal(raw, &s)
	return s, err == nil && len(raw) > 0 && raw[0] == '"'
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
