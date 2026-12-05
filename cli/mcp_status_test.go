package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// ha_status and the card fields (mcp_status.go, mcp_card_fields.go).

func shortStatusWait(t *testing.T) {
	old := statusWait
	statusWait = 300 * time.Millisecond
	t.Cleanup(func() { statusWait = old })
}

// Each finished apply maps to one outcome, in the result's language; what
// isn't finished, and a drift, has none.
func TestCardOutcomeMapping(t *testing.T) {
	refused := func(status, code string) map[string]any {
		return map[string]any{"status": status, "error": map[string]any{"code": code}}
	}
	for _, c := range []struct {
		name    string
		env     map[string]any
		isError bool
		a       attempt
		kind    string
		line    string
	}{
		{"verified", map[string]any{"status": "verified"}, false, attempt{}, "done", confirmT("de", "outcome.line.done")},
		{"no change", map[string]any{"status": "no_change"}, false, attempt{}, "already_done", confirmT("de", "outcome.line.already_done")},
		{"accepted", map[string]any{"status": "accepted"}, false, attempt{}, "sent", confirmT("de", "outcome.line.sent")},
		{"unverified", map[string]any{"status": "unverified"}, true, attempt{}, "check", confirmT("de", "outcome.line.check")},
		{"batch partly", map[string]any{"status": "unverified", "say": "2 von 3", "result": map[string]any{"counts": map[string]any{"verified": 2.0}}}, true, attempt{}, "partly", "2 von 3"},
		{"unknown", map[string]any{"status": "unverified", "outcome_unknown": true}, true, attempt{}, "unclear", confirmT("de", "outcome.line.unclear")},
		{"claimed", refused("refused", "PLAN_CLAIMED"), true, attempt{}, "unclear", confirmT("de", "outcome.line.unclear")},
		{"declined", refused("declined", "CONFIRM_DECLINED"), true, attempt{phone: true}, "not_done", confirmT("de", "outcome.line.declined")},
		{"window no", refused("declined", "CONFIRM_DECLINED"), true, attempt{}, "not_done", confirmT("de", "outcome.line.nothing_changed")},
		{"container no", refused("declined", "CONFIRM_DECLINED"), true, attempt{container: true}, "not_done", confirmT("de", "outcome.line.declined_container")},
		{"no answer", refused("cancelled", "CONFIRM_CANCELLED"), true, attempt{phone: true}, "not_done", confirmT("de", "outcome.line.no_answer")},
		{"phone not reached", refused("refused", "CONFIRM_UNAVAILABLE"), true, attempt{chat: true, phone: true}, "not_done", confirmT("de", "outcome.line.nothing_changed")},
		{"access unknown before sending", refused("refused", "ACCESS_UNKNOWN"), true, attempt{chat: true}, "not_done", confirmT("de", "outcome.line.nothing_changed")},
		{"nothing was sent", map[string]any{"status": "error", "error": map[string]any{"code": "GATE_UNAVAILABLE", "message": "the Relay is unreachable; nothing was sent"}}, true, attempt{}, "not_done", confirmT("de", "outcome.line.nothing_changed")},
		{"batch stopped part way", map[string]any{"status": "failed", "say": "1 von 3", "result": map[string]any{"counts": map[string]any{"verified": 1.0}}}, true, attempt{}, "partly", "1 von 3"},
		{"busy", refused("refused", "BUSY"), true, attempt{}, "not_done", confirmT("de", "say.busy")},
		{"pending", refused("refused", "CONFIRM_PENDING"), true, attempt{}, "not_done", confirmT("de", "outcome.line.pending")},
		{"wrong code", refused("refused", "CODE_MISMATCH"), true, attempt{chat: true}, "not_done", confirmT("de", "outcome.line.code_mismatch")},
		{"wrong code in a form", refused("refused", "CODE_MISMATCH"), true, attempt{}, "not_done", confirmT("de", "outcome.line.nothing_changed")},
		{"spent code", refused("refused", "PLAN_INVALIDATED"), true, attempt{}, "not_done", confirmT("de", "outcome.line.code_spent")},
		{"other refusal", refused("refused", "READ_ONLY"), true, attempt{}, "not_done", confirmT("de", "outcome.line.nothing_changed")},
		{"error", refused("error", "RELAY_ERROR"), true, attempt{}, "unclear", confirmT("de", "outcome.line.unclear")},
	} {
		got := cardOutcome(c.env, c.isError, "de", c.a)
		if got == nil || got["kind"] != c.kind || got["line"] != c.line || got["title"] == "" {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	for _, status := range []string{"waiting_for_phone", "applying", "needs_confirmation", "drift"} {
		if got := cardOutcome(map[string]any{"status": status}, false, "en", attempt{}); got != nil {
			t.Errorf("%s: %v", status, got)
		}
	}
}

// A card follows a phone ask with ha_status: the wait as ha_apply shows it,
// then the outcome right after the tap. ha_status never sends another
// notification, never takes the result away from ha_apply, and keeps the
// last attempt after ha_apply handed it out.
func TestServeStatusFollowsThePhone(t *testing.T) {
	shortStatusWait(t)
	s := newServe(t, newFakeHA(), `{"allowed_users":["`+userA+`"]}`)
	p := usePhones(t, "mobile_app_a")
	p.setup.confirmer = userA
	id := phonePlanFor(t, s, userA)
	args := map[string]any{"plan_id": id}
	waiting := s.tool(userA, "ha_apply", args)
	if waiting["status"] != "waiting_for_phone" || waiting["waiting_on"] != "own_phone" || waiting["ask_sent"] != true || waiting["tap"] == nil ||
		waiting["lang"] != "en" || !strings.Contains(waiting["goal"].(string), "unlock") {
		t.Fatalf("waiting: %v", waiting)
	}
	if _, err := time.Parse(time.RFC3339, waiting["ask_ends_at"].(string)); err != nil {
		t.Fatalf("ask_ends_at: %v", waiting)
	}
	status := s.tool(userA, "ha_status", args)
	if status["status"] != "waiting" || status["ask_ends_at"] != waiting["ask_ends_at"] || status["goal"] != waiting["goal"] || status["tap"] != waiting["tap"] ||
		!strings.Contains(status["next_step"].(string), "Don't call ha_apply again") || p.sentCount() != 1 {
		t.Fatalf("status while waiting: %v (notifications %d)", status, p.sentCount())
	}
	ok, _ := p.buttons(t)
	p.events <- tap(ok, userA, "REMOTE")
	waitFor(t, "the outcome", func() bool { status = s.tool(userA, "ha_status", args); return status["status"] == "finished" })
	outcome, _ := status["outcome"].(map[string]any)
	if outcome["kind"] != "done" || status["say"] != confirmT("en", "outcome.line.done") || len(s.posts()) != 1 {
		t.Fatalf("finished: %v", status)
	}
	if env := s.outcome(t, userA, args); env["status"] != "verified" || env["outcome"].(map[string]any)["kind"] != "done" || env["goal"] != waiting["goal"] {
		t.Fatalf("ha_apply after ha_status: %v", env)
	}
	if again := s.tool(userA, "ha_status", args); again["status"] != "finished" || again["outcome"].(map[string]any)["kind"] != "done" {
		t.Fatalf("kept attempt: %v", again)
	}
	if p.sentCount() != 2 || len(s.posts()) != 1 {
		t.Fatalf("notifications %d posts %d", p.sentCount(), len(s.posts()))
	}
}

// A no on the phone is a finished attempt; another user's plan, an unknown
// id, and a job above the user's level now all answer unknown alike, with
// nothing of the plan in it.
func TestServeStatusDeclinedAndUnknown(t *testing.T) {
	shortStatusWait(t)
	s := newServe(t, newFakeHA(), levels([]string{userA, userB}, nil))
	p := usePhones(t, "mobile_app_a")
	p.setup.confirmer = userA
	id := phonePlanFor(t, s, userA)
	args := map[string]any{"plan_id": id}
	if env := s.tool(userA, "ha_apply", args); env["status"] != "waiting_for_phone" {
		t.Fatalf("waiting: %v", env)
	}
	_, no := p.buttons(t)
	p.events <- tap(no, userA, "REMOTE")
	var status map[string]any
	waitFor(t, "the outcome", func() bool { status = s.tool(userA, "ha_status", args); return status["status"] == "finished" })
	if o := status["outcome"].(map[string]any); o["kind"] != "not_done" || o["line"] != confirmT("en", "outcome.line.declined") {
		t.Fatalf("declined: %v", status)
	}
	unknown := s.tool(userA, "ha_status", map[string]any{"plan_id": "p_0000000000ff"})
	if unknown["status"] != "unknown" || unknown["goal"] != nil || unknown["say"] != confirmT("en", "app.status_unknown") {
		t.Fatalf("unknown id: %v", unknown)
	}
	same := func(env map[string]any) bool {
		got, _ := json.Marshal(env)
		return strings.ReplaceAll(string(got), id, "p_0000000000ff") == string(mustJSON(unknown))
	}
	if other := s.tool(userB, "ha_status", args); !same(other) {
		t.Fatalf("another user's plan: %v", other)
	}
	s.settings(levels([]string{userA, userB}, map[string]string{userA: "ask"}))
	if code := s.code(userA, "ha_status", args); code != "CHAT_LEVEL" {
		t.Fatalf("Ask only: %s", code)
	}
	for _, env := range []map[string]any{status, unknown} {
		raw, _ := json.Marshal(env)
		if strings.Contains(string(raw), `"code"`) && !strings.Contains(string(raw), `"error"`) || strings.Contains(string(raw), "before_config") {
			t.Fatalf("display fields only: %s", raw)
		}
	}
}

// What a person corrects and retries isn't kept: a wrong code leaves the
// plan usable, so ha_status knows no attempt.
func TestKeepAttemptSkipsWhatCanBeRetried(t *testing.T) {
	for code, keep := range map[string]bool{"CODE_MISMATCH": false, "CODE_REQUIRED": false, "BUSY": false, "SNAPSHOT_FAILED": false, "CONFIRM_DECLINED": true} {
		env := map[string]any{"status": "refused", "error": map[string]any{"code": code}}
		result := withOutcome(map[string]any{"content": []map[string]any{{"type": "text", "text": string(mustJSON(env))}}, "structuredContent": env, "isError": true}, "en", attempt{phone: true})
		if _, kept := keepAttempt(&chatJob{result: result, lang: "en", ended: time.Now()}); kept != keep {
			t.Errorf("%s: kept %v", code, kept)
		}
	}
}

// On this computer ha_status answers at once and never BUSY while a change
// runs; it keeps the last attempt, and a new attempt drops it.
func TestMCPStatusAnswersBesideARunningApply(t *testing.T) {
	shortApplyWait(t)
	f := batchHome()
	h := newWriteHarness(t, f)
	id := h.writePlan("script", "s1", arrival("light.turn_off"))
	reached, release := holdPost(t, f, "/api/config/script/config/")
	c := startMCP(t, h.paths)
	mcpInit(c)
	apply := map[string]any{"plan_id": id}
	if env := envelopeOf(c.tool("ha_apply", apply)); env["status"] != "applying" {
		t.Fatalf("apply: %v", env)
	}
	<-reached
	start := time.Now()
	if env := envelopeOf(c.tool("ha_status", apply)); env["status"] != "applying" || time.Since(start) > 2*time.Second {
		t.Fatalf("status while it runs: %v", env)
	}
	release()
	var env map[string]any
	waitFor(t, "the outcome", func() bool { env = envelopeOf(c.tool("ha_apply", apply)); return env["status"] != "applying" })
	if env["status"] != "verified" || env["outcome"].(map[string]any)["kind"] != "done" {
		t.Fatalf("outcome: %v", env)
	}
	if env := envelopeOf(c.tool("ha_status", apply)); env["status"] != "finished" || env["outcome"].(map[string]any)["kind"] != "done" {
		t.Fatalf("kept: %v", env)
	}
	if len(h.writes()) != 1 {
		t.Fatalf("writes %v", h.writes())
	}
}

// The ChatGPT refresh hint is never reserved by ha_status, which a card
// calls without the assistant reading the answer.
func TestToolsHintSkipsStatus(t *testing.T) {
	b := &chatBridge{tools: toolsVersionState{Version: "v2"}}
	dir := t.TempDir()
	if b.toolsHintFor(dir, "tools/call:ha_status") != "" || b.toolsHints != nil {
		t.Fatalf("ha_status reserved the hint: %v", b.toolsHints)
	}
	if b.toolsHintFor(dir, "tools/call:ha_find") == "" {
		t.Fatal("ha_find gets no hint")
	}
}
