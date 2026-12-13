package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// thenRestartHA: two pending HACS updates; install sets each target to its
// latest version unless stuck names it; check_config answers config.
func thenRestartHA(config string, stuck ...string) *fakeHA {
	f := newFakeHA()
	for _, id := range []string{"update.frigate_update", "update.mushroom_update"} {
		f.ent(id, "hacs", "on", map[string]any{"friendly_name": strings.TrimPrefix(id, "update."), "installed_version": "1.0", "latest_version": "1.1", "in_progress": false, "supported_features": 1.0})
	}
	f.ent("update.home_assistant_core_update", "hassio", "on", map[string]any{"installed_version": "2026.12.0", "latest_version": "2026.12.1", "in_progress": false, "supported_features": 1.0})
	f.services = append(f.defaultServices(), map[string]any{"domain": "update", "services": map[string]any{"install": map[string]any{"target": map[string]any{}}}})
	f.service = func(f *fakeHA, path string, body map[string]any) any {
		if path == "/api/services/update/install" {
			for _, id := range body["entity_id"].([]any) {
				if attrs := f.states[id.(string)]["attributes"].(map[string]any); !slices.Contains(stuck, id.(string)) {
					attrs["installed_version"] = attrs["latest_version"]
					f.states[id.(string)]["state"] = "off"
				}
			}
		}
		return coreReply(200, []any{})
	}
	f.extra = func(endpoint string, p map[string]any) (any, bool) {
		return coreReply(200, map[string]any{"result": config}), endpoint == "core" && p["path"] == checkConfigPath
	}
	return f
}

func fastThenRestart(t *testing.T) {
	t.Helper()
	poll, budget := thenRestartPoll, thenRestartBudget
	thenRestartPoll, thenRestartBudget = 10*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { thenRestartPoll, thenRestartBudget = poll, budget })
}

var thenRestartArgs = []string{"update.install", "update.frigate_update", "update.mushroom_update", "--skill", "ha-nova:updates", "--then-restart"}

func servicePosts(h *writeHarness) []string {
	var paths []string
	for _, c := range h.posts() {
		if path := c.payload["path"].(string); path != checkConfigPath {
			paths = append(paths, path)
		}
	}
	return paths
}

// One typed plan: the install plus the restart, rated as a standalone
// restart is, named in the preview; the flag is part of the hash.
func TestThenRestartPlansOneTypedPlan(t *testing.T) {
	h := newWriteHarness(t, thenRestartHA("valid"))
	env := h.plan(thenRestartArgs...)
	if env.Tier != tierTyped.String() || !strings.Contains(env.Say, confirmT("en", "reason.then_restart")) ||
		!slices.ContainsFunc(env.Reasons, func(r tierReason) bool { return r.Code == reasonReload && r.Via == restartService }) {
		t.Fatalf("tier %s reasons %+v say %q", env.Tier, env.Reasons, env.Say)
	}
	raw, err := os.ReadFile(filepath.Join(planDir(h.paths), env.Plan.ID+".json"))
	var stored storedPlan
	if err != nil || json.Unmarshal(raw, &stored) != nil || !stored.Action.ThenRestart || !stored.Request.ThenRestart || stored.SchemaVersion != 5 {
		t.Fatalf("stored plan: %v %s", err, raw)
	}
	plain := h.plan(thenRestartArgs[:len(thenRestartArgs)-1]...)
	if plain.Plan.Hash == env.Plan.Hash {
		t.Fatal("the restart is not part of the plan's hash")
	}
	if action, _ := json.Marshal(planAction{Service: "update.install", EntityIDs: []string{"update.a"}, Data: map[string]any{}}); strings.Contains(string(action), "then_restart") {
		t.Fatalf("a plan without the flag changed its bytes: %s", action)
	}
}

