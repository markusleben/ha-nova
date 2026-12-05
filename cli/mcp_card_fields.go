package main

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Card fields (docs/work/mcp-apps.md, "Server changes"): ha_plan's,
// ha_apply's, and ha_status's results also carry what a card shows next to
// the assistant's text: the plan's language and goal, how a phone ask
// stands, and how a finished attempt ended. They describe; nothing reads
// them back, and no check depends on them.

// attempt: what an apply job knows about its ask, for the outcome's line.
type attempt struct{ chat, phone, container, tapped bool }

// cardOutcome: how a finished ha_apply attempt ended, in lang: kind, title,
// and line (the spec's outcome mapping). nil while it isn't finished, and
// for a drift, which closes a card on its own.
func cardOutcome(env map[string]any, isError bool, lang string, a attempt) map[string]any {
	status, _ := env["status"].(string)
	errInfo, _ := env["error"].(map[string]any)
	code, _ := errInfo["code"].(string)
	message, _ := errInfo["message"].(string)
	o := func(kind, title, line string) map[string]any {
		return map[string]any{"kind": kind, "title": title, "line": line}
	}
	switch {
	case slices.Contains([]string{"waiting_for_phone", "waiting_for_approval", "applying", "needs_confirmation", "drift"}, status):
		return nil
	case isError && batchVerified(env) > 0: // a batch that stopped part way: its line says which went through
		say, _ := env["say"].(string)
		return o("partly", confirmT(lang, "batch.phone.partly_title"), say)
	case env["outcome_unknown"] == true || slices.Contains([]string{"OUTCOME_UNKNOWN", "PLAN_CLAIMED", "PLAN_NOT_FOUND"}, code):
		return o("unclear", confirmT(lang, "outcome.unclear"), confirmT(lang, "outcome.line.unclear"))
	case !isError && status == "verified":
		return o("done", confirmT(lang, "outcome.done"), confirmT(lang, "outcome.line.done"))
	case !isError && status == "no_change":
		return o("already_done", confirmT(lang, "outcome.already_done"), confirmT(lang, "outcome.line.already_done"))
	case !isError:
		return o("sent", confirmT(lang, "outcome.sent"), confirmT(lang, "outcome.line.sent"))
	case status == "unverified":
		return o("check", confirmT(lang, "outcome.check"), confirmT(lang, "outcome.line.check"))
	case status == "failed":
		return o("check", confirmT(lang, "outcome.failed"), confirmT(lang, "outcome.line.failed"))
	}
	notDone := func(line string) map[string]any { return o("not_done", confirmT(lang, "outcome.not_done"), line) }
	switch {
	case code == "BUSY":
		return notDone(confirmT(lang, "say.busy"))
	case code == "CONFIRM_PENDING":
		return notDone(confirmT(lang, "outcome.line.pending"))
	case code == "CODE_MISMATCH" && a.chat: // a form or window asks again on its own
		return notDone(confirmT(lang, "outcome.line.code_mismatch"))
	case code == "PLAN_INVALIDATED":
		return notDone(confirmT(lang, "outcome.line.code_spent"))
	case code == "CONFIRM_DECLINED" && a.container:
		return notDone(confirmT(lang, "outcome.line.declined_container"))
	case code == "CONFIRM_DECLINED" && a.phone: // a window or form's no: nothing_changed below
		return notDone(confirmT(lang, "outcome.line.declined"))
	case code == "CONFIRM_CANCELLED":
		return notDone(confirmT(lang, "outcome.line.no_answer"))
	case slices.Contains([]string{"refused", "declined", "cancelled"}, status), strings.Contains(message, "nothing was sent"):
		return notDone(confirmT(lang, "outcome.line.nothing_changed"))
	}
	return o("unclear", confirmT(lang, "outcome.unclear"), confirmT(lang, "outcome.line.unclear"))
}

// batchVerified: how many of a batch's changes were checked in Home Assistant.
func batchVerified(env map[string]any) float64 {
	result, _ := env["result"].(map[string]any)
	counts, _ := result["counts"].(map[string]any)
	n, _ := counts["verified"].(float64)
	return n
}

