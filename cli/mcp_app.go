package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// The card (docs/work/mcp-apps.md, "The card"): one MCP Apps view that a
// chat app may show next to an ha_apply result. It draws only from the
// tool's result and ha_status, carries its labels in every catalog
// language, and is the same file for everyone: no user, home, or plan data.

//go:embed mcpapp/view.html
var mcpAppSource string

const mcpAppMIME = "text/html;profile=mcp-app"

// mcpApp: the view with its labels, and its address, which changes with
// every new file (hosts cache by address).
var mcpApp = sync.OnceValues(func() (html, uri string) {
	labels := map[string]map[string]string{}
	for lang := range confirmCatalogs {
		labels[lang] = cardLabels(lang)
	}
	raw, err := json.Marshal(labels) // escapes <, >, and &: the JSON can't end its script element
	if err != nil {
		panic(err)
	}
	html = strings.Replace(mcpAppSource, "{{LABELS}}", string(raw), 1)
	sum := sha256.Sum256([]byte(html))
	return html, "ui://ha-nova/view-" + hex.EncodeToString(sum[:4]) + ".html"
})

// cardLabels: the card's own words in lang ({time} stays for the card).
func cardLabels(lang string) map[string]string {
	labels := map[string]string{
		"loading": confirmT(lang, "app.loading"), "badge_phone": confirmT(lang, "app.badge.phone"), "applying": confirmT(lang, "app.applying"),
		"waiting": confirmT(lang, "app.waiting"), "waiting_container": confirmT(lang, "app.waiting_container"),
		"getting_ready": confirmT(lang, "app.getting_ready"), "getting_ready_container": confirmT(lang, "app.getting_ready_container"), "time_left": confirmT(lang, "app.time_left", "time", "{time}"),
		"see_reply": confirmT(lang, "app.see_reply"), "lost": confirmT(lang, "app.lost"), "status_unknown": confirmT(lang, "app.status_unknown"),
		"earlier": confirmT(lang, "app.earlier"), "changed": confirmT(lang, "say.changed"),
		"badge_ok": confirmT(lang, "app.badge.ok"), "badge_code": confirmT(lang, "app.badge.code"), "phone_next": confirmT(lang, "app.phone_next"),
		"show_all": confirmT(lang, "app.show_all", "count", "{count}"), "show_less": confirmT(lang, "app.show_less"),
		"expired": confirmT(lang, "app.expired"), "ask_again": confirmT(lang, "app.ask_again"),
		"msg_ask_again": confirmT(lang, "app.msg.ask_again"), "ask_manual": confirmT(lang, "app.ask_manual"), "chat_note": confirmT(lang, "say.chat_note"),
	}
	plural := func(name, one, other string) { // the card picks the form; {count} stays for it
		labels[name+"_one"], labels[name+"_other"] = strings.Replace(one, "1", "{count}", 1), strings.Replace(other, "2", "{count}", 1)
	}
	plural("valid", confirmT(lang, "app.valid", "count", 1), confirmT(lang, "app.valid", "count", 2))
	plural("code_lead_within", confirmT(lang, "say.code_lead_within", "count", 1), confirmT(lang, "say.code_lead_within", "count", 2))
	return labels
}

// mcpAppTools: the tools whose results the card shows (the noise rule:
// every result is a decision or an outcome someone waits for).
var mcpAppTools = []string{"ha_plan", "ha_apply"}

// withCard links tool to the card when it is one of mcpAppTools.
func withCard(name string, tool map[string]any) map[string]any {
	if slices.Contains(mcpAppTools, name) {
		_, uri := mcpApp()
		tool["_meta"] = map[string]any{"ui": map[string]any{"resourceUri": uri}, "ui/resourceUri": uri}
	}
	return tool
}

// mcpAppResource: the card for resources/read, or nil for another address.
func mcpAppResource(uri string) map[string]any {
	html, own := mcpApp()
	if uri != own {
		return nil
	}
	return map[string]any{"contents": []map[string]any{{"uri": own, "mimeType": mcpAppMIME, "text": html}}}
}
