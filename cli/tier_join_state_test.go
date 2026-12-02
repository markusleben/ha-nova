package main

import (
	"slices"
	"strings"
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

// withSources answers entity/source with sources, everything else as before.
func withSources(f *fakeHA, sources map[string]any) {
	before := f.extra
	f.extra = func(endpoint string, p map[string]any) (any, bool) {
		if endpoint == "ws" && p["type"] == "entity/source" {
			return sources, true
		}
		return before(endpoint, p)
	}
}

// yamlTemplateHome: the maintainer's YAML (mar245Files) and its template
// sensor sensor.bath_temperature_safe, which reads sensor.bath_temperature
// (present when present is set), with an automation on it that unlocks.
func yamlTemplateHome(present bool) func(*fakeHA) {
	return func(f *fakeHA) {
		ff := newFakeFiles(mar245Files())
		if present {
			f.ent("sensor.bath_temperature", "zha", "21", nil)
		}
		f.ent("sensor.bath_temperature_safe", "template", "21", nil)
		f.full = append(f.full, map[string]any{"entity_id": "sensor.bath_temperature_safe", "platform": "template", "unique_id": "bath_temperature_safe", "config_entry_id": nil})
		triggerUnlocks(map[string]any{"trigger": "numeric_state", "entity_id": "sensor.bath_temperature_safe", "below": 10.0})(f)
		f.extra = func(endpoint string, p map[string]any) (any, bool) {
			if endpoint == "ws" && p["type"] == "entity/source" {
				return map[string]any{"sensor.bath_temperature_safe": map[string]any{"domain": "template"}, "sensor.bath_temperature": map[string]any{"domain": "zha"}}, true
			}
			return ff.reply(endpoint, p)
		}
	}
}

func TestJoinReadsYAMLTemplates(t *testing.T) {
	open := []string{"zha.permit", "--set", "duration=120"}
	runTierCases(t, []tierCase{
		{name: "a YAML template on present entities keeps the preview", setup: yamlTemplateHome(true), args: open, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a YAML template on an absent id before an unlock is typed", setup: yamlTemplateHome(false), args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
	})
}

func TestTemplateRefs(t *testing.T) {
	for text, want := range map[string]bool{
		"{{ is_state('sensor.a', 'on') }}":                             false,
		"{{ states.sensor.a.state | float(0) > 3 }}":                   false,
		"{{ this.state == 'on' and trigger.to_state is none }}":        false,
		"{{ states.sensor | list | count }}":                           true,
		"{{ expand('group.x') | list }}":                               true,
		"{{ area_entities('kitchen') | count }}":                       true,
		"{{ states(this.attributes.source) }}":                         true,
		"{{ state_attr('sensor.lit', 'ids') | map('states') | list }}": true,
		"{{ ids | select('is_state', 'on') | list }}":                  true,
		"{{ x | is_state('on') }}":                                     true,
		"{% from 'tools.jinja' import check %}{{ check() }}":           true,
		"{{ states['sensor.' ~ name] }}":                               true,
		"{{ is_state('binary_sensor.' ~ 'old_contact', 'on') }}":       true,
		"{{ states('sensor.' + suffix) }}":                             true,
		"{{ is_state(\"sensor.a\", \"on\") and states('sensor.b') }}":  false,
	} {
		ids, dynamic := templateRefs(text)
		if dynamic != want || slices.ContainsFunc(ids, func(id string) bool { return strings.HasPrefix(id, "this.") || strings.HasPrefix(id, "trigger.") }) {
			t.Errorf("%s: ids %v dynamic %v, want dynamic %v", text, ids, dynamic, want)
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
		{name: "a trigger by registry id reaches the template", setup: func(f *fakeHA) {
			templateHome("{{ is_state('binary_sensor.old_contact', 'on') }}", light, nil)(f)
			f.full[len(f.full)-1]["id"] = "0d9a2c7e5b1f4c3a8e6d2b9f7a1c3e5d"
			triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "0d9a2c7e5b1f4c3a8e6d2b9f7a1c3e5d"})(f)
		}, args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "no entity sources before an unlock is typed", setup: func(f *fakeHA) {
			templateHome("{{ is_state('binary_sensor.hall_contact', 'on') }}", unlock, nil)(f)
			withSources(f, map[string]any{})
		}, args: open, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a derived helper before an unlock is typed", setup: func(f *fakeHA) {
			templateHome("{{ is_state('binary_sensor.hall_contact', 'on') }}", unlock, nil)(f)
			withSources(f, map[string]any{"binary_sensor.door_ok": map[string]any{"domain": "threshold"}})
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
	files := mar245Files()
	files["/config/templates/10-join.yaml"] = `- triggers:
    - trigger: event
      event_type: device_registry_updated
  binary_sensor:
    - name: Joined
      unique_id: joined
      state: "on"
- sensor:
    - name: Remote
      unique_id: remote
      state: "1"
      attributes:
        action: "{{ states('sensor.old_remote_action') }}"
`
	proj := readYAMLProjection(t, newFakeFiles(files))
	for key, want := range map[string]struct {
		ids     []string
		dynamic bool
	}{
		"sensor:bath_temperature_safe": {[]string{"sensor.bath_temperature"}, false},
		"switch:bath_heater_safe":      {[]string{"switch.bath_plug"}, false},
		"sensor:delivery":              {[]string{"binary_sensor.doorbell"}, false},
		"sensor:pool":                  {nil, false},
		"binary_sensor:joined":         {nil, true},
		"sensor:remote":                {[]string{"sensor.old_remote_action"}, false},
	} {
		got := proj.Templates[key]
		if got.Count != 1 || got.Dynamic != want.dynamic || !slices.Equal(got.IDs, want.ids) {
			t.Errorf("%s: %+v, want ids %v dynamic %v", key, got, want.ids, want.dynamic)
		}
	}
}