func TestThenRestartRefusesAnythingElse(t *testing.T) {
	for name, args := range map[string][]string{
		"another service": {"light.turn_on", "light.kitchen", "--then-restart"},
		"HA stack":        {"update.install", "update.home_assistant_core_update", "--skill", "ha-nova:updates", "--then-restart"},
		"service data":    {"update.install", "update.frigate_update", "--set", "backup=true", "--skill", "ha-nova:updates", "--then-restart"},
		"nothing pending": {"update.install", "update.mushroom_update", "--skill", "ha-nova:updates", "--then-restart"},
		"running":         {"update.install", "update.frigate_update", "--skill", "ha-nova:updates", "--then-restart"},
	} {
		t.Run(name, func(t *testing.T) {
			f := thenRestartHA("valid")
			switch name {
			case "nothing pending":
				f.states["update.mushroom_update"]["state"] = "off"
			case "running":
				f.states["update.frigate_update"]["attributes"].(map[string]any)["in_progress"] = true
			}
			h := newWriteHarness(t, f)
			exit, env := h.run(runPlanCommand, append([]string{"call"}, args...)...)
			if exit != verbExitRefused || env.Error == nil || env.Error.Code != thenRestartRefused || env.Plan != nil || len(h.planFiles()) != 0 {
				t.Fatalf("exit %d error %+v plan %+v", exit, env.Error, env.Plan)
			}
		})
	}
}

func TestThenRestartInstallsChecksAndRestartsOnce(t *testing.T) {
	fastThenRestart(t)
	h := newWriteHarness(t, thenRestartHA("valid"))
	plan := h.plan(thenRestartArgs...).Plan
	exit, env := h.run(runApplyCommand, "--plan", plan.ID, "--confirm", plan.Code)
	if exit != verbExitOK || env.Status != "verified" || env.Say != confirmT("en", "then_restart.done") || len(env.Verification) != 2 {
		t.Fatalf("exit %d status %s say %q error %+v rows %+v", exit, env.Status, env.Say, env.Error, env.Verification)
	}
	for _, row := range env.Verification {
		if row.Outcome != "verified" || row.Observed != "1.1" {
			t.Fatalf("row %+v", row)
		}
	}
	if got := servicePosts(h); !slices.Equal(got, []string{"/api/services/update/install", "/api/services/homeassistant/restart"}) {
		t.Fatalf("posts %v", got)
	}
}

// The restart is never sent after a guard that failed or never finished.
func TestThenRestartNeverRestartsAfterAFailedGuard(t *testing.T) {
	for name, tc := range map[string]struct {
		f    *fakeHA
		code string
		say  string
	}{
		"an update didn't arrive": {thenRestartHA("valid", "update.mushroom_update"), thenRestartStopped, confirmT("en", "then_restart.not_installed", "names", "“mushroom_update”")},
		"invalid configuration":   {thenRestartHA("invalid"), thenRestartStopped, confirmT("en", "then_restart.config_invalid")},
		"unreadable check":        {thenRestartHA(""), thenRestartStopped, confirmT("en", "then_restart.config_invalid")},
	} {
		t.Run(name, func(t *testing.T) {
			fastThenRestart(t)
			h := newWriteHarness(t, tc.f)
			plan := h.plan(thenRestartArgs...).Plan
			exit, env := h.run(runApplyCommand, "--plan", plan.ID, "--confirm", plan.Code)
			if exit != verbExitUnverified || env.Error == nil || env.Error.Code != tc.code || env.Say != tc.say || len(env.Verification) != 2 {
				t.Fatalf("exit %d say %q error %+v rows %+v", exit, env.Say, env.Error, env.Verification)
			}
			if got := servicePosts(h); !slices.Equal(got, []string{"/api/services/update/install"}) {
				t.Fatalf("posts %v", got)
			}
		})
	}
	t.Run("install rejected", func(t *testing.T) {
		f := thenRestartHA("valid")
		f.service = func(*fakeHA, string, map[string]any) any { return coreReply(400, map[string]any{"message": "bad"}) }
		h := newWriteHarness(t, f)
		plan := h.plan(thenRestartArgs...).Plan
		if exit, env := h.run(runApplyCommand, "--plan", plan.ID, "--confirm", plan.Code); env.Error == nil || env.Error.Code != "SERVICE_REJECTED" || exit != verbExitUnverified || len(servicePosts(h)) != 1 {
			t.Fatalf("exit %d error %+v posts %v", exit, env.Error, servicePosts(h))
		}
	})
}

