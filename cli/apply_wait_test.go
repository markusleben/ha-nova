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
	defer func(w time.Duration, life bool) { windowWait, askFullLife = w, life }(windowWait, askFullLife)
	for _, tc := range []struct {
		name string
		call *verbCall
		args []string
		want time.Duration
	}{
		{"default", nil, []string{"--plan", "p_0123456789ab"}, cliWindowWait},
		{"wait", nil, []string{"--plan", "p_0123456789ab", "--wait"}, cliCheckBudget + gateAskLife},
		{"mcp keeps its own", &verbCall{}, []string{"--plan", "p_0123456789ab", "--wait"}, cliWindowWait},
		{"ha-nova update's guided install waits like the command line", &verbCall{terminal: true}, []string{"--plan", "p_0123456789ab", "--wait"}, cliCheckBudget + gateAskLife},
	} {
		windowWait, askFullLife = cliWindowWait, false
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

// With --wait the ask's wait counts from when the App opened it: a slow
// preparation or a phone move before it no longer eats into it.
func TestApplyWaitCountsFromWhenTheAskOpened(t *testing.T) {
	defer func(life bool) { askFullLife = life }(askFullLife)
	now := time.Unix(1_800_000_000, 0)
	end := now.Add(time.Minute) // what is left of the command's wait after a move
	opened := gateOpened{ExpiresAt: now.Add(3 * time.Minute).UnixMilli()}
	askFullLife = false
	if got := gateAskEnd(end, opened, now); !got.Equal(end) {
		t.Fatalf("without --wait: %v", got.Sub(now))
	}
	askFullLife = true
	for name, c := range map[string]struct {
		opened gateOpened
		want   time.Duration
	}{
		"the ask's own end":       {opened, 3*time.Minute + 5*time.Second},
		"at most its life":        {gateOpened{ExpiresAt: now.Add(time.Hour).UnixMilli()}, gateAskLife + 5*time.Second},
		"a kept ask names no end": {gateOpened{}, time.Minute},
	} {
		if got := gateAskEnd(end, c.opened, now).Sub(now); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// A next step that reruns apply --wait reads as ha_apply alone in a chat app.
func TestApplyWaitIsLeftOutForChatApps(t *testing.T) {
	got := mcpNext("Run ha-nova apply --plan p_0123456789ab --wait again (it asks them again; "+applyWaitBudget+").", false)
	if got != "Run ha_apply with plan_id p_0123456789ab again (it asks them again)." {
		t.Fatalf("%q", got)
	}
}
