package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeHA is a small Home Assistant behind the fake Relay: states, both
// registries, stored configs, relations, event listeners, config entries.
type fakeHA struct {
	states        map[string]map[string]any
	compact       []map[string]any
	full          []map[string]any
	configs       map[string]any      // core path → stored config; absent → 404
	config        map[string]any      // GET /api/config (nil: 404)
	unique        map[string]string   // entity_id → registry unique_id
	related       map[string][]string // "<item type>:<id>" → automations, but "area:<id>" → entities ("area-automation:<id>" → automations)
	events        []map[string]any
	entries       []map[string]any
	substitute    any
	fail          map[string]bool     // ws type, "<ws type> <entity_id>", or core path answered with a Relay error
	hang          map[string]bool     // ws type, "<ws type> <entity_id>", or core path that never answers
	relatedGroups map[string][]string // entity → groups search/related reports
	aliases       map[string][]string // entity → aliases (get_entries only, as in HA)
	loaded        map[string]any      // entity → loaded config (WS automation/config, script/config); an automation's defaults to its stored one
	flows         []map[string]any    // config_entries/flow/progress
	services      []map[string]any    // GET /api/services (nil: defaultServices; fail it with f.fail["/api/services"])
	devices       []map[string]any    // config/device_registry/list rows (id, parent_device_id, area_id, labels)
	areas         []map[string]any    // config/area_registry/list rows (area_id, floor_id, labels)
	splits        map[string]any      // config/device_registry/list_composite_splits (nil: {})
	splitsUnknown bool                // that command is unknown (a core before 2026.8)
	// service answers POST /api/services/<d>/<s> (nil: 200 and no effect);
	// it runs under mu and may change states.
	service func(f *fakeHA, path string, body map[string]any) any
	mu      sync.Mutex
	// Config writes (PR5): configWrite overrides how a POSTed config is
	// stored (nil: verbatim); snapshots records /backups saves, whose raw
	// data snapshotFiles keeps by file for a load.
	configWrite   func(f *fakeHA, path string, body map[string]any) any
	snapshots     []map[string]any
	snapshotFiles map[string]json.RawMessage
	snapshotErr   bool
	// deleteStatus: answer DELETE with this status after removing the item
	// (a concurrent removal: Home Assistant says 400 "Resource not found").
	deleteStatus int
	lovelace     *fakeLovelace // dashboards (dashboard_test.go); nil: none
	// extra answers first when set (confirm_phone_test.go).
	extra func(endpoint string, p map[string]any) (any, bool)
	// translations answers frontend/get_translations by "<language>/<category>",
	// with the keys of the integrations asked for; like Home Assistant, the
	// English text where the language has none.
	translations map[string]map[string]string
	// users answers config/auth/list when extra doesn't (nil: none).
	users []map[string]any
	// manifests answers manifest/list (nil: none listed, so no platform reads as built in).
	manifests []map[string]any
}

func newFakeHA() *fakeHA {
	f := &fakeHA{states: map[string]map[string]any{}, configs: map[string]any{}, unique: map[string]string{}, related: map[string][]string{}, fail: map[string]bool{}, hang: map[string]bool{},
		events: []map[string]any{{"event": "homeassistant_stop", "listener_count": 1}}} // Home Assistant always has listeners (MAR-272)
	f.ent("light.kitchen", "hue", "on", map[string]any{"brightness": 255.0, "friendly_name": "Kitchen"})
	f.ent("light.hall", "hue", "off", nil)
	f.ent("lock.front", "zwave_js", "locked", nil)
	return f
}

// ent adds a state and a compact registry row (pl "" = no registry row).
func (f *fakeHA) ent(id, pl, state string, attrs map[string]any) *fakeHA {
	if attrs == nil {
		attrs = map[string]any{}
	}
	f.states[id] = map[string]any{"entity_id": id, "state": state, "attributes": attrs}
	if pl != "" {
		row := map[string]any{"ei": id, "en": attrs["friendly_name"], "pl": pl, "di": attrs["_di"]}
		for _, key := range []string{"ai", "hb", "ec", "lb"} { // present only when set, as in HA
			if v, set := attrs["_"+key]; set {
				row[key] = v
			}
		}
		f.compact = append(f.compact, row)
	}
	return f
}

