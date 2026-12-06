package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Opening and closing a Zigbee network (docs/work/2026-11-30-radio-pairing-spec.md, D1/D5).

const permitTopic = "topic=zigbee2mqtt/bridge/request/permit_join"

// joinUnlocks: an automation that unlocks the front door on each event of type.
func joinUnlocks(eventType string) func(*fakeHA) {
	return func(f *fakeHA) {
		f.automation("join_unlock", "j1", map[string]any{
			"triggers": []any{map[string]any{"trigger": "event", "event_type": eventType}},
			"actions":  []any{step("lock.unlock", "lock.front")},
		})
	}
}

// mqttUnlocks: an automation that unlocks the front door on an MQTT topic.
func mqttUnlocks(topic string) func(*fakeHA) {
	return func(f *fakeHA) {
		f.automation("mqtt_unlock", "m1", map[string]any{
			"triggers": []any{map[string]any{"trigger": "mqtt", "topic": topic}},
			"actions":  []any{step("lock.unlock", "lock.front")},
		})
	}
}

// unlocksOnHall: an automation that unlocks the front door when the hall
// light turns on, a trigger no join touches.
func unlocksOnHall(f *fakeHA) {
	f.ent("light.hall", "hue", "off", nil)
	f.automation("hall_unlock", "h1", map[string]any{
		"triggers": []any{map[string]any{"trigger": "state", "entity_id": "light.hall", "to": "on"}},
		"actions":  []any{step("lock.unlock", "lock.front")},
	})
}

func saysAll(parts ...string) func(*testing.T, verbTestEnvelope) {
	return func(t *testing.T, env verbTestEnvelope) {
		for _, part := range parts {
			if !strings.Contains(env.Say, part) {
				t.Errorf("say %q lacks %q", env.Say, part)
			}
		}
	}
}

func z2m(payload string, extra ...string) []string {
	return append([]string{"mqtt.publish", "--skill", "ha-nova:mqtt", "--set", permitTopic, "--set", "payload=" + payload}, extra...)
}

