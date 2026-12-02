package main

import (
	"slices"
	"testing"
)

// A template entity a join can change (tier_join_state.go): its template is
// read from the UI helper's options or the YAML, and an unreadable one
// counts only where its automation reaches a typed action.

// templateHome: binary_sensor.door_ok, a UI template helper (entry ETPL)
// whose state template is state (form answers its options-flow start when
// set), and an automation on it that runs action.
func templateHome(state string, action map[string]any, form any) func(*fakeHA) {
	return func(f *fakeHA) {
		f.ent("binary_sensor.hall_contact", "zha", "off", nil)
		f.ent("binary_sensor.door_ok", "template", "off", nil)
		f.full = append(f.full, map[string]any{"entity_id": "binary_sensor.door_ok", "platform": "template", "unique_id": "u1", "config_entry_id": "ETPL"})
		f.entries = append(f.entries, map[string]any{"entry_id": "ETPL", "domain": "template", "supports_options": true})
		f.manifests = append(f.manifests, map[string]any{"domain": "template", "is_built_in": true})
		f.automation("door_ok_acts", "t1", map[string]any{
			"triggers": []any{map[string]any{"trigger": "state", "entity_id": "binary_sensor.door_ok", "to": "on"}},
			"actions":  []any{action},
		})
		if form == nil {
			form = coreReply(200, map[string]any{"type": "form", "flow_id": "fetpl", "handler": "ETPL", "step_id": "binary_sensor", "data_schema": []any{
				map[string]any{"name": "state", "selector": map[string]any{"template": map[string]any{}}, "description": map[string]any{"suggested_value": state}},
			}})
		}
		f.extra = func(endpoint string, p map[string]any) (any, bool) {
			path, _ := p["path"].(string)
			switch {
			case endpoint == "ws" && p["type"] == "entity/source":
				return map[string]any{"binary_sensor.door_ok": map[string]any{"domain": "template"}, "binary_sensor.hall_contact": map[string]any{"domain": "zha"}}, true
			case endpoint == "core" && p["method"] == "POST" && path == optionsFlowPath:
				return form, true
			case endpoint == "core" && p["method"] == "DELETE":
				return coreReply(200, map[string]any{"message": "Flow aborted"}), true
			}
			return nil, false
		}
	}
}

func TestJoinReadsTemplateEntities(t *testing.T) {
	open := []string{"zha.permit", "--set", "duration=120"}
	unlock, light := step("lock.unlock", "lock.front"), step("light.turn_on", "light.hall")
	unreadable := coreReply(500, map[string]any{"message": "boom"})
	runTierCases(t, []tierCase{
		{name: "a template on present entities keeps the preview", setup: templateHome("{{ is_state('binary_sensor.hall_contact', 'on') }}", unlock, nil),
			args: open, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a template on an absent id before an unlock is typed", setup: templateHome("{{ is_state('binary_sensor.old_contact', 'on') }}", unlock, nil),
			args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a template that picks entities at runtime before an unlock is typed", setup: templateHome("{{ states.binary_sensor | selectattr('state', 'eq', 'on') | list | count > 0 }}", unlock, nil),
			args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an unreadable template before an unlock is typed", setup: templateHome("", unlock, unreadable),
			args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an unreadable template before a light keeps the preview", setup: templateHome("", light, unreadable),
			args: open, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a YAML template whose YAML can't be read before an unlock is typed", setup: func(f *fakeHA) {
			templateHome("", unlock, nil)(f)
			f.full[len(f.full)-1]["config_entry_id"] = nil
		}, args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a group of a template on an absent id before an unlock is typed", setup: func(f *fakeHA) {
			templateHome("{{ is_state('binary_sensor.old_contact', 'on') }}", light, nil)(f)
			f.ent("group.doors", "group", "off", map[string]any{"entity_id": []any{"binary_sensor.door_ok"}})
			triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "group.doors"})(f)
		}, args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
	})
}

// The YAML projection names what each template entity reads, never the
// services its actions call.
func TestYAMLTemplatesNameWhatTheyRead(t *testing.T) {
	proj := readYAMLProjection(t, newFakeFiles(mar245Files()))
	for uid, want := range map[string][]string{
		"bath_temperature_safe": {"sensor.bath_temperature"},
		"bath_heater_safe":      {"switch.bath_plug"},
		"delivery":              {"binary_sensor.doorbell"},
		"pool":                  nil,
	} {
		got := proj.Templates[uid]
		if got.Count != 1 || got.Dynamic || !slices.Equal(got.IDs, want) {
			t.Errorf("%s: %+v, want ids %v", uid, got, want)
		}
	}
}