// script adds script.<object> with a stored sequence under config id <object>.
func (f *fakeHA) script(object string, sequence ...any) *fakeHA {
	f.ent("script."+object, "script", "off", nil)
	f.unique["script."+object] = object
	f.configs["/api/config/script/config/"+object] = map[string]any{"sequence": sequence}
	return f
}

func (f *fakeHA) automation(object, id string, cfg map[string]any) *fakeHA {
	attrs := map[string]any{"current": 0}
	if id != "" {
		attrs["id"] = id
		f.configs["/api/config/automation/config/"+id] = cfg
	}
	return f.ent("automation."+object, "automation", "on", attrs)
}

func step(action, target string) map[string]any {
	return map[string]any{"action": action, "target": map[string]any{"entity_id": target}}
}

func (f *fakeHA) reply(r *http.Request, endpoint string, p map[string]any) any {
	if f.hang[fmt.Sprint(p["type"])] || f.hang[fmt.Sprint(p["path"])] || f.hang[fmt.Sprint(p["type"], " ", p["entity_id"])] {
		<-r.Context().Done()
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.extra != nil {
		if reply, handled := f.extra(endpoint, p); handled {
			return reply
		}
	}
	if reply, handled := f.configReply(r, endpoint, p); handled {
		return reply
	}
	if reply, handled := f.lovelaceReply(endpoint, p); handled {
		return reply
	}
	if p["method"] == "POST" {
		if f.fail[fmt.Sprint(p["path"])] {
			return fakeRelayFailure{"UPSTREAM_HTTP_TIMEOUT", "timed out"}
		}
		if f.service == nil {
			return coreReply(200, []any{})
		}
		body, _ := p["body"].(map[string]any)
		return f.service(f, fmt.Sprint(p["path"]), body)
	}
	if endpoint == "ws" {
		wsType := fmt.Sprint(p["type"])
		if f.fail[wsType] || f.fail[wsType+" "+fmt.Sprint(p["entity_id"])] {
			return fakeRelayFailure{"UPSTREAM_ERROR", "boom"}
		}
		switch wsType {
		case "config/entity_registry/list_for_display":
			return map[string]any{"entities": f.compact}
		case "config/entity_registry/list":
			return append([]map[string]any{}, f.full...)
		case "config/entity_registry/get":
			for _, row := range f.full {
				if row["entity_id"] == p["entity_id"] && row["disabled_by"] != nil {
					return row
				}
			}
			if uid, ok := f.unique[fmt.Sprint(p["entity_id"])]; ok {
				return map[string]any{"unique_id": uid}
			}
			return fakeRelayFailure{"UPSTREAM_ERROR", "not_found: Entity not found"}
		case "search/related":
			items := f.related[fmt.Sprint(p["item_type"])+":"+fmt.Sprint(p["item_id"])]
			if p["item_type"] == "area" {
				return map[string]any{"entity": items, "device": f.related["area-devices:"+fmt.Sprint(p["item_id"])], "automation": f.related["area-automation:"+fmt.Sprint(p["item_id"])], "script": f.related["scripts:"+fmt.Sprint(p["item_id"])]}
			}
			return map[string]any{"automation": items, "group": f.relatedGroups[fmt.Sprint(p["item_id"])], "script": f.related["scripts:"+fmt.Sprint(p["item_id"])], "person": f.related["persons:"+fmt.Sprint(p["item_id"])]}
		case "config/entity_registry/get_entries":
			entries := map[string]any{}
			ids, _ := p["entity_ids"].([]any)
			for _, id := range ids {
				entries[fmt.Sprint(id)] = map[string]any{"aliases": f.aliases[fmt.Sprint(id)]}
			}
			return entries
		case "automation/config", "script/config":
			if cfg, ok := f.loaded[fmt.Sprint(p["entity_id"])]; ok {
				return map[string]any{"config": cfg}
			}
			if attrs, _ := f.states[fmt.Sprint(p["entity_id"])]["attributes"].(map[string]any); wsType == "automation/config" && attrs["id"] != nil {
				if cfg, ok := f.configs["/api/config/automation/config/"+fmt.Sprint(attrs["id"])]; ok { // loaded as stored: a UI save reloads
					return map[string]any{"config": cfg}
				}
			}
			if id, ok := f.unique[fmt.Sprint(p["entity_id"])]; ok && wsType == "script/config" {
				if cfg, ok := f.configs["/api/config/script/config/"+id]; ok { // loaded as stored: a UI save reloads
					return map[string]any{"config": cfg}
				}
			}
			return fakeRelayFailure{"UPSTREAM_WS_COMMAND_ERROR", "not_found: Entity not found"}
		case "config_entries/flow/progress":
			return append([]map[string]any{}, f.flows...)
		case "config/device_registry/list":
			return append([]map[string]any{}, f.devices...)
		case "config/area_registry/list":
			return append([]map[string]any{}, f.areas...)
		case "config/device_registry/list_composite_splits":
			if f.splitsUnknown {
				return fakeRelayFailure{"UPSTREAM_WS_COMMAND_ERROR", "unknown_command: Unknown command."}
			}
			if f.splits == nil {
				return map[string]any{}
			}
			return f.splits
		case "config_entries/get":
			return append([]map[string]any{}, f.entries...)
		case "blueprint/substitute":
			return f.substitute
		case "frontend/get_translations":
			resources := map[string]string{}
			for _, lang := range []string{"en", fmt.Sprint(p["language"])} {
				for key, text := range f.translations[lang+"/"+fmt.Sprint(p["category"])] {
					for _, domain := range p["integration"].([]any) {
						if strings.HasPrefix(key, "component."+fmt.Sprint(domain)+".") {
							resources[key] = text
						}
					}
				}
			}
			return map[string]any{"resources": resources}
		case "config/auth/list":
			if f.users != nil {
				return f.users
			}
		case "manifest/list":
			return append([]map[string]any{}, f.manifests...)
		}
		return []any{}
	}
	path := fmt.Sprint(p["path"])
	if f.fail[path] {
		return fakeRelayFailure{"UPSTREAM_ERROR", "boom"}
	}
	switch {
	case path == "/api/services" && f.services != nil:
		return coreReply(200, f.services)
	case path == "/api/services":
		return coreReply(200, f.defaultServices())
	case path == "/api/events":
		return coreReply(200, append([]map[string]any{}, f.events...))
	case path == "/api/config" && f.config != nil:
		return coreReply(200, f.config)
	case path == "/api/states":
		all := []any{}
		for _, st := range f.states {
			all = append(all, st)
		}
		return coreReply(200, all)
	case strings.HasPrefix(path, "/api/states/"):
		if st, ok := f.states[strings.TrimPrefix(path, "/api/states/")]; ok {
			return coreReply(200, st)
		}
	case strings.HasPrefix(path, "/api/config/"):
		if cfg, ok := f.configs[path]; ok {
			return coreReply(200, cfg)
		}
	}
	return coreReply(404, map[string]any{"message": "not found"})
}

// fakeServices is what the default fake Home Assistant lists: every
// service the tests call, plus script.<id> per script. Entity-domain
// services take a target; homeassistant.*, reloads, and integration
// services do not.
var fakeServices = strings.Fields(`weather.get_forecasts script.turn_on script.turn_off script.toggle lock.unlock lock.lock lock.open
	light.turn_on light.turn_off light.toggle text.set_value switch.turn_on switch.turn_off switch.toggle
	input_boolean.turn_on input_boolean.turn_off input_boolean.toggle cover.set_cover_position cover.open_cover
	cover.close_cover cover.stop_cover button.press automation.trigger scene.turn_on select.select_option
	climate.set_temperature input_select.select_option input_number.set_value group.reload homeassistant.turn_on homeassistant.turn_off homeassistant.toggle
	homeassistant.restart homeassistant.update_entity homeassistant.reload_config_entry homeassistant.check_config
	zwave_js.set_value acme.pulse shelly.blink shelly.trigger hue.activate_scene zha.set_lock_user_code zha.permit
	zha.remove xiaomi_aqara.remove_device guardian.unpair_sensor homekit.unpair homekit.reset_accessory insteon.delete_all_link deconz.remove_orphaned_entries unifi.remove_clients
	pyscript.open_garage nuki.lock_n_go netdaemon.open_gate esphome.garage_open envisalink.alarm_keypress
	notify.notify mqtt.publish conversation.process media_player.media_pause hassio.addon_restart hassio.host_reboot todo.add_item todo.remove_item todo.update_item
	cover.toggle alarm_control_panel.alarm_disarm alarm_control_panel.alarm_arm_away`)

func (f *fakeHA) defaultServices() []map[string]any {
	byDomain := map[string]map[string]any{}
	add := func(id string, spec map[string]any) {
		domain, name := splitID(id)
		if byDomain[domain] == nil {
			byDomain[domain] = map[string]any{}
		}
		byDomain[domain][name] = spec
	}
	for _, id := range fakeServices {
		if domain, name := splitID(id); coreDomains[domain] && domain != "homeassistant" && domain != "notify" && domain != "conversation" && name != "reload" {
			add(id, map[string]any{"target": map[string]any{}})
		} else {
			add(id, map[string]any{})
		}
	}
	for id := range f.states {
		if strings.HasPrefix(id, "script.") {
			add(id, map[string]any{})
		}
	}
	var out []map[string]any
	for domain, services := range byDomain {
		out = append(out, map[string]any{"domain": domain, "services": services})
	}
	return out
}

func runPlanForTest(t *testing.T, f *fakeHA, args ...string) (int, verbTestEnvelope, runtimePaths, *fakeRelayLog) {
	t.Helper()
	paths, log := setupVerbRelayTest(t, f.reply)
	exit, env := runVerbForTest(t, func() int { return runPlanCommand(paths, append([]string{"call"}, args...)) })
	return exit, env, paths, log
}

func reasonCodes(env verbTestEnvelope) string {
	var codes []string
	for _, r := range env.Reasons {
		codes = append(codes, r.Code)
	}
	for _, code := range slices.Sorted(maps.Keys(env.ReasonCounts)) { // a short list counts the rest (shortReasons)
		codes = append(codes, code)
	}
	return strings.Join(codes, ",")
}

// tierCase is one golden row: the plan call, its exit, tier, and reasons.
type tierCase struct {
	name    string
	setup   func(*fakeHA)
	args    []string
	exit    int
	tier    string
	reasons []string // each must be present
	absent  []string // none may be present
	check   func(*testing.T, verbTestEnvelope)
}

func runTierCases(t *testing.T, cases []tierCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeHA()
			if tc.setup != nil {
				tc.setup(f)
			}
			exit, env, paths, _ := runPlanForTest(t, f, tc.args...)
			codes := reasonCodes(env)
			if exit != tc.exit || env.Tier != tc.tier {
				t.Fatalf("exit %d tier %q (reasons %s, error %+v), want exit %d tier %q", exit, env.Tier, codes, env.Error, tc.exit, tc.tier)
			}
			assertGateParity(t, paths, env)
			for _, want := range tc.reasons {
				if !strings.Contains(","+codes+",", ","+want+",") {
					t.Fatalf("reasons %s lack %s", codes, want)
				}
			}
			for _, unwanted := range tc.absent {
				if strings.Contains(","+codes+",", ","+unwanted+",") {
					t.Fatalf("reasons %s contain %s", codes, unwanted)
				}
			}
			if tc.check != nil {
				tc.check(t, env)
			}
		})
	}
}