func TestZigbeeJoinTiers(t *testing.T) {
	runTierCases(t, []tierCase{
		{name: "ZHA open is a preview", args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview",
			reasons: []string{reasonZigbeeJoin}, absent: []string{reasonIntegrationSvc}},
		{name: "ZHA open through a router", args: []string{"zha.permit", "--set", "duration=254", "--set", "ieee=00:0d:6f:00:0a:90:69:e7"}, exit: 3, tier: "preview",
			reasons: []string{reasonZigbeeJoin}, check: saysAll("let new devices join Zigbee through", "00:0d:6f:00:0a:90:69:e7", "254 seconds", "Any Zigbee device in pairing mode nearby can join until it closes")},
		{name: "ZHA open says how long", args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview",
			check: saysAll("let new devices join the Zigbee network for 120 seconds")},
		{name: "ZHA close is ordinary", args: []string{"zha.permit", "--set", "duration=0"}, exit: 0, tier: "ordinary"},
		{name: "ZHA install code goes to the Home Assistant UI",
			args: []string{"zha.permit", "--set", "duration=60", "--set", "source_ieee=00:0d:6f:00:0a:90:69:e7", "--set", "install_code=11223344556677884AF7"},
			exit: 4, tier: "refused", reasons: []string{reasonCodeRequired}},
		{name: "ZHA QR code goes to the Home Assistant UI", args: []string{"zha.permit", "--set", "qr_code=Z:283C01;I:A60E"}, exit: 4, tier: "refused", reasons: []string{reasonCodeRequired}},
		{name: "an automation on a joining device that unlocks: typed", setup: joinUnlocks("device_registry_updated"),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "any automation that unlocks makes the open typed, whatever its trigger", setup: unlocksOnHall,
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "closing stays ordinary in a home whose automation unlocks", setup: unlocksOnHall,
			args: []string{"zha.permit", "--set", "duration=0"}, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a script that unlocks makes the open typed", setup: func(f *fakeHA) {
			f.script("door", step("lock.unlock", "lock.front"))
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a disabled automation that unlocks keeps the preview", setup: func(f *fakeHA) {
			unlocksOnHall(f)
			f.states["automation.hall_unlock"]["state"] = "off"
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a disabled automation still running before an unlock is typed", setup: func(f *fakeHA) {
			unlocksOnHall(f)
			f.states["automation.hall_unlock"]["state"] = "off"
			f.states["automation.hall_unlock"]["attributes"].(map[string]any)["current"] = 1.0
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an automation that only switches a light keeps the preview", setup: func(f *fakeHA) {
			f.ent("light.hall", "hue", "on", nil)
			f.automation("hall_light", "l1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "event", "event_type": "device_registry_updated"}},
				"actions":  []any{step("light.turn_off", "light.hall")},
			})
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "an automation that only switches a light keeps the close ordinary", setup: func(f *fakeHA) {
			f.ent("light.hall", "hue", "on", nil)
			f.automation("hall_light", "l1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "state", "entity_id": "light.hall"}},
				"actions":  []any{step("light.turn_off", "light.hall")},
			})
		}, args: []string{"zha.permit", "--set", "duration=0"}, exit: 0, tier: "ordinary"},
		{name: "a script that only notifies keeps the close ordinary", setup: func(f *fakeHA) {
			f.script("note", map[string]any{"action": "persistent_notification.create", "data": map[string]any{"message": "hi"}})
		}, args: []string{"zha.permit", "--set", "duration=0"}, exit: 0, tier: "ordinary"},
		{name: "an off automation started by hand before sealing is typed",
			setup: func(f *fakeHA) {
				unlocksOnHall(f)
				f.states["automation.hall_unlock"]["state"] = "off"
				reads := 0
				f.extra = func(_ string, p map[string]any) (any, bool) {
					if p["path"] == "/api/states" {
						if reads++; reads > 1 {
							f.states["automation.hall_unlock"]["attributes"].(map[string]any)["current"] = 1.0
						}
					}
					return nil, false
				}
			},
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonListener}},
		{name: "an unreadable automation is typed",
			setup: func(f *fakeHA) {
				joinUnlocks("device_registry_updated")(f)
				f.fail["/api/config/automation/config/j1"] = true
			},
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed"},
		{name: "more scripts than the read budget is typed", setup: func(f *fakeHA) {
			for i := range tierMaxConsumers + 1 {
				f.script(fmt.Sprintf("s%d", i), step("light.turn_on", "light.hall"))
			}
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonLimitCut}},
		{name: "an automation reloaded before sealing is typed",
			setup: func(f *fakeHA) {
				f.ent("light.hall", "hue", "on", nil)
				f.automation("quiet", "q1", map[string]any{
					"triggers": []any{map[string]any{"trigger": "state", "entity_id": "light.hall"}},
					"actions":  []any{step("light.turn_off", "light.hall")},
				})
				reads := 0
				f.extra = func(_ string, p map[string]any) (any, bool) {
					if p["path"] == "/api/states" {
						if reads++; reads > 1 {
							f.states["automation.quiet"]["last_changed"] = "2026-12-02T12:00:00+00:00"
						}
					}
					return nil, false
				}
			},
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonListener}},
		{name: "a script that opens the network keeps the preview", setup: func(f *fakeHA) {
			f.script("pair", map[string]any{"action": "zha.permit", "data": map[string]any{"duration": 60.0}})
		}, args: []string{"script.turn_on", "script.pair"}, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a script that opens the network meets the unlock too", setup: func(f *fakeHA) {
			joinUnlocks("device_registry_updated")(f)
			f.script("pair", map[string]any{"action": "zha.permit", "data": map[string]any{"duration": 60.0}})
		}, args: []string{"script.turn_on", "script.pair"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},

		{name: "Zigbee2MQTT open is a preview", args: z2m(`{"time": 120}`), exit: 3, tier: "preview",
			reasons: []string{reasonZigbeeJoin}, absent: []string{reasonOwnedTypedMember}},
		{name: "Zigbee2MQTT open through a router", args: z2m(`{"time":120,"device":"Kitchen plug"}`), exit: 3, tier: "preview"},
		{name: "Zigbee2MQTT close is ordinary", args: z2m(`{"time":0}`), exit: 0, tier: "ordinary"},
		{name: "Zigbee2MQTT close with retain false", args: z2m(`{"time":0}`, "--set", "retain=false"), exit: 0, tier: "ordinary"},
		{name: "an MQTT trigger on the bridge that unlocks makes the open typed", setup: mqttUnlocks("zigbee2mqtt/#"),
			args: z2m(`{"time":120}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an MQTT trigger on discovery that unlocks keeps the close ordinary", setup: mqttUnlocks("homeassistant/+/+/config"),
			args: z2m(`{"time":0}`), exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "an MQTT trigger on a wildcard counts", setup: mqttUnlocks("+/bridge/event"),
			args: z2m(`{"time":120}`), exit: 3, tier: "typed"},
		{name: "an MQTT trigger on any topic counts: the discovery prefix is configurable", setup: mqttUnlocks("garage/door/state"),
			args: z2m(`{"time":120}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an automation on the bridge's permit-join switch that unlocks makes the close typed", setup: func(f *fakeHA) {
			f.ent("switch.zigbee2mqtt_bridge_permit_join", "mqtt", "on", nil)
			f.full = append(f.full, map[string]any{"entity_id": "switch.zigbee2mqtt_bridge_permit_join", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_zigbee2mqtt"})
			unlocksOn("switch.zigbee2mqtt_bridge_permit_join")(f)
		}, args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an automation on the permit-join countdown that unlocks makes the close typed", setup: func(f *fakeHA) {
			f.ent("sensor.zigbee2mqtt_bridge_permit_join_timeout", "mqtt", "40", nil)
			f.full = append(f.full, map[string]any{"entity_id": "sensor.zigbee2mqtt_bridge_permit_join_timeout", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_timeout_zigbee2mqtt"})
			unlocksOn("sensor.zigbee2mqtt_bridge_permit_join_timeout")(f)
		}, args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an MQTT trigger on the bridge's topics that unlocks makes the close typed", setup: mqttUnlocks("zigbee2mqtt/bridge/#"),
			args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an MQTT trigger on every topic that unlocks makes the close typed", setup: mqttUnlocks("#"),
			args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an MQTT trigger on a wildcard bridge topic that unlocks makes the close typed", setup: mqttUnlocks("+/bridge/info"),
			args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a templated MQTT trigger that unlocks makes the close typed", setup: mqttUnlocks("{{ states('input_text.topic') }}"),
			args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an MQTT trigger on another device's topic that unlocks keeps the close ordinary", setup: mqttUnlocks("zigbee2mqtt/garage door"),
			args: z2m(`{"time":0}`), exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "an MQTT trigger on the bridge that only switches a light keeps the close ordinary", setup: func(f *fakeHA) {
			f.ent("light.hall", "hue", "on", nil)
			f.automation("bridge_light", "b1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "mqtt", "topic": "zigbee2mqtt/bridge/info"}},
				"actions":  []any{step("light.turn_off", "light.hall")},
			})
		}, args: z2m(`{"time":0}`), exit: 0, tier: "ordinary"},
		{name: "a Zigbee2MQTT close with an automation it can't read is typed", setup: func(f *fakeHA) {
			joinUnlocks("device_registry_updated")(f)
			f.fail["automation/config automation.join_unlock"] = true // the census reads what Home Assistant loaded
		}, args: z2m(`{"time":0}`), exit: 3, tier: "typed"},
		{name: "a Zigbee2MQTT close in a home of 150 automations stays ordinary", setup: func(f *fakeHA) {
			unlocksOnHall(f)
			f.ent("light.hall_2", "hue", "on", nil)
			for i := range 150 {
				f.automation(fmt.Sprintf("light_%03d", i), fmt.Sprintf("l%03d", i), map[string]any{
					"triggers": []any{map[string]any{"trigger": "state", "entity_id": "light.hall_2"}},
					"actions":  []any{step("light.turn_off", "light.hall_2")},
				})
			}
		}, args: z2m(`{"time":0}`), exit: 0, tier: "ordinary"},
		{name: "an automation on the bridge's permit-join switch that unlocks makes the open typed", setup: func(f *fakeHA) {
			f.ent("switch.zigbee2mqtt_bridge_permit_join", "mqtt", "off", nil)
			f.full = append(f.full, map[string]any{"entity_id": "switch.zigbee2mqtt_bridge_permit_join", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_zigbee2mqtt"})
			unlocksOn("switch.zigbee2mqtt_bridge_permit_join")(f)
		}, args: z2m(`{"time":120}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a ZHA close stays ordinary when every automation is unreadable", setup: func(f *fakeHA) {
			joinUnlocks("device_registry_updated")(f)
			f.fail["/api/config/automation/config/j1"] = true
		}, args: []string{"zha.permit", "--set", "duration=0"}, exit: 0, tier: "ordinary"},
		{name: "an automation that unlocks makes a Zigbee2MQTT open typed, whatever its trigger", setup: unlocksOnHall,
			args: z2m(`{"time":120}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a script that opens Zigbee2MQTT stays typed", setup: func(f *fakeHA) {
			f.script("pair", map[string]any{"action": "mqtt.publish", "data": map[string]any{"topic": zigbeePermitTopic, "payload": `{"time":60}`}})
		}, args: []string{"script.turn_on", "script.pair"}, exit: 3, tier: "typed", reasons: []string{reasonOwnedTypedMember}},
		{name: "an MQTT automation that unlocks makes a ZHA open typed too", setup: mqttUnlocks("zigbee2mqtt/#"),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "any other bridge request stays typed",
			args: []string{"mqtt.publish", "--skill", "ha-nova:mqtt", "--set", "topic=zigbee2mqtt/bridge/request/device/remove", "--set", `payload={"id":"Hall sensor"}`},
			exit: 3, tier: "typed", reasons: []string{reasonOwnedTypedMember}},
		{name: "permit_join on another base topic stays typed",
			args: []string{"mqtt.publish", "--skill", "ha-nova:mqtt", "--set", "topic=z2m/bridge/request/permit_join", "--set", `payload={"time":120}`},
			exit: 3, tier: "typed", reasons: []string{reasonOwnedTypedMember}},
	})
}

// "Close it" while the window is open (a real home, 2026-12-03): a typed
// close re-ran the whole-home check at apply, and the open window's own
// bridge entities and a running automation drifted it (PLAN_DRIFT, nothing
// sent). In a home whose automation unlocks on something a close doesn't
// set off, the open asks; the close plans ordinary and its apply sends the
// close once without an ask while those entities keep moving.
func TestZigbeeCloseWhileOpenSendsAtOnce(t *testing.T) {
	f := newFakeHA()
	unlocksOnHall(f)
	f.ent("switch.zigbee2mqtt_bridge_permit_join", "mqtt", "on", nil)
	f.ent("sensor.zigbee2mqtt_bridge_permit_join_timeout", "mqtt", "58", nil)
	f.full = append(f.full, map[string]any{"entity_id": "switch.zigbee2mqtt_bridge_permit_join", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_zigbee2mqtt"})
	f.full = append(f.full, map[string]any{"entity_id": "sensor.zigbee2mqtt_bridge_permit_join_timeout", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_timeout_zigbee2mqtt"})
	g := &fakeGate{}
	h := gatedHarness(t, f, g)
	if open := h.plan(z2m(`{"time":120}`)...); open.Tier != "typed" {
		t.Fatalf("open: tier %s reasons %s", open.Tier, reasonCodes(open))
	}
	plan := h.plan(z2m(`{"time":0}`)...)
	if plan.Tier != "ordinary" || len(plan.Reasons) != 0 {
		t.Fatalf("close: tier %s reasons %s", plan.Tier, reasonCodes(plan))
	}
	f.states["sensor.zigbee2mqtt_bridge_permit_join_timeout"]["state"] = "31"
	f.states["automation.hall_unlock"]["attributes"].(map[string]any)["current"] = 1.0
	f.states["automation.hall_unlock"]["last_changed"] = "2026-12-03T11:00:00+00:00"
	exit, env := h.run(runApplyCommand, "--plan", plan.Plan.ID)
	asks, _, sends := g.snapshot()
	if exit != verbExitOK || env.Error != nil || len(asks) != 0 || len(sends) != 1 || !strings.Contains(sends[0].key, `{\"time\":0}`) {
		t.Fatalf("exit %d %+v asks %v sends %+v", exit, env.Error, asks, sends)
	}
}

// permitJoinSwitch: Zigbee2MQTT's permit-join switch as MQTT discovery
// registers it, on while the network is open.
func permitJoinSwitch(f *fakeHA) {
	f.ent("switch.zigbee2mqtt_bridge_permit_join", "mqtt", "on", nil)
	f.full = append(f.full, map[string]any{"entity_id": "switch.zigbee2mqtt_bridge_permit_join", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_zigbee2mqtt"})
}

// A close is typed only through what it sets off (decision A), with the
// precision of a light change: the permit-join entities' consumers as
// search/related lists them, MQTT triggers and waits on a topic the close
// publishes, waits that name a permit-join entity, and runs that start
// before sealing. A listener on every state change or event, a template
// trigger, and a wait on a computed id count as they count for a light
// change (TestZigbeeCloseMatchesALightChange).
func TestZigbeeCloseSetsOff(t *testing.T) {
	stateEvent := func(entity string) func(*fakeHA) {
		return func(f *fakeHA) {
			permitJoinSwitch(f)
			data := map[string]any{}
			if entity != "" {
				data["entity_id"] = entity
				f.related["entity:"+entity] = []string{"automation.event_unlock"} // Home Assistant indexes a literal event_data entity_id
			}
			f.automation("event_unlock", "e1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "event", "event_type": "state_changed", "event_data": data}},
				"actions":  []any{step("lock.unlock", "lock.front")},
			})
		}
	}
	runningScript := func(wait any) func(*fakeHA) {
		return func(f *fakeHA) {
			permitJoinSwitch(f)
			f.script("door_after", wait, step("lock.unlock", "lock.front"))
			f.states["script.door_after"]["state"] = "on"
		}
	}
	mqttTrigger := func(trigger map[string]any) func(*fakeHA) {
		return func(f *fakeHA) {
			f.automation("mqtt_unlock", "m1", map[string]any{"triggers": []any{trigger}, "actions": []any{step("lock.unlock", "lock.front")}})
		}
	}
	// beforeSealing: every state list after the census's own shows change.
	beforeSealing := func(change func(*fakeHA)) func(*fakeHA) {
		return func(f *fakeHA) {
			reads := 0
			f.extra = func(_ string, p map[string]any) (any, bool) {
				if p["path"] == "/api/states" {
					if reads++; reads > 1 {
						change(f)
					}
				}
				return nil, false
			}
		}
	}
	closing := z2m(`{"time":0}`)
	runTierCases(t, []tierCase{
		{name: "a state_changed trigger on the permit-join switch that unlocks makes the close typed", setup: stateEvent("switch.zigbee2mqtt_bridge_permit_join"),
			args: closing, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a state_changed trigger on every entity that unlocks keeps the close ordinary", setup: stateEvent(""),
			args: closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a state_changed trigger on another entity that unlocks keeps the close ordinary", setup: stateEvent("light.hall"),
			args: closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a running script that waits on the permit-join switch, then unlocks, makes the close typed",
			setup: runningScript(map[string]any{"wait_template": "{{ is_state('switch.zigbee2mqtt_bridge_permit_join', 'off') }}"}),
			args:  closing, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a running script that waits for the permit-join switch to turn off, then unlocks, makes the close typed",
			setup: runningScript(map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "state", "entity_id": "switch.zigbee2mqtt_bridge_permit_join", "to": "off"}}}),
			args:  closing, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a running script that waits on state_changed events, then unlocks, keeps the close ordinary",
			setup: runningScript(map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "event", "event_type": "state_changed"}}}),
			args:  closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a running script that waits on the bridge's answer, then unlocks, makes the close typed",
			setup: runningScript(map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "mqtt", "topic": "zigbee2mqtt/bridge/response/permit_join"}}}),
			args:  closing, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a running script that waits on the permit-join switch through a computed id, then unlocks, keeps the close ordinary",
			setup: runningScript(map[string]any{"wait_template": "{{ is_state('switch.' ~ 'zigbee2mqtt_bridge_permit_join', 'off') }}"}),
			args:  closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a template trigger that unlocks keeps the close ordinary", setup: func(f *fakeHA) {
			permitJoinSwitch(f)
			f.automation("computed_unlock", "c1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "template", "value_template": "{{ is_state('switch.' ~ 'zigbee2mqtt_bridge_permit_join', 'off') }}"}},
				"actions":  []any{step("lock.unlock", "lock.front")},
			})
		}, args: closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "an event trigger on every event that unlocks keeps the close ordinary", setup: func(f *fakeHA) {
			permitJoinSwitch(f)
			f.automation("any_event_unlock", "a1", map[string]any{
				"triggers": []any{map[string]any{"trigger": "event", "event_type": "*"}},
				"actions":  []any{step("lock.unlock", "lock.front")},
			})
		}, args: closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a running script that waits on every event, then unlocks, keeps the close ordinary",
			setup: runningScript(map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "event", "event_type": "*"}}}),
			args:  closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a running script that waits on something else keeps the close ordinary",
			setup: runningScript(map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "state", "entity_id": "light.hall", "to": "on"}}}),
			args:  closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "a running script the census can't read makes the close typed", setup: func(f *fakeHA) {
			f.ent("script.ghost", "script", "on", nil)
		}, args: closing, exit: 3, tier: "typed", reasons: []string{reasonListener}},
		{name: "a disabled MQTT trigger on the bridge keeps the close ordinary",
			setup: mqttTrigger(map[string]any{"trigger": "mqtt", "topic": "zigbee2mqtt/bridge/info", "enabled": false}),
			args:  closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "an MQTT trigger with its topic under options on another device keeps the close ordinary",
			setup: mqttTrigger(map[string]any{"trigger": "mqtt", "options": map[string]any{"topic": "zigbee2mqtt/garage door"}}),
			args:  closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}},
		{name: "an MQTT trigger with a bridge topic under options makes the close typed",
			setup: mqttTrigger(map[string]any{"trigger": "mqtt", "options": map[string]any{"topic": "zigbee2mqtt/bridge/info"}}),
			args:  closing, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a script that starts before sealing makes the close typed", setup: func(f *fakeHA) {
			f.script("later", step("light.turn_on", "light.hall"))
			beforeSealing(func(f *fakeHA) {
				f.states["script.later"]["state"] = "on"
				f.states["script.later"]["last_changed"] = "2026-12-05T12:00:00+00:00"
			})(f)
		}, args: closing, exit: 3, tier: "typed", reasons: []string{reasonListener}},
		{name: "a read automation that starts a run before sealing keeps the close ordinary", setup: func(f *fakeHA) {
			unlocksOnHall(f)
			beforeSealing(func(f *fakeHA) { f.states["automation.hall_unlock"]["attributes"].(map[string]any)["current"] = 1.0 })(f)
		}, args: closing, exit: 0, tier: "ordinary", absent: []string{reasonListener}},
		{name: "an automation reloaded before sealing makes the close typed", setup: func(f *fakeHA) {
			unlocksOnHall(f)
			beforeSealing(func(f *fakeHA) { f.states["automation.hall_unlock"]["last_changed"] = "2026-12-05T12:00:00+00:00" })(f)
		}, args: closing, exit: 3, tier: "typed", reasons: []string{reasonListener}},
	})
}

