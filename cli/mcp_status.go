package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"time"
)

// ha_status tells how a change started with ha_apply stands, for a card
// that follows it (docs/work/mcp-apps.md, "ha_status contract"): from the
// running job, or the last finished attempt kept for planTTL. Read-only:
// it never starts, repeats, or confirms anything, and never takes a job's
// result away from ha_apply.
var mcpStatusTool = mcpTool{name: "ha_status", title: "Check a change", readOnly: true, idempotent: true,
	description: "Read-only: tells how a change you started with ha_apply stands (still waiting, still running, or its result). It never starts, repeats, or confirms anything.",
	schema:      object([]string{"plan_id"}, map[string]any{"plan_id": prop("string", "The plan id from ha_plan, ha_call, or ha_apply")})}

// statusWait: how long a chat app's ha_status waits for the next change of
// a running job. A variable so tests can shrink it.
var statusWait = 20 * time.Second

// jobScope: what a job changes, for the access check of ha_status: the
// plan's kind and, for a call, its service and targets.
type jobScope struct {
	kind, service string
	targets       []string
}

func scopeOf(plan storedPlan) jobScope {
	return jobScope{plan.Kind, plan.Action.Service, plan.Action.EntityIDs}
}

// keptAttempt: what ha_status shows of a finished attempt after ha_apply
// handed its result out: the status envelope's own fields, and its scope.
type keptAttempt struct {
	ended  time.Time
	scope  jobScope
	fields map[string]any
}

// keepAttemptIn stores job's display copy under key in kept once ha_apply
// handed its result out, and drops copies past planTTL.
func keepAttemptIn(kept map[string]keptAttempt, key string, job *chatJob) map[string]keptAttempt {
	for old, k := range kept {
		if time.Since(k.ended) > planTTL {
			delete(kept, old)
		}
	}
	if c, ok := keepAttempt(job); ok {
		if kept == nil {
			kept = map[string]keptAttempt{}
		}
		kept[key] = c
	}
	return kept
}

// keepAttempt: the display copy of a finished job's result, or false for
// what a person can correct and retry (a code, BUSY, a snapshot failure):
// ha_apply runs that plan again as today.
func keepAttempt(job *chatJob) (keptAttempt, bool) {
	fields := finishedFields(job.result, job.lang)
	env, _ := job.result["structuredContent"].(map[string]any)
	errInfo, _ := env["error"].(map[string]any)
	switch code, _ := errInfo["code"].(string); {
	case fields == nil, code == "CODE_REQUIRED", code == "CODE_MISMATCH", code == "BUSY", code == "SNAPSHOT_FAILED":
		return keptAttempt{}, false
	}
	if job.goal != "" {
		fields["goal"] = job.goal
	}
	return keptAttempt{job.ended, job.scope, fields}, true
}

// finishedFields: a finished apply result as ha_status shows it: finished
// with its outcome, or changed for a drift; nil when it isn't finished.
func finishedFields(result map[string]any, lang string) map[string]any {
	env, _ := result["structuredContent"].(map[string]any)
	if env["status"] == "drift" {
		return map[string]any{"status": "changed", "say": confirmT(lang, "say.changed"), "lang": lang}
	}
	outcome, _ := env["outcome"].(map[string]any)
	if outcome == nil {
		return nil
	}
	return map[string]any{"status": "finished", "outcome": outcome, "say": outcome["line"], "lang": lang}
}

// waitFields: how a job's open ask stands, for ha_apply's waiting answer
// and ha_status; nil when nothing waits for a phone.
func waitFields(job *chatJob) map[string]any {
	switch {
	case job.phone && !job.tapped.Load():
		sent := job.sent.Load()
		fields := map[string]any{"waiting_on": "own_phone", "ask_sent": sent}
		if ends := job.askEnds.Load(); sent && ends != 0 {
			fields["ask_ends_at"] = time.Unix(0, ends).UTC().Format(time.RFC3339)
		}
		if tap := job.tap.Load(); sent && tap != nil {
			fields["tap"] = *tap
		}
		return fields
	case job.outside.Load() && !job.tapped.Load():
		sent := job.asking.Load() != 0 || job.sent.Load()
		fields := map[string]any{"waiting_on": "container_phone", "ask_sent": sent}
		if sent {
			fields["tap"] = confirmT(job.lang, "phone.tap.container")
		}
		return fields
	}
	return nil
}

// withWait: a waiting answer with its job's wait fields.
func withWait(result map[string]any, job *chatJob) map[string]any {
	return withEnvelope(result, func(env map[string]any) {
		maps.Copy(env, waitFields(job))
		env["lang"] = job.lang
	})
}

const (
	statusNextWaiting  = "Nothing has run yet. Don't call ha_apply again because of this."
	statusNextApplying = "Still running. Don't call ha_apply again because of this."
	statusNextFinished = "This is the result; tell it to the user if they ask. Never call ha_apply for this plan again because of this."
	statusNextChanged  = "Nothing ran: the home changed since the preview. Make a new plan only if the user still wants this."
	statusNextUnknown  = "HA NOVA can't tell how this change stands. Never say it failed or worked; the user can check in Home Assistant."
)

