package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// Dialog steps rated by what they do (docs/work/2026-11-29-fewer-asks-0.37-spec.md §1).

func flowItem(t *testing.T, raw string) map[string]any {
	t.Helper()
	payload, ok := decodeObject([]byte(raw))
	if !ok {
		t.Fatalf("not an object: %s", raw)
	}
	return payload
}

const hmipStart = `"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"homematicip_local","issue_id":"devices_delayed|HmIP-RF|000A1B2C3D4E5F"}`

func TestFlowStepsTierByWhatTheyDo(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		want          tierLevel
	}{
		{"inbox device named: preview", `{` + hmipStart + `,"steps":[{"step_id":"set_name","body":{"device_name":"Bad Heizung"}}]}`, tierPreview},
		{"inbox start alone stays typed", `{` + hmipStart + `}`, tierTyped},
		{"a field the row doesn't list", `{` + hmipStart + `,"steps":[{"step_id":"set_name","body":{"device_name":"Bad","remove":"true"}}]}`, tierTyped},
		{"a non-text value", `{` + hmipStart + `,"steps":[{"step_id":"set_name","body":{"device_name":1}}]}`, tierTyped},
		{"an empty body", `{` + hmipStart + `,"steps":[{"step_id":"set_name","body":{}}]}`, tierTyped},
		{"another step", `{` + hmipStart + `,"steps":[{"step_id":"confirm","body":{"device_name":"Bad"}}]}`, tierTyped},
		{"another issue of the integration", `{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"homematicip_local","issue_id":"ping_pong_mismatch"},"steps":[{"step_id":"set_name","body":{"device_name":"Bad"}}]}`, tierTyped},
		{"another integration", `{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"zha","issue_id":"devices_delayed|x"},"steps":[{"step_id":"set_name","body":{"device_name":"Bad"}}]}`, tierTyped},
		{"a start body with more", `{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"homematicip_local","issue_id":"devices_delayed|x","extra":1},"steps":[{"step_id":"set_name","body":{"device_name":"Bad"}}]}`, tierTyped},
		{"a subentry dialog stays typed", `{"method":"POST","path":"/api/config/config_entries/subentries/flow","body":{"handler":["e1","zone"]},"steps":[{"step_id":"user","body":{"name":"Bad"}}]}`, tierTyped},
		{"a setup dialog stays previewed", `{"method":"POST","path":"/api/config/config_entries/flow","body":{"handler":"met"},"steps":[{"step_id":"user","body":{"name":"Home"}}]}`, tierPreview},
		{"the skill's typed mark still raises", `{` + hmipStart + `,"steps":[{"step_id":"set_name","body":{"device_name":"Bad"}}]}`, tierTyped},
	} {
		payload := flowItem(t, tc.payload)
		item := rawRequest{Endpoint: "core", Payload: json.RawMessage(tc.payload), Typed: strings.HasPrefix(tc.name, "the skill's")}
		if got, why := rawItemTier(newRawNamer(nil, nil), item, payload); got != tc.want {
			t.Errorf("%s: %v (%s), want %v", tc.name, got, why, tc.want)
		}
		if err := checkRawRelayRequest("core", []byte(tc.payload)); err != nil {
			t.Errorf("%s: refused %v", tc.name, err)
		}
	}
}

func TestFlowStepsShapeIsRefused(t *testing.T) {
	for name, payload := range map[string]string{
		"on a step path":       `{"method":"POST","path":"/api/repairs/issues/fix/abc","body":{},"steps":[{"step_id":"x","body":{}}]}`,
		"on a GET":             `{"method":"GET","path":"/api/repairs/issues/fix","steps":[{"step_id":"x","body":{}}]}`,
		"on another path":      `{"method":"POST","path":"/api/services/light/turn_on","body":{},"steps":[{"step_id":"x","body":{}}]}`,
		"none":                 `{` + hmipStart + `,"steps":[]}`,
		"six":                  `{` + hmipStart + `,"steps":[{"step_id":"a","body":{}},{"step_id":"a","body":{}},{"step_id":"a","body":{}},{"step_id":"a","body":{}},{"step_id":"a","body":{}},{"step_id":"a","body":{}}]}`,
		"an extra key":         `{` + hmipStart + `,"steps":[{"step_id":"a","body":{},"path":"/api/x"}]}`,
		"a bad step id":        `{` + hmipStart + `,"steps":[{"step_id":"../a","body":{}}]}`,
		"a body not an object": `{` + hmipStart + `,"steps":[{"step_id":"a","body":"x"}]}`,
		"a password":           `{"method":"POST","path":"/api/config/config_entries/flow","body":{"handler":"x"},"steps":[{"step_id":"user","body":{"password":"hunter2"}}]}`,
		"an escaped path":      `{"method":"POST","path":"/api/repairs/issues/%66ix","body":{},"steps":[{"step_id":"a","body":{}}]}`,
	} {
		if err := checkRawRelayRequest("core", []byte(payload)); err == nil {
			t.Errorf("%s: not refused", name)
		}
		if got, _ := rawItemTier(newRawNamer(nil, nil), rawRequest{Endpoint: "core"}, flowItem(t, payload)); got != tierRefused {
			t.Errorf("%s: tier %v, want refused", name, got)
		}
	}
}

func TestFlowStepFitsTheShownForm(t *testing.T) {
	row := rawFlowRow("/api/repairs/issues/fix", map[string]any{"handler": "homematicip_local", "issue_id": "devices_delayed|a|b"})
	step := rawFlowStep{StepID: "set_name", Body: map[string]any{"device_name": "Bad"}}
	shown := func(id string, names ...string) rawFlowAnswer {
		a := rawFlowAnswer{FlowID: "f", Type: "form", StepID: id}
		for _, n := range names {
			a.Schema = append(a.Schema, struct {
				Name string `json:"name"`
			}{n})
		}
		return a
	}
	if !rawFlowStepFits(shown("set_name", "device_name"), step, row) {
		t.Fatal("the reviewed form must fit")
	}
	for name, a := range map[string]rawFlowAnswer{"another step": shown("confirm", "device_name"), "another field": shown("set_name", "device_name", "delete"),
		"no field": shown("set_name"), "not a form": {FlowID: "f", Type: "create_entry"}} {
		if rawFlowStepFits(a, step, row) {
			t.Errorf("%s: fits", name)
		}
	}
	if !rawFlowStepFits(shown("user", "anything"), rawFlowStep{StepID: "user", Body: map[string]any{"x": "y"}}, nil) {
		t.Fatal("an approved step needs only its step id")
	}
}
