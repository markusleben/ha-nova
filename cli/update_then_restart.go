package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"
)

// --then-restart (docs/work/2026-12-13-updates-one-confirmation-spec.md): an
// update.install of Marketplace/HACS updates plus its follow-up under one
// confirmation. After the install, every target must report the version the
// plan froze, check_config must answer valid, and only then is Home
// Assistant restarted, once. All of it runs here; the Relay's gate sees the
// install and the restart in one ask and grants each once. Neither write
// asks again: a grant that is gone stops the follow-up.

const (
	restartService      = "homeassistant.restart"
	checkConfigPath     = "/api/config/core/check_config"
	thenRestartRefused  = "THEN_RESTART_UNSUPPORTED"
	thenRestartStopped  = "FOLLOW_UP_STOPPED"
	thenRestartNextPlan = "Plan the install without --then-restart, and offer the restart as its own step once every update is installed."
)

// Poll pacing is a variable so tests can shrink it.
var (
	thenRestartPoll   = 3 * time.Second
	thenRestartBudget = 90 * time.Second
)

// restartRequest: the restart exactly as executeThenRestart sends it, for
// the gate's ask (gateFirstRequests).
func restartRequest() gateRequest {
	return coreRequest(http.MethodPost, servicePath(restartService, false), map[string]any{})
}

// thenRestartRefusal: --then-restart only on update.install of named,
// pending, idle Marketplace/HACS updates with nothing else in the call, and
// never from a chat app. Anything that can't be shown is refused (fail closed).
func (e *tierEngine) thenRestartRefusal(env *verbEnvelope, req planCallRequest, targets []verbTarget) error {
	if !req.ThenRestart {
		return nil
	}
	if why := thenRestartWhy(e, req, targets); why != "" {
		env.Tier = tierRefused.String()
		return refusedWith(thenRestartRefused, "refused ("+thenRestartRefused+"): "+why, thenRestartNextPlan)
	}
	return nil
}

// thenRestartPlan: the plan file asks for the follow-up, in its request or
// its action (apply refuses a file where the two disagree).
func thenRestartPlan(plan storedPlan) bool {
	return plan.Kind == "call" && (plan.Action.ThenRestart || plan.Request.ThenRestart)
}

// thenRestartChat: a chat app's tool call can't wait through the follow-up.
func thenRestartChat() error {
	return refusedWith(thenRestartRefused, "refused ("+thenRestartRefused+"): a chat app can't run the restart with the install yet", thenRestartNextPlan)
}

func thenRestartWhy(e *tierEngine, req planCallRequest, targets []verbTarget) string {
	switch {
	case e.s.call != nil && !e.s.call.terminal:
		return "a chat app can't plan the restart with the install yet"
	case req.Service != "update.install":
		return "only update.install takes --then-restart"
	case req.Match != "" || req.Area != "" || req.Device != "" || len(req.EntityIDs) == 0:
		return "name each update by its entity id"
	case len(req.Data) > 0 || req.wantsResponse():
		return "an install with a version, a backup, or a response runs on its own"
	}
	named := slices.Compact(slices.Sorted(slices.Values(req.EntityIDs)))
	frozen := []string{}
	for _, t := range targets {
		frozen = append(frozen, t.EntityID)
		if domain, _ := splitID(t.EntityID); t.By != "exact" || domain != "update" {
			return "every target must be an update named by its entity id"
		}
	}
	if slices.Sort(frozen); !slices.Equal(named, frozen) {
		return "the install must reach exactly the named updates"
	}
	for _, id := range frozen {
		st := e.states[id]
		features, _ := st.attr("supported_features").(float64)
		switch pl := e.reg[id].pl; {
		case st == nil:
			return "HA NOVA couldn't read " + id
		case pl != "hacs" && pl != "marketplace":
			return id + " is not a Marketplace or HACS update"
		case st.state() != "on" || st.attr("in_progress") != false || st.str("latest_version") == "":
			return id + " has no update ready to install"
		case int64(features)&updateFeatureInstall == 0:
			return id + " can't be installed"
		}
	}
	return ""
}

// restartStep rates the restart as a standalone targetless restart call is
// rated (evaluate): its call-service listeners included, never lower.
func (e *tierEngine) restartStep() {
	e.called(restartService)
	e.calls.unknown = true
	level, code := e.targetless(restartService, map[string]any{}, true)
	e.raise(level, tierReason{Code: code, Via: restartService})
}