// callStatus answers ha_status for this user's plan id. Whatever it can't
// vouch for answers unknown, the same way for every plan id.
func (srv *mcpServer) callStatus(args map[string]json.RawMessage) map[string]any {
	id := text(args, "plan_id")
	env := map[string]any{"schema_version": 1, "verb": "status", "plan": map[string]any{"id": id}}
	fields := srv.statusOf(id)
	if fields == nil {
		fields = map[string]any{"status": "unknown", "say": confirmT("en", "app.status_unknown"), "lang": "en"}
	}
	maps.Copy(env, fields)
	env["next_step"] = map[any]string{"waiting": statusNextWaiting, "applying": statusNextApplying, "finished": statusNextFinished,
		"changed": statusNextChanged, "unknown": statusNextUnknown}[env["status"]]
	raw, _ := json.Marshal(env)
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(raw)}}, "structuredContent": env, "isError": false}
}

// statusOf: how this user's plan id stands, from its job or kept attempt,
// as status fields; nil when there is neither, or when the user's access
// no longer covers what it changes. In a chat app a running job is watched
// for its next change, at most statusWait, outside every lock, and read
// again after; this computer's loop answers at once.
func (srv *mcpServer) statusOf(id string) map[string]any {
	job, kept := srv.statusJob(id)
	if job == nil && kept == nil || !srv.statusAllowed(job, kept) {
		return nil
	}
	if job != nil && srv.chat != nil && !jobDone(job) {
		watchJob(job, statusWait)
		if job, kept = srv.statusJob(id); job == nil && kept == nil || !srv.statusAllowed(job, kept) {
			return nil
		}
	}
	if job == nil {
		if time.Since(kept.ended) > planTTL {
			return nil
		}
		return kept.fields
	}
	fields := waitFields(job) // one snapshot: a tap may land while this answers
	switch {
	case jobDone(job):
		c, ok := keepAttempt(job) // a result ha_apply runs again (a code, BUSY) isn't final
		if !ok || time.Since(job.ended) > planTTL {
			return nil
		}
		return c.fields
	case fields != nil:
		fields["status"], fields["say"] = "waiting", sayNotRun(job.lang)
	case srv.chat == nil && job.asking.Load() != 0: // this computer's window, phone, or page asks
		fields = map[string]any{"status": "waiting", "say": sayNotRun(job.lang)}
	case job.phone:
		fields = map[string]any{"status": "applying", "say": confirmT(job.lang, "say.phone_finishing")}
	default:
		fields = map[string]any{"status": "applying", "say": confirmT(job.lang, "say.applying")}
	}
	fields["lang"] = job.lang
	if job.goal != "" {
		fields["goal"] = job.goal
	}
	return fields
}

// statusAllowed: in a chat app, the user's access as ha_apply reads it when
// it hands out a result, and below Manage everything a call's service and
// targets still in Use the home's allowlist.
func (srv *mcpServer) statusAllowed(job *chatJob, kept *keptAttempt) bool {
	if srv.chat == nil {
		return true
	}
	scope := job.scopeOr(kept)
	b, p := srv.chat.bridge, srv.chat
	now, _, _ := b.policy(p.user, false, chatWait(srv.since))
	if now != nil && now.stale {
		now, _, _ = b.policy(p.user, true, chatWait(srv.since))
	}
	if now = now.reread(); now == nil || !now.mayApply(scope.kind) {
		return false
	}
	if now.level >= levelManage || scope.kind != "call" {
		return true
	}
	targets := []verbTarget{}
	for _, id := range scope.targets {
		targets = append(targets, verbTarget{EntityID: id})
	}
	return useTheHome(scope.service, targets)
}

func (job *chatJob) scopeOr(kept *keptAttempt) jobScope {
	if job != nil {
		return job.scope
	}
	return kept.scope
}

// statusJob: a snapshot of this user's job for id, else its kept attempt.
func (srv *mcpServer) statusJob(id string) (*chatJob, *keptAttempt) {
	if srv.chat == nil {
		if job := srv.jobs[id]; job != nil {
			return job, nil
		}
		if kept, ok := srv.kept[id]; ok {
			return nil, &kept
		}
		return nil, nil
	}
	b, key := srv.chat.bridge, chatJobKey(srv.chat.user, id)
	b.mu.Lock()
	defer b.mu.Unlock()
	if job := b.jobs[key]; job != nil {
		return job, nil
	}
	if kept, ok := b.kept[key]; ok {
		return nil, &kept
	}
	return nil, nil
}

func jobDone(job *chatJob) bool {
	select {
	case <-job.done:
		return true
	default:
		return false
	}
}

// watchJob returns once job's state changes (an ask sent, a tap, its end)
// or after d.
func watchJob(job *chatJob, d time.Duration) {
	state := func() string {
		return fmt.Sprint(job.sent.Load(), job.tapped.Load(), job.outside.Load(), job.asking.Load())
	}
	was := state()
	end := time.NewTimer(d)
	defer end.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-job.done:
			return
		case <-end.C:
			return
		case <-tick.C:
			if state() != was {
				return
			}
		}
	}
}
