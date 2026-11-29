package main

import (
	"strings"
	"testing"
)

// One plan opens a dialog, fills its declared steps, and submits, with one
// confirmation (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2).

const hmipDialog = `[{"endpoint":"core","payload":{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"homematicip_local","issue_id":"devices_delayed|HmIP-RF|000A1B2C3D4E5F"},"steps":[{"step_id":"set_name","body":{"device_name":"Bad Heizung"}}]}}]`

func flowForm(step string, fields ...string) func(map[string]any) any {
	return func(map[string]any) any {
		var schema []any
		for _, f := range fields {
			schema = append(schema, map[string]any{"name": f, "type": "string"})
		}
		return map[string]any{"status": 200, "body": map[string]any{"type": "form", "flow_id": "f1", "step_id": step, "data_schema": schema}}
	}
}

func flowEnded(map[string]any) any {
	return map[string]any{"status": 200, "body": map[string]any{"type": "create_entry", "flow_id": "f1"}}
}

func TestPlanRawDialogTakesOneConfirmation(t *testing.T) {
	var stepBody map[string]any
	paths, sent := rawRelay(t, map[string]func(map[string]any) any{
		"POST /api/repairs/issues/fix": flowForm("set_name", "device_name"),
		"POST /api/repairs/issues/fix/f1": func(body map[string]any) any {
			stepBody, _ = body["body"].(map[string]any)
			return flowEnded(body)
		},
	})
	exit, env := planRaw(t, paths, hmipDialog)
	if exit != verbExitConfirmation || env.Tier != "preview" || env.Plan == nil || env.Plan.Code != "" || !strings.Contains(env.Say, "Bad Heizung") {
		t.Fatalf("plan: exit %d tier %s say %q %+v", exit, env.Tier, env.Say, env.Error)
	}
	if exit, env = applyRaw(t, paths, env); exit != 0 {
		t.Fatalf("apply: exit %d %+v", exit, env.Error)
	}
	if got := strings.Join(sent(), ", "); got != "POST /api/repairs/issues/fix, POST /api/repairs/issues/fix/f1" || stepBody["device_name"] != "Bad Heizung" || len(stepBody) != 1 {
		t.Fatalf("sent %s, step body %v", got, stepBody)
	}
}

func TestPlanRawDialogStopsWhenItShowsSomethingElse(t *testing.T) {
	for name, start := range map[string]func(map[string]any) any{
		"another step":    flowForm("confirm", "device_name"),
		"another form":    flowForm("set_name", "device_name", "delete_device"),
		"an early finish": flowEnded,
	} {
		paths, sent := rawRelay(t, map[string]func(map[string]any) any{"POST /api/repairs/issues/fix": start})
		_, env := planRaw(t, paths, hmipDialog)
		exit, env := applyRaw(t, paths, env)
		want := "POST /api/repairs/issues/fix, DELETE /api/repairs/issues/fix/f1"
		if name == "an early finish" {
			want = "POST /api/repairs/issues/fix"
		}
		if got := strings.Join(sent(), ", "); exit == 0 || env.Error == nil || env.Error.Code != "FLOW_DIVERGED" || got != want {
			t.Errorf("%s: exit %d %+v, sent %s", name, exit, env.Error, got)
		}
	}
}

func TestPlanRawDialogOfAnUnknownRepairIsOneTypedAsk(t *testing.T) {
	paths, sent := rawRelay(t, map[string]func(map[string]any) any{
		"POST /api/repairs/issues/fix":    flowForm("confirm"),
		"POST /api/repairs/issues/fix/f1": flowEnded,
	})
	exit, env := planRaw(t, paths, `[{"endpoint":"core","payload":{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"zha","issue_id":"old_firmware"},"steps":[{"step_id":"confirm","body":{}}]}}]`)
	if exit != verbExitConfirmation || env.Tier != "typed" {
		t.Fatalf("plan: exit %d tier %s %+v", exit, env.Tier, env.Error)
	}
	if exit, env = applyRaw(t, paths, env); exit != 0 || strings.Join(sent(), ", ") != "POST /api/repairs/issues/fix, POST /api/repairs/issues/fix/f1" {
		t.Fatalf("apply: exit %d %+v sent %v", exit, env.Error, sent())
	}
}

func TestRelayCoreRefusesDeclaredSteps(t *testing.T) {
	if refusal, err := relayRawChecks(runtimePaths{}, verbOptions{}, "core", []byte(`{"method":"POST","path":"/api/repairs/issues/fix","body":{},"steps":[{"step_id":"a","body":{}}]}`)); refusal == nil || err != nil {
		t.Fatalf("refusal %v err %v", refusal, err)
	}
}

func TestPlanRawDialogNeedsAnAppThatRatesItsSteps(t *testing.T) {
	for flows, want := range map[int]string{0: "FLOW_STEPS_NEED_APP_UPDATE", 1: ""} {
		paths, sent := rawRelay(t, map[string]func(map[string]any) any{
			"health <nil>":                 func(map[string]any) any { return map[string]any{"gate": 1, "window": 1, "flows": flows} },
			"POST /api/repairs/issues/fix": flowForm("set_name", "device_name"),
		})
		_, env := planRaw(t, paths, hmipDialog)
		got := ""
		if env.Error != nil {
			got = env.Error.Code
		}
		if got != want || len(sent()) != 0 {
			t.Errorf("flows %d: error %q, sent %v", flows, got, sent())
		}
	}
}

func TestPlanRawDialogStopsOnAHeldStepOrAnotherFlow(t *testing.T) {
	for name, c := range map[string]struct {
		start, step, cancel func(map[string]any) any
		code, says          string
	}{
		"a held step": {flowForm("set_name", "device_name"), func(map[string]any) any {
			return fakeRelayStatus{428, "GATE_APPROVAL_REQUIRED", "Only a person may confirm this"}
		}, nil, "FLOW_STEP_HELD", "cancelled the unfinished dialog"},
		"a cancel that fails": {flowForm("confirm", "device_name"), nil, func(map[string]any) any {
			return map[string]any{"status": 500, "body": map[string]any{"message": "boom"}}
		}, "FLOW_DIVERGED", "couldn't cancel"},
	} {
		handlers := map[string]func(map[string]any) any{"POST /api/repairs/issues/fix": c.start}
		if c.step != nil {
			handlers["POST /api/repairs/issues/fix/f1"] = c.step
		}
		if c.cancel != nil {
			handlers["DELETE /api/repairs/issues/fix/f1"] = c.cancel
		}
		paths, _ := rawRelay(t, handlers)
		_, env := planRaw(t, paths, hmipDialog)
		exit, env := applyRaw(t, paths, env)
		if exit == 0 || env.Error == nil || env.Error.Code != c.code || !strings.Contains(env.Error.Message, c.says) {
			t.Errorf("%s: exit %d %+v", name, exit, env.Error)
		}
	}
}