// Home Assistant answers a multi-target install only after the slowest one:
// a lost answer is decided by the targets, never by itself.
func TestThenRestartLostInstallAnswerIsDecidedByTheTargets(t *testing.T) {
	fastThenRestart(t)
	f := thenRestartHA("valid")
	installs := f.service
	f.service = func(f *fakeHA, path string, body map[string]any) any {
		answer := installs(f, path, body)
		if path == "/api/services/update/install" {
			return fakeRelayFailure{code: "UPSTREAM_TIMEOUT", message: "no answer"}
		}
		return answer
	}
	h := newWriteHarness(t, f)
	plan := h.plan(thenRestartArgs...).Plan
	if exit, env := h.run(runApplyCommand, "--plan", plan.ID, "--confirm", plan.Code); exit != verbExitOK || env.Status != "verified" || len(servicePosts(h)) != 2 {
		t.Fatalf("exit %d error %+v posts %v", exit, env.Error, servicePosts(h))
	}
}

func TestThenRestartLostRestartAnswerIsUnknown(t *testing.T) {
	fastThenRestart(t)
	f := thenRestartHA("valid")
	installs := f.service
	f.service = func(f *fakeHA, path string, body map[string]any) any {
		if path == "/api/services/homeassistant/restart" {
			return fakeRelayFailure{code: "UPSTREAM_CONNECTION_LOST", message: "closed"}
		}
		return installs(f, path, body)
	}
	h := newWriteHarness(t, f)
	plan := h.plan(thenRestartArgs...).Plan
	exit, env := h.run(runApplyCommand, "--plan", plan.ID, "--confirm", plan.Code)
	if exit != verbExitUnknown || env.Error == nil || env.Error.Code != "OUTCOME_UNKNOWN" || env.Say != confirmT("en", "then_restart.unknown") || len(servicePosts(h)) != 2 {
		t.Fatalf("exit %d say %q error %+v posts %v", exit, env.Say, env.Error, servicePosts(h))
	}
}

// On a gated App one ask covers both writes, each sent once with its grant;
// a restart the Relay holds (its grant ran out) is not sent and nothing asks again.
func TestThenRestartOneAskCoversBothWrites(t *testing.T) {
	for _, held := range []bool{false, true} {
		fastThenRestart(t)
		g := &fakeGate{}
		if held {
			g.hold = func(send gateSend) any {
				if strings.Contains(send.key, "/api/services/homeassistant/restart") {
					return fakeRelayStatus{428, "GATE_APPROVAL_REQUIRED", "approval required"}
				}
				return nil
			}
		}
		h := gatedHarness(t, thenRestartHA("valid"), g)
		plan := h.plan(thenRestartArgs...).Plan
		exit, env := h.run(runApplyCommand, "--plan", plan.ID)
		asks, ops, sends := g.snapshot()
		install, restart := "core "+string(must(json.Marshal(corePayload("POST", "/api/services/update/install", map[string]any{"entity_id": []string{"update.frigate_update", "update.mushroom_update"}})))), "core "+string(restartRequest().body)
		if len(asks) != 1 || !slices.Equal(asks[0], []string{install, restart}) || strings.Count(strings.Join(ops, ","), "open") != 1 {
			t.Fatalf("held %v: asks %v ops %v", held, asks, ops)
		}
		var granted []string
		for _, s := range sends {
			if s.grant != "" {
				granted = append(granted, s.key)
			}
		}
		if !slices.Equal(granted, []string{install, restart}) {
			t.Fatalf("held %v: sends %+v", held, sends)
		}
		if want := map[bool]int{false: verbExitOK, true: verbExitUnverified}[held]; exit != want || held && (env.Error == nil || env.Error.Code != thenRestartStopped || env.Say != confirmT("en", "then_restart.not_sent")) {
			t.Fatalf("held %v: exit %d say %q error %+v", held, exit, env.Say, env.Error)
		}
	}
}

// A chat app's tool call can't wait through the follow-up: a flagged plan
// is refused there before anything is asked or sent.
func TestThenRestartRefusedInAChatApp(t *testing.T) {
	h := newWriteHarness(t, thenRestartHA("valid"))
	plan := h.plan(thenRestartArgs...).Plan
	var out bytes.Buffer
	exit := applyVerb(&verbCall{out: &out, err: io.Discard}, h.paths, []string{"--plan", plan.ID, "--confirm", plan.Code})
	var env verbTestEnvelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil || exit != verbExitRefused || env.Error == nil || env.Error.Code != thenRestartRefused || len(h.posts()) != 0 {
		t.Fatalf("exit %d error %+v posts %v (%v)", exit, env.Error, h.posts(), err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
