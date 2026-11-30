package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestPlanCallTierGoldenCases(t *testing.T) {
	consumer := func(action string) func(*fakeHA) {
		return func(f *fakeHA) {
			f.ent("input_boolean.guest", "input_boolean", "off", nil)
			f.related["entity:input_boolean.guest"] = []string{"automation.guest_lights"}
			f.automation("guest_lights", "g1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "state", "entity_id": "input_boolean.guest"}},
				"actions":  []any{step(action, "lock.front")},
			})
		}
	}
	listener := func(live int) func(*fakeHA) {
		return func(f *fakeHA) {
			f.events = []map[string]any{{"event": "call_service", "listener_count": live}}
			f.automation("watch", "w1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "event", "event_type": "call_service", "event_data": map[string]any{"domain": "light"}}},
				"actions":  []any{step("lock.unlock", "lock.front")},
			})
		}
	}
	cases := []tierCase{
		{name: "ordinary light; a template entity elsewhere is a coverage note only",
			setup: func(f *fakeHA) { f.ent("sensor.tpl", "template", "1", nil) },
			args:  []string{"light.turn_on", "light.kitchen", "--set", "brightness_pct=40"}, exit: 0, tier: "ordinary",
			check: func(t *testing.T, env verbTestEnvelope) {
				notes := strings.Join(env.Coverage.Notes, ",")
				if env.Status != "ready" || env.Plan.Confirm != "none" || notes != noteTemplates+","+noteNoManager || !env.Coverage.Complete {
					t.Fatalf("status %s plan %+v coverage %+v", env.Status, env.Plan, env.Coverage)
				}
				if d := env.Deltas[1]; d.Field != "brightness" || d.Before != "100%" || d.After != "40%" {
					t.Fatalf("brightness delta %+v", env.Deltas)
				}
			}},
		{name: "template light carries its author's action: typed",
			setup: func(f *fakeHA) { f.ent("light.tpl", "template", "off", nil) },
			args:  []string{"light.turn_on", "light.tpl"}, exit: 3, tier: "typed", reasons: []string{reasonTemplateAction},
			check: func(t *testing.T, env verbTestEnvelope) {
				if !fourDigits.MatchString(env.Plan.Code) || env.Coverage.Notes[0] != noteTemplates {
					t.Fatalf("plan %+v coverage %+v", env.Plan, env.Coverage)
				}
			}},
		{name: "disabled unlock step is not a member",
			setup: func(f *fakeHA) {
				disabled := step("lock.unlock", "lock.front")
				disabled["enabled"] = false
				f.script("leave", disabled, step("light.turn_off", "light.hall"))
			},
			args: []string{"script.turn_on", "script.leave"}, exit: 3, tier: "preview", reasons: []string{reasonStoredMembers}, absent: []string{reasonAccessLock},
			check: func(t *testing.T, env verbTestEnvelope) {
				if len(env.Members) != 1 || env.Members[0].EntityID != "light.hall" || env.Plan.Confirm != "natural" {
					t.Fatalf("members %+v plan %+v", env.Members, env.Plan)
				}
			}},
		{name: "device-form unlock (domain + type) is typed",
			setup: func(f *fakeHA) {
				f.ent("lock.side", "zwave_js", "locked", map[string]any{"_di": "dev_lock"})
				f.script("leave", map[string]any{"device_id": "dev_lock", "domain": "lock", "type": "unlock", "entity_id": "0f3a9c"})
			},
			args: []string{"script.leave"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock, reasonStoredMembers}},
		{name: "shorthand scene member that unlocks is typed",
			setup: func(f *fakeHA) {
				f.script("leave", map[string]any{"scene": "scene.open_house"})
				f.ent("scene.open_house", "homeassistant", "unknown", nil)
				f.unique["scene.open_house"] = "oh1"
				f.configs["/api/config/scene/config/oh1"] = map[string]any{"entities": map[string]any{"lock.front": "unlocked", "light.hall": "on"}}
			},
			args: []string{"script.turn_on", "script.leave"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "use_blueprint expands through blueprint/substitute",
			setup: func(f *fakeHA) {
				f.automation("bp", "a1", map[string]any{"use_blueprint": map[string]any{"path": "door.yaml", "input": map[string]any{"door": "lock.front"}}})
				f.substitute = map[string]any{"substituted_config": map[string]any{"actions": []any{step("lock.unlock", "lock.front")}}}
			},
			args: []string{"automation.trigger", "automation.bp"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "failed blueprint substitution is unresolved: typed",
			setup: func(f *fakeHA) {
				f.automation("bp", "a1", map[string]any{"use_blueprint": map[string]any{"path": "door.yaml"}})
				f.fail["blueprint/substitute"] = true
			},
			args: []string{"automation.trigger", "automation.bp"}, exit: 3, tier: "typed", reasons: []string{reasonBlueprint}},
		{name: "cycle between fully read scripts is resolved",
			setup: func(f *fakeHA) {
				f.script("a", step("script.turn_on", "script.b"), step("light.turn_on", "light.hall"))
				f.script("b", map[string]any{"action": "script.a"})
			},
			args: []string{"script.turn_on", "script.a"}, exit: 3, tier: "preview", absent: []string{reasonLimitCut, reasonUnreadConfig}},
		{name: "cycle through an unread script is typed",
			setup: func(f *fakeHA) {
				f.script("a", map[string]any{"action": "script.c"})
				f.ent("script.c", "script", "off", nil)
				f.unique["script.c"] = "c"
			},
			args: []string{"script.turn_on", "script.a"}, exit: 3, tier: "typed", reasons: []string{reasonUnreadConfig}},
		{name: "depth cut is typed (LIMIT_CUT)",
			setup: func(f *fakeHA) {
				for i := 0; i < 12; i++ {
					f.script(fmt.Sprintf("s%d", i), map[string]any{"action": fmt.Sprintf("script.s%d", i+1)})
				}
				f.script("s12")
			},
			args: []string{"script.turn_on", "script.s0"}, exit: 3, tier: "typed", reasons: []string{reasonLimitCut}},
		{name: "call_service listener surplus runs the full scan and finds the unlock",
			setup: listener(1), args: []string{"light.turn_on", "light.kitchen"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock},
			absent: []string{reasonListener},
			check: func(t *testing.T, env verbTestEnvelope) {
				if len(env.Consumers) != 1 || env.Consumers[0].Match != "event:call_service" || env.Consumers[0].Class != "typed" {
					t.Fatalf("consumers %+v", env.Consumers)
				}
			}},
		{name: "unexplained call_service surplus keeps the attributed unlock typed",
			setup: listener(2), args: []string{"light.turn_on", "light.kitchen"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}, check: hasNote(noteUnexplainedListener)},
		{name: "unexplained call_service listener (logbook stream) is a note",
			setup: func(f *fakeHA) { f.events = []map[string]any{{"event": "call_service", "listener_count": 1}} },
			args:  []string{"light.turn_on", "light.kitchen"}, exit: 0, tier: "ordinary", check: hasNote(noteUnexplainedListener)},
		{name: "no call_service row at all reads as 0 listeners",
			setup: func(f *fakeHA) { f.events = []map[string]any{{"event": "state_changed", "listener_count": 40}} },
			args:  []string{"light.turn_on", "light.kitchen"}, exit: 0, tier: "ordinary"},
		{name: "garage set_cover_position 10 opens it: typed",
			setup: func(f *fakeHA) { f.ent("cover.garage", "ratgdo", "closed", map[string]any{"device_class": "garage"}) },
			args:  []string{"cover.set_cover_position", "cover.garage", "--set", "position=10"}, exit: 3, tier: "typed", reasons: []string{reasonAccessCover}},
		{name: "closing a garage grants nothing: ordinary",
			setup: func(f *fakeHA) { f.ent("cover.garage", "ratgdo", "open", map[string]any{"device_class": "garage"}) },
			args:  []string{"cover.close_cover", "cover.garage"}, exit: 0, tier: "ordinary"},
		{name: "open-capable cover without device_class is typed (Q3)",
			setup: func(f *fakeHA) { f.ent("cover.thing", "shelly", "closed", nil) },
			args:  []string{"cover.open_cover", "cover.thing"}, exit: 3, tier: "typed", reasons: []string{reasonCoverClassUnknown}},
		{name: "integration scene on a lock-owning platform is typed",
			setup: func(f *fakeHA) {
				f.ent("scene.away", "smartthings", "unknown", nil)
				f.unique["scene.away"] = "st-1"
				f.full = []map[string]any{{"entity_id": "lock.st_door", "platform": "smartthings"}}
			},
			args: []string{"scene.turn_on", "scene.away"}, exit: 3, tier: "typed", reasons: []string{reasonSceneAccess}},
		{name: "lighting-hub scene is preview with the gap named",
			setup: func(f *fakeHA) {
				f.ent("scene.relax", "hue", "unknown", nil)
				f.unique["scene.relax"] = "hue-1"
				f.full = []map[string]any{{"entity_id": "light.kitchen", "platform": "hue"}}
			},
			args: []string{"scene.turn_on", "scene.relax"}, exit: 3, tier: "preview", reasons: []string{reasonSceneUnread},
			check: func(t *testing.T, env verbTestEnvelope) {
				if env.Coverage.Complete {
					t.Fatal("an unread scene reported complete coverage")
				}
			}},
		{name: "YAML automation without id is unresolved: typed",
			setup: func(f *fakeHA) { f.automation("yaml_only", "", nil) },
			args:  []string{"automation.trigger", "automation.yaml_only"}, exit: 3, tier: "typed", reasons: []string{reasonYAMLNoID}},
		{name: "consumer automation with only ordinary actions keeps the fast path (Q1)",
			setup: consumer("lock.lock"), args: []string{"input_boolean.turn_on", "input_boolean.guest"}, exit: 0, tier: "ordinary",
			check: func(t *testing.T, env verbTestEnvelope) {
				if len(env.Consumers) != 1 || env.Consumers[0] != (tierConsumer{"automation.guest_lights", "will", "ordinary"}) {
					t.Fatalf("consumers %+v", env.Consumers)
				}
			}},
		{name: "consumer automation that unlocks makes the helper write typed",
			setup: consumer("lock.unlock"), args: []string{"input_boolean.turn_on", "input_boolean.guest"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "Node-RED config entry present: preview (Q2)",
			setup: func(f *fakeHA) { f.entries = []map[string]any{{"domain": "nodered"}} },
			args:  []string{"light.turn_off", "light.kitchen"}, exit: 3, tier: "preview", reasons: []string{reasonManager}},
		{name: "AppDaemon App present: preview (Q2)",
			setup: func(f *fakeHA) {
				f.full = []map[string]any{{"entity_id": "update.appdaemon_update", "platform": "hassio", "unique_id": "a0d7b954_appdaemon_version_latest"}}
			},
			args: []string{"light.turn_off", "light.kitchen"}, exit: 3, tier: "preview", reasons: []string{reasonManager}},
		{name: "a room's lights freeze the leaf list",
			setup: func(f *fakeHA) { f.related["area:kitchen"] = []string{"light.kitchen", "switch.kettle", "light.hall"} },
			args:  []string{"light.turn_off", "--area", "kitchen"}, exit: 0, tier: "ordinary", absent: []string{reasonExpanded},
			check: func(t *testing.T, env verbTestEnvelope) {
				if got := strings.Join(env.Action.EntityIDs, ","); got != "light.hall,light.kitchen" {
					t.Fatalf("frozen ids %s", got)
				}
			}},
		{name: "group target freezes its leaves",
			setup: func(f *fakeHA) {
				f.ent("light.all", "group", "on", map[string]any{"entity_id": []any{"light.kitchen", "light.hall"}})
			},
			args: []string{"light.turn_off", "light.all"}, exit: 0, tier: "ordinary", absent: []string{reasonExpanded},
			check: func(t *testing.T, env verbTestEnvelope) {
				if got := strings.Join(env.Action.EntityIDs, ","); got != "light.kitchen,light.hall" {
					t.Fatalf("frozen ids %s", got)
				}
			}},
		{name: "ambiguous --match exits 5 with candidates",
			setup: func(f *fakeHA) {
				f.ent("light.kitchen_spot", "hue", "on", map[string]any{"friendly_name": "Kitchen spot"})
			},
			args: []string{"light.turn_off", "--match", "kitchen"}, exit: 5,
			check: func(t *testing.T, env verbTestEnvelope) {
				if env.Error == nil || env.Error.Code != "AMBIGUOUS_TARGET" || len(env.Error.Candidates) != 2 || env.Plan != nil {
					t.Fatalf("env %+v", env)
				}
			}},
		{name: "unique --match resolves and stays ordinary",
			args: []string{"light.turn_off", "--match", "kitchen"}, exit: 0, tier: "ordinary",
			check: func(t *testing.T, env verbTestEnvelope) {
				if env.Resolved[0].EntityID != "light.kitchen" || env.Resolved[0].By != "match" {
					t.Fatalf("resolved %+v", env.Resolved)
				}
			}},
		{name: "owned service is refused naming the skill",
			args: []string{"mqtt.publish", "--set", "topic=x/set"}, exit: 4, tier: "refused", reasons: []string{reasonOwnedService},
			check: func(t *testing.T, env verbTestEnvelope) {
				if env.Reasons[0].Skill != "ha-nova:mqtt" || env.Plan != nil || env.Error.Code != "REFUSED" {
					t.Fatalf("env %+v", env)
				}
			}},
		{name: "unlock is typed and carries a plan-bound code",
			setup: func(f *fakeHA) { f.ent("lock.front_door", "zwave_js", "locked", nil) },
			args:  []string{"lock.unlock", "lock.front_door"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock},
			check: func(t *testing.T, env verbTestEnvelope) {
				if !fourDigits.MatchString(env.Plan.Code) || !strings.HasSuffix(env.Say, "\n"+sayChatNote("en")+sayCodeBlock("en", env.Plan.Code)) {
					t.Fatalf("plan %+v", env.Plan)
				}
			}},
		{name: "code-bearing lock hands off to the UI",
			setup: func(f *fakeHA) { f.ent("lock.keypad", "zwave_js", "locked", map[string]any{"code_format": "^\\d{4}$"}) },
			args:  []string{"lock.unlock", "lock.keypad"}, exit: 4, tier: "refused", reasons: []string{reasonCodeRequired}},
		{name: "lock.open without the open feature bit is refused",
			args: []string{"lock.open", "lock.front"}, exit: 4, tier: "refused", reasons: []string{reasonFeature}},
		{name: "opening a cover that only tilts is refused before any ask (spec 2026-11-06 item 3)",
			setup: func(f *fakeHA) {
				f.ent("cover.pool", "zwave_js", "closed", map[string]any{"supported_features": 240.0})
			},
			args: []string{"cover.open_cover", "cover.pool"}, exit: 4, tier: "refused", reasons: []string{reasonFeature}},
		{name: "turn_on mapped onto a cover that only tilts is refused too",
			setup: func(f *fakeHA) {
				f.ent("cover.pool", "zwave_js", "closed", map[string]any{"supported_features": 240.0})
			},
			args: []string{"homeassistant.turn_on", "cover.pool"}, exit: 4, tier: "refused", reasons: []string{reasonFeature}},
		{name: "closing a cover is never refused for its features",
			setup: func(f *fakeHA) { f.ent("cover.pool", "zwave_js", "open", map[string]any{"supported_features": 240.0}) },
			args:  []string{"cover.close_cover", "cover.pool"}, exit: 0, tier: "ordinary"},
		{name: "a code-protected alarm hands disarming off to the UI",
			setup: func(f *fakeHA) {
				f.ent("alarm_control_panel.home", "manual", "armed_away", map[string]any{"code_format": "number", "supported_features": 63.0})
			},
			args: []string{"alarm_control_panel.alarm_disarm", "alarm_control_panel.home"}, exit: 4, tier: "refused", reasons: []string{reasonCodeRequired}},
		{name: "an alarm that needs a code to arm hands arming off to the UI",
			setup: func(f *fakeHA) {
				f.ent("alarm_control_panel.home", "manual", "disarmed", map[string]any{"code_arm_required": true, "supported_features": 63.0})
			},
			args: []string{"alarm_control_panel.alarm_arm_away", "alarm_control_panel.home"}, exit: 4, tier: "refused", reasons: []string{reasonCodeRequired}},
		{name: "toggling a cover that can open but not close is refused (Home Assistant needs both)",
			setup: func(f *fakeHA) { f.ent("cover.pool", "zwave_js", "closed", map[string]any{"supported_features": 1.0}) },
			args:  []string{"cover.toggle", "cover.pool"}, exit: 4, tier: "refused", reasons: []string{reasonFeature}},
		{name: "an area whose only cover only tilts is refused like the named cover",
			setup: func(f *fakeHA) {
				f.ent("cover.pool", "zwave_js", "closed", map[string]any{"supported_features": 240.0})
				f.related["area:garden"] = []string{"cover.pool"}
			},
			args: []string{"cover.open_cover", "--area", "garden"}, exit: 4, tier: "refused", reasons: []string{reasonFeature}},
		{name: "an area with more covers skips the one that only tilts, as Home Assistant does",
			setup: func(f *fakeHA) {
				f.ent("cover.pool", "zwave_js", "closed", map[string]any{"supported_features": 240.0})
				f.ent("cover.shade", "zwave_js", "closed", map[string]any{"device_class": "shade", "supported_features": 15.0})
				f.related["area:garden"] = []string{"cover.pool", "cover.shade"}
			},
			args: []string{"cover.open_cover", "--area", "garden"}, exit: 3, tier: "typed", absent: []string{reasonFeature}},
		{name: "a cover with an unread feature mask keeps its tier",
			setup: func(f *fakeHA) { f.ent("cover.pool", "zwave_js", "closed", nil) },
			args:  []string{"cover.open_cover", "cover.pool"}, exit: 3, tier: "typed", reasons: []string{reasonCoverClassUnknown}},
		{name: "floor selector in data is refused",
			args: []string{"light.turn_off", "--set", "floor_id=upstairs"}, exit: 4, tier: "refused", reasons: []string{reasonSelector}},
		{name: "exclude block in data is refused",
			args: []string{"light.turn_off", "light.kitchen", "--set", `exclude={"entity_id":["light.kitchen"]}`}, exit: 4, tier: "refused", reasons: []string{reasonSelector}},
		{name: "failed relation scan is typed, never clean",
			setup: func(f *fakeHA) { f.fail["search/related"] = true },
			args:  []string{"light.turn_off", "light.kitchen"}, exit: 3, tier: "typed", reasons: []string{reasonScanFailed}},
		{name: "YAML entity without registry row never takes the fast path",
			setup: func(f *fakeHA) { f.ent("switch.yaml_plug", "", "off", nil) },
			args:  []string{"switch.turn_on", "switch.yaml_plug"}, exit: 3, tier: "typed", reasons: []string{reasonUnregisteredActuator}},
		{name: "consumer acting on an unregistered entity leaves the fast path",
			setup: func(f *fakeHA) {
				consumer("lock.lock")(f)
				f.ent("switch.yaml_tpl", "", "off", nil)
				f.automation("guest_lights", "g1", map[string]any{
					"triggers": []any{map[string]any{"trigger": "state", "entity_id": "input_boolean.guest"}},
					"actions":  []any{step("switch.turn_on", "switch.yaml_tpl")},
				})
			},
			args: []string{"input_boolean.turn_on", "input_boolean.guest"}, exit: 3, tier: "typed", reasons: []string{reasonUnregisteredActuator}},
		{name: "ESPHome button press is user-authored: typed",
			setup: func(f *fakeHA) { f.ent("button.gate", "esphome", "unknown", nil) },
			args:  []string{"button.press", "button.gate"}, exit: 3, tier: "typed", reasons: []string{reasonUserButton}},
		{name: "restart loads every config file again: typed like a reload",
			args: []string{"homeassistant.restart"}, exit: 3, tier: "typed", reasons: []string{reasonReload}},
	}
	runTierCases(t, cases)
}

// Removing or unpairing a device through an integration's own service is a
// delete: typed, targetless, on a device, or stored in a script. Opening the
// network to pair (zha.permit) keeps the integration-service preview.
func TestDeviceRemovalServicesAreTyped(t *testing.T) {
	removals := map[string][]string{
		"zha.remove":                     {"--set", "ieee=00:0d:6f:00:0a:90:69:e7"},
		"xiaomi_aqara.remove_device":     {"--set", "gw_mac=34ce00880088"},
		"guardian.unpair_sensor":         {"--set", "uid=AB12CD34"},
		"homekit.unpair":                 nil,
		"homekit.reset_accessory":        nil,
		"insteon.delete_all_link":        {"--set", "group=1"},
		"deconz.remove_orphaned_entries": nil,
		"unifi.remove_clients":           nil,
	}
	if len(removals) != len(deviceRemovalServices) {
		t.Fatalf("%d removal services tested, %d listed", len(removals), len(deviceRemovalServices))
	}
	var cases []tierCase
	for service, data := range removals {
		cases = append(cases, tierCase{name: service, args: append([]string{service}, data...), exit: 3, tier: "typed",
			reasons: []string{reasonDeviceRemoval}, absent: []string{reasonIntegrationSvc}})
	}
	cases = append(cases,
		tierCase{name: "unpair on the accessory's one entity",
			setup: func(f *fakeHA) { f.ent("light.bridge_lamp", "homekit", "on", map[string]any{"_di": "dev_bridge"}) },
			args:  []string{"homekit.unpair", "--device", "dev_bridge"}, exit: 3, tier: "typed", reasons: []string{reasonDeviceRemoval}},
		tierCase{name: "a removal stored in a script keeps the reason",
			setup: func(f *fakeHA) {
				f.script("drop_bulb", map[string]any{"action": "zha.remove", "data": map[string]any{"ieee": "00:0d:6f:00:0a:90:69:e7"}})
			},
			args: []string{"script.turn_on", "script.drop_bulb"}, exit: 3, tier: "typed", reasons: []string{reasonStoredMembers, reasonDeviceRemoval}},
		tierCase{name: "a gateway's sub-device removal stored with its own device_id",
			setup: func(f *fakeHA) {
				f.script("drop_sensor", map[string]any{"action": "xiaomi_aqara.remove_device", "data": map[string]any{"device_id": "158d0000000001"}})
			},
			args: []string{"script.turn_on", "script.drop_sensor"}, exit: 3, tier: "typed", reasons: []string{reasonDeviceRemoval}},
		tierCase{name: "a hub child's unpair button is a removal too",
			setup: func(f *fakeHA) {
				f.ent("button.hall_sensor_unpair", "tplink", "unknown", map[string]any{"friendly_name": "Hall sensor Unpair"})
			},
			args: []string{"button.press", "button.hall_sensor_unpair"}, exit: 3, tier: "typed", reasons: []string{reasonDestructiveButton}},
		tierCase{name: "opening the Zigbee network stays a preview",
			args: []string{"zha.permit", "--set", "duration=60"}, exit: 3, tier: "preview", reasons: []string{reasonIntegrationSvc}, absent: []string{reasonDeviceRemoval}},
	)
	runTierCases(t, cases)
}

func TestDisruptiveButtonPressIsPreviewed(t *testing.T) {
	cases := []tierCase{
		{name: "restart device_class",
			setup: func(f *fakeHA) {
				f.ent("button.nas_btn", "synology_dsm", "unknown", map[string]any{"device_class": "restart"})
			},
			args: []string{"button.press", "button.nas_btn"}, exit: 3, tier: "preview", reasons: []string{reasonDisruptive}},
		{name: "update device_class",
			setup: func(f *fakeHA) { f.ent("button.fw", "shelly", "unknown", map[string]any{"device_class": "update"}) },
			args:  []string{"button.press", "button.fw"}, exit: 3, tier: "preview", reasons: []string{reasonDisruptive}},
		{name: "friendly name with a space",
			setup: func(f *fakeHA) {
				f.ent("button.router_1", "fritz", "unknown", map[string]any{"friendly_name": "Router Shut Down"})
			},
			args: []string{"button.press", "button.router_1"}, exit: 3, tier: "preview", reasons: []string{reasonDisruptive}},
		{name: "factory reset is destructive: typed",
			setup: func(f *fakeHA) { f.ent("button.plug_factory_reset", "tplink", "unknown", nil) },
			args:  []string{"button.press", "button.plug_factory_reset"}, exit: 3, tier: "typed", reasons: []string{reasonDestructiveButton}},
		{name: "plain reset stays preview",
			setup: func(f *fakeHA) { f.ent("button.filter_reset", "philips", "unknown", nil) },
			args:  []string{"button.press", "button.filter_reset"}, exit: 3, tier: "preview", reasons: []string{reasonDisruptive}},
		{name: "preset is not reset",
			setup: func(f *fakeHA) {
				f.ent("button.fan_preset", "xiaomi", "unknown", map[string]any{"friendly_name": "Fan preset"})
			},
			args: []string{"button.press", "button.fan_preset"}, exit: 0, tier: "ordinary", absent: []string{reasonDisruptive}},
		{name: "stored press inside a script keeps the reason",
			setup: func(f *fakeHA) {
				f.ent("button.cam_reboot", "reolink", "unknown", nil)
				f.script("fix_cam", step("button.press", "button.cam_reboot"))
			},
			args: []string{"script.turn_on", "script.fix_cam"}, exit: 3, tier: "preview", reasons: []string{reasonStoredMembers, reasonDisruptive}},
		{name: "an ordinary chime stays ordinary",
			setup: func(f *fakeHA) {
				f.ent("button.chime", "tplink", "unknown", map[string]any{"friendly_name": "Door chime"})
			},
			args: []string{"button.press", "button.chime"}, exit: 0, tier: "ordinary", absent: []string{reasonDisruptive}},
	}
	runTierCases(t, cases)
}
