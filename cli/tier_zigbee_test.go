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

// triggerUnlocks: an automation that unlocks the front door on trigger.
func triggerUnlocks(trigger map[string]any) func(*fakeHA) {
	return func(f *fakeHA) {
		f.automation("trigger_unlock", "s1", map[string]any{
			"triggers": []any{trigger},
			"actions":  []any{step("lock.unlock", "lock.front")},
		})
	}
}

// sourcesOf answers entity/source from the registered entities: none of
// them a template (templateChanges).
func sourcesOf(f *fakeHA) {
	f.extra = func(endpoint string, p map[string]any) (any, bool) {
		if endpoint != "ws" || p["type"] != "entity/source" {
			return nil, false
		}
		sources := map[string]any{}
		for _, row := range f.compact {
			sources[fmt.Sprint(row["ei"])] = map[string]any{"domain": row["pl"]}
		}
		return sources, true
	}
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
		{name: "an automation on a new device unlocks: typed", setup: joinUnlocks("device_registry_updated"),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an automation on a new entity unlocks: closing is typed too", setup: joinUnlocks("entity_registry_updated"),
			args: []string{"zha.permit", "--set", "duration=0"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a zha_event automation that unlocks makes the ZHA open typed", setup: joinUnlocks("zha_event"),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a zha_event automation leaves a Zigbee2MQTT open a preview", setup: joinUnlocks("zha_event"),
			args: z2m(`{"time":120}`), exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "an unreadable automation is typed",
			setup: func(f *fakeHA) {
				joinUnlocks("device_registry_updated")(f)
				f.fail["/api/config/automation/config/j1"] = true
			},
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed"},
		{name: "a running wait on a new device is typed",
			setup: func(f *fakeHA) {
				f.automation("waiting", "w1", map[string]any{
					"triggers": []any{map[string]any{"trigger": "state", "entity_id": "light.hall"}},
					"actions":  []any{map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "event", "event_type": "device_registry_updated"}}}},
				})
				f.states["automation.waiting"]["attributes"].(map[string]any)["current"] = 1.0
			},
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonListener}},
		{name: "a state trigger on an id no entity holds yet that unlocks: typed", setup: triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "binary_sensor.old_contact", "to": "on"}),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a numeric_state trigger listing an absent id makes the Zigbee2MQTT close typed", setup: triggerUnlocks(map[string]any{"trigger": "numeric_state", "entity_id": []any{"sensor.gone_lux"}, "below": 10.0}),
			args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a template trigger that unlocks: typed", setup: triggerUnlocks(map[string]any{"trigger": "template", "value_template": "{{ is_state('binary_sensor.any', 'on') }}"}),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a state trigger on an existing entity keeps the preview", setup: func(f *fakeHA) {
			sourcesOf(f)
			f.ent("binary_sensor.hall_contact", "zha", "off", nil)
			triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "binary_sensor.hall_contact"})(f)
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a state trigger by registry id keeps the preview", setup: triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "0d9a2c7e5b1f4c3a8e6d2b9f7a1c3e5d"}),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview"},
		{name: "a mixed-case id is the lowercase one Home Assistant matches", setup: triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "Binary_Sensor.Old_Contact"}),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a device trigger with a stale entity id that unlocks: typed", setup: triggerUnlocks(map[string]any{"trigger": "device", "device_id": "d0", "domain": "switch", "type": "turned_on", "entity_id": "switch.old_plug"}),
			args: z2m(`{"time":120}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a group that lists an absent member is changed by a join", setup: func(f *fakeHA) {
			f.ent("group.doors", "group", "off", map[string]any{"entity_id": []any{"binary_sensor.old_contact"}})
			triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "group.doors"})(f)
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a group in a group that lists an absent member", setup: func(f *fakeHA) {
			f.ent("group.inner", "group", "off", map[string]any{"entity_id": []any{"binary_sensor.old_contact"}})
			f.ent("group.outer", "group", "off", map[string]any{"entity_id": []any{"group.inner"}})
			triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "group.outer"})(f)
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "a group of present members keeps the preview", setup: func(f *fakeHA) {
			sourcesOf(f)
			f.ent("binary_sensor.hall_contact", "zha", "off", nil)
			f.ent("group.doors", "group", "off", map[string]any{"entity_id": []any{"binary_sensor.hall_contact"}})
			triggerUnlocks(map[string]any{"trigger": "state", "entity_id": "group.doors"})(f)
		}, args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview", reasons: []string{reasonZigbeeJoin}},
		{name: "a running wait_template is typed",
			setup: func(f *fakeHA) {
				f.automation("waiting_template", "w3", map[string]any{
					"triggers": []any{map[string]any{"trigger": "event", "event_type": "doorbell"}},
					"actions":  []any{map[string]any{"wait_template": "{{ is_state('binary_sensor.old_contact', 'on') }}"}},
				})
				f.states["automation.waiting_template"]["attributes"].(map[string]any)["current"] = 1.0
			},
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "typed", reasons: []string{reasonListener}},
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
		{name: "a running wait on an absent entity is typed",
			setup: func(f *fakeHA) {
				f.automation("waiting_state", "w2", map[string]any{
					"triggers": []any{map[string]any{"trigger": "event", "event_type": "doorbell"}},
					"actions":  []any{map[string]any{"wait_for_trigger": []any{map[string]any{"trigger": "state", "entity_id": "binary_sensor.old_contact"}}}},
				})
				f.states["automation.waiting_state"]["attributes"].(map[string]any)["current"] = 1.0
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
		{name: "an MQTT trigger on discovery that unlocks makes the close typed", setup: mqttUnlocks("homeassistant/+/+/config"),
			args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an MQTT trigger on a wildcard counts", setup: mqttUnlocks("+/bridge/event"),
			args: z2m(`{"time":120}`), exit: 3, tier: "typed"},
		{name: "an MQTT trigger on any topic counts: the discovery prefix is configurable", setup: mqttUnlocks("garage/door/state"),
			args: z2m(`{"time":120}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an automation on the bridge's permit-join switch that unlocks makes the close typed", setup: func(f *fakeHA) {
			f.ent("switch.zigbee2mqtt_bridge_permit_join", "mqtt", "off", nil)
			f.full = append(f.full, map[string]any{"entity_id": "switch.zigbee2mqtt_bridge_permit_join", "platform": "mqtt", "unique_id": "bridge_0x00124b0018e2d0f4_permit_join_zigbee2mqtt"})
			unlocksOn("switch.zigbee2mqtt_bridge_permit_join")(f)
		}, args: z2m(`{"time":0}`), exit: 3, tier: "typed", reasons: []string{reasonAccessLock}},
		{name: "an unreadable entity registry makes a Zigbee2MQTT open typed", setup: func(f *fakeHA) { f.fail["config/entity_registry/list"] = true },
			args: z2m(`{"time":120}`), exit: 3, tier: "typed"},
		{name: "a script that opens Zigbee2MQTT stays typed", setup: func(f *fakeHA) {
			f.script("pair", map[string]any{"action": "mqtt.publish", "data": map[string]any{"topic": zigbeePermitTopic, "payload": `{"time":60}`}})
		}, args: []string{"script.turn_on", "script.pair"}, exit: 3, tier: "typed", reasons: []string{reasonOwnedTypedMember}},
		{name: "an MQTT trigger leaves a ZHA open alone", setup: mqttUnlocks("zigbee2mqtt/#"),
			args: []string{"zha.permit", "--set", "duration=120"}, exit: 3, tier: "preview"},
		{name: "any other bridge request stays typed",
			args: []string{"mqtt.publish", "--skill", "ha-nova:mqtt", "--set", "topic=zigbee2mqtt/bridge/request/device/remove", "--set", `payload={"id":"Hall sensor"}`},
			exit: 3, tier: "typed", reasons: []string{reasonOwnedTypedMember}},
		{name: "permit_join on another base topic stays typed",
			args: []string{"mqtt.publish", "--skill", "ha-nova:mqtt", "--set", "topic=z2m/bridge/request/permit_join", "--set", `payload={"time":120}`},
			exit: 3, tier: "typed", reasons: []string{reasonOwnedTypedMember}},
	})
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