func TestTopicMatches(t *testing.T) {
	for filter, want := range map[string]bool{
		"zigbee2mqtt/bridge/info": true, "zigbee2mqtt/bridge/#": true, "zigbee2mqtt/#": true, "#": true, "+/bridge/+": true, "+/+/info": true, "zigbee2mqtt/bridge/info/#": true,
		"zigbee2mqtt/bridge": false, "zigbee2mqtt/bridge/info/+": false, "zigbee2mqtt/bridge/state": false, "+/+/response/permit_join": false, "+/bridge/event": false, "homeassistant/+/+/config": false, "z2m/bridge/info": false, "zigbee2mqtt": false,
	} {
		if got := topicMatches(filter, "zigbee2mqtt/bridge/info"); got != want {
			t.Errorf("%q: %v, want %v", filter, got, want)
		}
	}
}

func TestZigbeeJoinShapeIsStrict(t *testing.T) {
	for name, args := range map[string][]string{
		"duration missing":           {"zha.permit"},
		"duration 255":               {"zha.permit", "--set", "duration=255"},
		"duration not whole":         {"zha.permit", "--set", "duration=60.5"},
		"duration templated":         {"zha.permit", "--set", "duration={{ 60 }}"},
		"ieee while closing":         {"zha.permit", "--set", "duration=0", "--set", "ieee=00:0d:6f:00:0a:90:69:e7"},
		"ieee malformed":             {"zha.permit", "--set", "duration=60", "--set", "ieee=kitchen"},
		"a target":                   {"zha.permit", "light.kitchen", "--set", "duration=60"},
		"Zigbee2MQTT 1.x payload":    z2m(`{"value":true}`),
		"Zigbee2MQTT time 255":       z2m(`{"time":255}`),
		"Zigbee2MQTT unknown key":    z2m(`{"time":60,"transaction":"x"}`),
		"Zigbee2MQTT duplicate key":  z2m(`{"time":0,"time":254}`),
		"Zigbee2MQTT templated":      z2m(`{"time":60,"device":"{{ states('input_text.router') }}"}`),
		"Zigbee2MQTT device closing": z2m(`{"time":0,"device":"Kitchen plug"}`),
		"Zigbee2MQTT retained":       z2m(`{"time":60}`, "--set", "retain=true"),
		"Zigbee2MQTT qos":            z2m(`{"time":60}`, "--set", "qos=1"),
		"Zigbee2MQTT text payload":   z2m("open"),
	} {
		t.Run(name, func(t *testing.T) {
			exit, env, _, log := runPlanForTest(t, newFakeHA(), args...)
			if exit != verbExitError || env.Error == nil || env.Error.Code != "USAGE" || env.Tier != "" {
				t.Fatalf("exit %d tier %q error %+v, want a usage error", exit, env.Tier, env.Error)
			}
			if calls := log.all(); len(calls) > 0 {
				t.Fatalf("a refused shape reached the Relay: %v", calls)
			}
		})
	}
}