// withEnvelope: a copy of result whose envelope edit changed, its text
// rendered as before (the plain answer, or the bare envelope); a result
// without an envelope comes back as is. Copies only: a job's result is
// shared.
func withEnvelope(result map[string]any, edit func(env map[string]any)) map[string]any {
	content, _ := result["content"].([]map[string]any)
	envelope, _ := result["structuredContent"].(map[string]any)
	if envelope == nil || len(content) == 0 {
		return result
	}
	raw, _ := json.Marshal(envelope)
	plain, bare := content[0]["text"] == string(ruleFirst(envelope)), content[0]["text"] == string(raw)
	out, envelope := maps.Clone(result), maps.Clone(envelope)
	edit(envelope)
	out["structuredContent"] = envelope
	if plain || bare {
		if raw, _ = json.Marshal(envelope); plain {
			raw = ruleFirst(envelope)
		}
		content = slices.Clone(content)
		content[0] = maps.Clone(content[0])
		content[0]["text"] = string(raw)
		out["content"] = content
	}
	return out
}

// withOutcome: result with its outcome, unless it has one or isn't finished.
func withOutcome(result map[string]any, lang string, a attempt) map[string]any {
	env, _ := result["structuredContent"].(map[string]any)
	if env == nil || env["outcome"] != nil {
		return result
	}
	isError, _ := result["isError"].(bool)
	outcome := cardOutcome(env, isError, lang, a)
	if outcome == nil {
		return result
	}
	return withEnvelope(result, func(env map[string]any) { env["outcome"] = outcome })
}

// withUnclear: result with the unclear outcome, for an answer about a change
// that may have run though its code alone says nothing ran.
func withUnclear(lang string, result map[string]any) map[string]any {
	return withEnvelope(result, func(env map[string]any) {
		env["outcome"] = map[string]any{"kind": "unclear", "title": confirmT(lang, "outcome.unclear"), "line": confirmT(lang, "outcome.line.unclear")}
	})
}

// planGoals: each plan's goal and language as its result said them, per
// user (chatJobKey; "" on this computer), for the apply and status results
// of the same plan. In memory only, for planTTL: a restart forgets them,
// and a card then shows no goal.
var planGoals = struct {
	sync.Mutex
	m map[string]planGoal
}{m: map[string]planGoal{}}

type planGoal struct {
	goal, lang string
	at         time.Time
}

const planGoalsMax = 4096

func rememberGoal(key, goal, lang string) {
	planGoals.Lock()
	defer planGoals.Unlock()
	for k, g := range planGoals.m {
		if time.Since(g.at) > planTTL || len(planGoals.m) >= planGoalsMax {
			delete(planGoals.m, k)
		}
	}
	planGoals.m[key] = planGoal{goal, lang, time.Now()}
}

func recallGoal(key string) planGoal {
	planGoals.Lock()
	defer planGoals.Unlock()
	if g := planGoals.m[key]; time.Since(g.at) <= planTTL {
		return g
	}
	return planGoal{}
}

// cardUser: the user a plan belongs to here (a chat app's), "" on this computer.
func (srv *mcpServer) cardUser() string {
	if srv.chat == nil {
		return ""
	}
	return srv.chat.user
}

// cardFields adds the card fields to a tool result: a plan's goal is
// remembered; ha_apply's result gets the plan's language and goal and, once
// finished, its outcome (a job's own outcome, which knows its ask, wins).
func (srv *mcpServer) cardFields(name string, args map[string]json.RawMessage, result map[string]any) map[string]any {
	env, _ := result["structuredContent"].(map[string]any)
	if env == nil {
		return result
	}
	if plan, _ := env["plan"].(map[string]any); plan != nil {
		id, _ := plan["id"].(string)
		goal, _ := env["goal"].(string)
		lang, _ := env["lang"].(string)
		if planIDPattern.MatchString(id) && goal != "" {
			rememberGoal(chatJobKey(srv.cardUser(), id), goal, lang)
		}
	}
	id := text(args, "plan_id")
	if name != "ha_apply" || !planIDPattern.MatchString(id) {
		return result
	}
	g := recallGoal(chatJobKey(srv.cardUser(), id))
	lang, _ := env["lang"].(string)
	if lang == "" {
		lang = g.lang
	}
	if lang == "" { // a refusal before the plan was used: its file says
		if plan, err := readPlanFile(filepath.Join(planDir(srv.paths), id+".json")); err == nil {
			lang = confirmLanguage(plan.Lang)
		}
	}
	lang = confirmLanguage(lang)
	result = withOutcome(result, lang, attempt{chat: srv.chat != nil})
	return withEnvelope(result, func(env map[string]any) {
		if env["lang"] == nil {
			env["lang"] = lang
		}
		if env["goal"] == nil && g.goal != "" {
			env["goal"] = g.goal
		}
	})
}
