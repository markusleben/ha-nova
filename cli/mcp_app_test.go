package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// The card file (mcp_app.go): text only through textContent, no csp, the
// same bytes for everyone, every label in every language.
func TestMCPAppCardFile(t *testing.T) {
	html, uri := mcpApp()
	if !regexp.MustCompile(`^ui://ha-nova/view-[0-9a-f]{8}\.html$`).MatchString(uri) {
		t.Fatalf("uri %s", uri)
	}
	for _, banned := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "eval(", "document.write", "new Function", "localStorage", "sessionStorage", "document.cookie", "fetch(", "XMLHttpRequest", "WebSocket", "<link", "src=\"http", "{{"} {
		if strings.Contains(html, banned) {
			t.Errorf("the card holds %q", banned)
		}
	}
	if len(html) > 50<<10 {
		t.Errorf("the card is %d bytes", len(html))
	}
	start := strings.Index(html, `<script id="labels" type="application/json">`)
	end := strings.Index(html[start:], "</script>")
	var labels map[string]map[string]string
	if start < 0 || end < 0 || json.Unmarshal([]byte(html[start+len(`<script id="labels" type="application/json">`):start+end]), &labels) != nil {
		t.Fatal("no labels")
	}
	for lang := range confirmCatalogs {
		if len(labels[lang]) != len(cardLabels("en")) {
			t.Errorf("%s: %d labels", lang, len(labels[lang]))
		}
		for key, text := range labels[lang] {
			counts := strings.HasSuffix(key, "_one") || strings.HasSuffix(key, "_other") || key == "show_all"
			if text == "" || key == "time_left" && !strings.Contains(text, "{time}") || counts != strings.Contains(text, "{count}") {
				t.Errorf("%s %s: %q", lang, key, text)
			}
		}
	}
	if again, _ := mcpApp(); again != html {
		t.Fatal("the card changed between reads")
	}
}

// Only ha_plan and ha_apply link the card; resources/read serves it before the skills,
// with no csp, and nothing for another ui address.
func TestMCPAppLinkAndResource(t *testing.T) {
	_, uri := mcpApp()
	for _, tool := range mcpToolList(runtimePaths{}) {
		meta, _ := tool["_meta"].(map[string]any)
		ui, _ := meta["ui"].(map[string]any)
		if linked := ui["resourceUri"] == uri && meta["ui/resourceUri"] == uri; linked != (tool["name"] == "ha_apply" || tool["name"] == "ha_plan") {
			t.Errorf("%s: _meta %v", tool["name"], meta)
		}
	}
	srv := &mcpServer{}
	got, rpcErr := srv.readResource(json.RawMessage(`{"uri":"`+uri+`"}`), true)
	contents, _ := got["contents"].([]map[string]any)
	if rpcErr != nil || len(contents) != 1 || contents[0]["mimeType"] != mcpAppMIME || contents[0]["_meta"] != nil || !strings.HasPrefix(contents[0]["text"].(string), "<!doctype html>") {
		t.Fatalf("read: %v %v", got, rpcErr)
	}
	if _, rpcErr := srv.readResource(json.RawMessage(`{"uri":"ui://ha-nova/view-00000000.html"}`), true); rpcErr == nil {
		t.Fatal("another ui address answered")
	}
}