// A payload text naming a key twice is refused: readers disagree on which
// value wins. (A --set object is parsed once, and the line shows the result.)
func TestPermitJoinDuplicateKeyIsRefused(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(file, []byte(`{"topic":"zigbee2mqtt/bridge/request/permit_join","payload":"{\"time\":0,\"time\":254}"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	exit, env, _, log := runPlanForTest(t, newFakeHA(), "mqtt.publish", "--skill", "ha-nova:mqtt", "--data-file", file)
	if exit != verbExitError || env.Error == nil || env.Error.Code != "USAGE" || len(log.all()) > 0 {
		t.Fatalf("exit %d error %+v, want a usage error and nothing sent", exit, env.Error)
	}
}

func TestPermitJoinPayloadIsCanonical(t *testing.T) {
	for given, want := range map[any]string{
		` { "time" : 120 } `:                   `{"time":120}`,
		`{"time":120,"device":"Kitchen plug"}`: `{"device":"Kitchen plug","time":120}`,
		"{\"time\":0,\"time\":254}":            "{\"time\":0,\"time\":254}", // left for validate to refuse
	} {
		data := map[string]any{"topic": zigbeePermitTopic, "payload": given}
		canonicalPermitJoin("mqtt.publish", data)
		if data["payload"] != want {
			t.Errorf("%v became %v, want %s", given, data["payload"], want)
		}
	}
	object := map[string]any{"topic": zigbeePermitTopic, "payload": map[string]any{"time": 60.0}}
	canonicalPermitJoin("mqtt.publish", object)
	if object["payload"] != `{"time":60}` {
		t.Errorf("a --set object became %v", object["payload"])
	}
	other := map[string]any{"topic": "x/set", "payload": map[string]any{"time": 60.0}}
	canonicalPermitJoin("mqtt.publish", other)
	if _, still := other["payload"].(map[string]any); !still {
		t.Error("another topic's payload was rewritten")
	}
}