// restartAlone rates the restart again as a plan of its own is rated
// (computeCallPlan), on a walk budget of its own: the install's walk can't
// use up the nodes that would find what the restart sets off. Its refusal
// refuses the combined plan; its tier, reasons, gaps, and evidence join it,
// never lowering it.
func (e *tierEngine) restartAlone(env *verbEnvelope) error {
	req := planCallRequest{Service: restartService, Data: map[string]any{}}
	alone := newTierEngine(e.s)
	alone.warmCallReads(req)
	alone.loadRegistry()
	spec := alone.serviceSpec(restartService)
	switch {
	case !spec.listed:
		return alone.refuseUnlisted(env, req, spec)
	case spec.responseOnly:
		return refuse(env, tierReason{Code: reasonResponseOnly, Via: restartService})
	case alone.targetRequired(req, spec):
		return refuse(env, tierReason{Code: reasonTargetRequired, Via: restartService})
	}
	if refusal := alone.evaluate(req, nil); refusal != nil {
		return refuse(env, *refusal)
	}
	for _, r := range alone.reasons {
		level := alone.levels[r.key()]
		if r.EntityID == "" && r.Via == "" { // the restart's own reason, named as restartStep names it
			r.Via = restartService
		}
		e.raise(level, r)
	}
	e.raise(alone.level, tierReason{})
	e.complete = e.complete && alone.complete
	maps.Copy(e.basis, alone.basis)
	e.lost = append(e.lost, alone.lost...)
	return nil
}

// executeThenRestart: the install, the per-target check, check_config, and
// the restart, each at most once. The targets decide whether the install
// went through: Home Assistant answers a multi-target install only after the
// slowest one, often after the Relay stopped waiting.
func executeThenRestart(s *relaySession, e *tierEngine, env *verbEnvelope, action planAction) (err error) {
	sent := false
	defer afterSend(&sent, env, &err)
	lang := s.language()
	want := installWant(e, action)
	s.renewBudget()
	sent = true
	result, err := s.coreOnce(servicePath(action.Service, false), serviceBody(action))
	var unknown *relayOutcomeUnknownError
	switch {
	case errors.As(err, &unknown): // it may have run: the targets decide
	case err != nil:
		return nothingSent(err)
	case result.status >= 400:
		if failure := marketplaceRejected(s, env, action, result); failure != nil { // one target: it never ran
			return failure
		}
		if rejectedStatuses[result.status] && len(action.EntityIDs) == 1 {
			return &verbFailure{exit: verbExitUnverified, status: "failed", code: "SERVICE_REJECTED",
				message: fmt.Sprintf("Home Assistant rejected the install (HTTP %d): %s", result.status, truncate(string(result.body), 300)),
				next:    "Nothing ran and Home Assistant wasn't restarted; check the update and plan again."}
		}
		// Several targets: Home Assistant reports the first failure, and the
		// others may have run. One read each says which arrived; no restart.
		rows, _ := pollInstalled(s, want, 0)
		env.Verification = rows
		return followUpStopped(confirmT(lang, "then_restart.rejected"),
			fmt.Sprintf("Home Assistant answered the install with HTTP %d (%s); some updates may have run", result.status, truncate(string(result.body), 300)))
	}
	rows, missing := pollInstalled(s, want, thenRestartBudget)
	env.Verification = rows
	if len(missing) > 0 {
		names := []string{}
		for _, id := range missing {
			names = append(names, sayText(e.sayName(env, id), true))
		}
		return followUpStopped(confirmT(lang, "then_restart.not_installed", "names", sayList(lang, names)),
			"these updates didn't reach their new version: "+fmt.Sprint(missing))
	}
	if valid, why := checkConfigValid(s); !valid {
		return followUpStopped(confirmT(lang, "then_restart.config_invalid"), "check_config: "+why)
	}
	s.renewBudget()
	result, err = s.coreOnce(servicePath(restartService, false), map[string]any{})
	switch {
	case errors.As(err, &unknown):
		env.OutcomeUnknown = true
		return &verbFailure{exit: verbExitUnknown, status: "unverified", code: "OUTCOME_UNKNOWN", say: confirmT(lang, "then_restart.unknown"),
			message: "the updates are installed and the configuration is valid; the restart was sent but not answered: " + err.Error(),
			next:    "Tell the user what say says. Wait a minute, then run ha-nova map --section after_update; never send the restart again."}
	case err != nil:
		return followUpStopped(confirmT(lang, "then_restart.not_sent"), "the restart wasn't sent: "+err.Error())
	case result.status >= 400:
		return followUpStopped(confirmT(lang, "then_restart.not_sent"), fmt.Sprintf("Home Assistant refused the restart (HTTP %d): %s", result.status, truncate(string(result.body), 300)))
	}
	env.Status, env.exit, env.Say = "verified", verbExitOK, confirmT(lang, "then_restart.done")
	return nil
}

