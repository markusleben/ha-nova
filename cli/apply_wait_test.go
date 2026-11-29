package main

import (
	"strings"
	"testing"
	"time"
)

// apply --wait waits as long as the App's ask stays open (spec
// docs/work/2026-11-29-fewer-asks-0.37-spec.md §4); without it the CLI keeps
// its 90 s, and an MCP or chat call keeps its own wait.
func TestApplyWaitWaitsTheAsksLife(t *testing.T) {
	defer func(w time.Duration) { windowWait = w }(windowWait)
	for _, tc := range []struct {
		name string
		call *verbCall
		args []string
		want time.Duration
	}{
		{"default", nil, []string{"--plan", "p_0123456789ab"}, cliWindowWait},
		{"wait", nil, []string{"--plan", "p_0123456789ab", "--wait"}, cliCheckBudget + gateAskLife},
		{"mcp keeps its own", &verbCall{}, []string{"--plan", "p_0123456789ab", "--wait"}, cliWindowWait},
	} {
		windowWait = cliWindowWait
		if _, _, ok := parseApplyArgs(tc.call, tc.args); !ok || windowWait != tc.want {
			t.Errorf("%s: ok %v, wait %v, want %v", tc.name, ok, windowWait, tc.want)
		}
	}
	if applyFullWait() < gateAskLife+time.Minute {
		t.Fatalf("apply --wait (%v) must cover the ask's whole life (%v) after a check", applyFullWait(), gateAskLife)
	}
	if next := gateWaiting("p_0123456789ab", "en", false, []string{"phone"}).next; !strings.Contains(next, "ha-nova apply --plan p_0123456789ab --wait again") {
		t.Fatalf("a waiting answer must rerun apply with --wait: %s", next)
	}
}