// installWant: the version each update target should reach: the planned
// one, else the latest it showed at plan time.
func installWant(e *tierEngine, action planAction) map[string]string {
	want := map[string]string{}
	for _, id := range action.EntityIDs {
		want[id] = e.states[id].str("latest_version")
		if v, _ := action.Data["version"].(string); v != "" {
			want[id] = v
		}
	}
	return want
}

func followUpStopped(say, message string) *verbFailure {
	return &verbFailure{exit: verbExitUnverified, status: "failed", code: thenRestartStopped, say: say,
		message: message + "; Home Assistant was not restarted",
		next:    "Tell the user what say says: each verification row shows one update. Offer the restart as its own confirmed step only when every update is installed and check_config is valid; otherwise say what is wrong first."}
}

// pollInstalled reads every target fresh each round until each reports the
// frozen version, idle and no longer pending, or the budget ends (0: one
// round); missing names those that never did, and each row says why.
func pollInstalled(s *relaySession, want map[string]string, budget time.Duration) (rows []verifyRow, missing []string) {
	ids := slices.Sorted(func(yield func(string) bool) {
		for id := range want {
			if !yield(id) {
				return
			}
		}
	})
	until := time.Now().Add(budget)
	for {
		s.renewBudget()
		rows, missing = nil, nil
		for _, id := range ids {
			by := time.Now().Add(relaySessionRequestTimeout)
			if budget > 0 && by.After(until) {
				by = until
			}
			st, err := s.stateFresh(id, by)
			row := verifyRow{EntityID: id, Expect: "installed_version " + want[id] + ", state off, in_progress false", Outcome: "verified"}
			switch {
			case err != nil || st == nil:
				row.Note = fmt.Sprintf("couldn't read it: %v", err)
			default:
				row.Observed = fmt.Sprintf("installed_version %s, state %s, in_progress %v", st.str("installed_version"), st.state(), st.attr("in_progress"))
			}
			if err != nil || st == nil || st.str("installed_version") != want[id] || st.state() != "off" || st.attr("in_progress") != false {
				row.Outcome = "unverified"
				missing = append(missing, id)
			}
			rows = append(rows, row)
		}
		if len(missing) == 0 || planAsks.Err() != nil || !time.Now().Add(thenRestartPoll).Before(until) {
			return rows, missing
		}
		time.Sleep(thenRestartPoll)
	}
}

// checkConfigValid: Home Assistant's own configuration check (a read,
// checkReadOnlyRequest); only an explicit "valid" counts.
func checkConfigValid(s *relaySession) (bool, string) {
	s.renewBudget()
	data, err := s.readFresh("core", corePayload(http.MethodPost, checkConfigPath, nil), relaySessionRequestTimeout)
	if err != nil {
		return false, err.Error()
	}
	var core struct {
		Status int `json:"status"`
		Body   struct {
			Result string `json:"result"`
		} `json:"body"`
	}
	if json.Unmarshal(data, &core) != nil || core.Status != http.StatusOK {
		return false, fmt.Sprintf("no usable answer (HTTP %d)", core.Status)
	}
	if core.Body.Result != "valid" {
		return false, fmt.Sprintf("result %q", core.Body.Result)
	}
	return true, ""
}

// coreOnce sends one core POST exactly once with the grant the ask gave it:
// a write the Relay holds (no grant left) is not sent, and nothing asks again.
func (s *relaySession) coreOnce(path string, body map[string]any) (serviceResult, error) {
	payload := corePayload(http.MethodPost, path, body)
	if err := checkWriteRequest("core", payload); err != nil {
		return serviceResult{}, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return serviceResult{}, err
	}
	data, err := s.sendWriteOnce("core", raw, s.takeGrant(gateRequest{"core", raw}))
	if err != nil {
		return serviceResult{}, err
	}
	return decodeCoreResult(data)
}
