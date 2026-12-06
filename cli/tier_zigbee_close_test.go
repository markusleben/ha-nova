package main

import (
	"fmt"
	"testing"
)

// Closing a Zigbee2MQTT network checks what the close sets off with the
// precision of a light change (2026-12-06): at a real home the 0.40 close
// was typed through a wall panel on every state change, a bridge-offline
// watchdog, template and wait_template automations, and what their own
// actions set off, while a light change there was ordinary.

const permitSwitch = "switch.zigbee2mqtt_bridge_permit_join"

// unlockingListener: an automation with trigger (built for the entity a
// change touches) that unlocks the front door.
func unlockingListener(trigger func(entity string) map[string]any) func(f *fakeHA, entity string) {
	return func(f *fakeHA, entity string) {
		f.automation("listener", "l1", map[string]any{"triggers": []any{trigger(entity)}, "actions": []any{step("lock.unlock", "lock.front")}})
	}
}

// A listener the ordinary path doesn't count for a light change doesn't
// count for a close either: the close's own check is the same. The one
// addition, a wait that names a permit-join entity, is in
// TestZigbeeCloseSetsOff.
func TestZigbeeCloseMatchesALightChange(t *testing.T) {
	shapes := map[string]func(f *fakeHA, entity string){
		"a state_changed trigger on every entity": unlockingListener(func(string) map[string]any {
			return map[string]any{"trigger": "event", "event_type": "state_changed"}
		}),
		"an event trigger on every event": unlockingListener(func(string) map[string]any {
			return map[string]any{"trigger": "event", "event_type": "*"}
		}),
		"a template trigger naming the entity": unlockingListener(func(entity string) map[string]any {
			return map[string]any{"trigger": "template", "value_template": fmt.Sprintf("{{ is_state('%s', 'off') }}", entity)}
		}),
		"a running script that waits on a computed id": func(f *fakeHA, entity string) {
			domain, object := splitID(entity)
			f.script("after", map[string]any{"wait_template": fmt.Sprintf("{{ is_state('%s.' ~ '%s', 'off') }}", domain, object)}, step("lock.unlock", "lock.front"))
			f.states["script.after"]["state"] = "on"
		},
	}
	for name, shape := range shapes {
		t.Run(name, func(t *testing.T) {
			light := newFakeHA()
			light.ent("light.hall", "hue", "on", nil)
			shape(light, "light.hall")
			_, lamp, _, _ := runPlanForTest(t, light, "light.turn_off", "light.hall")
			f := newFakeHA()
			permitJoinSwitch(f)
			shape(f, permitSwitch)
			_, close, _, _ := runPlanForTest(t, f, z2m(`{"time":0}`)...)
			if lamp.Tier != "ordinary" || close.Tier != lamp.Tier {
				t.Fatalf("light %s (%s), close %s (%s)", lamp.Tier, reasonCodes(lamp), close.Tier, reasonCodes(close))
			}
		})
	}
}

// realHomeShapes: a home like the one whose close was typed on 2026-12-06,
// anonymized: a wall panel on every state change, a bridge-offline watchdog
// on bridge/state, a template-triggered morning routine whose flag a second
// automation disarms on, and a wait_template automation that acts on more
// entities than a check follows (LIMIT_CUT) through templated services.
func realHomeShapes(f *fakeHA) {
	f.ent("alarm_control_panel.home", "manual", "armed_home", nil)
	f.ent("input_boolean.morning_done", "input_boolean", "off", nil)
	f.automation("wall_panel", "p1", map[string]any{
		"triggers": []any{map[string]any{"trigger": "event", "event_type": "state_changed"}},
		"actions":  []any{map[string]any{"action": "esphome.{{ panel }}_component_text"}, step("lock.unlock", "lock.front")},
	})
	f.automation("bridge_offline_watchdog", "w1", map[string]any{
		"triggers": []any{map[string]any{"trigger": "mqtt", "topic": "zigbee2mqtt/bridge/state", "payload": "offline"}},
		"actions":  []any{map[string]any{"action": "hassio.addon_restart", "data": map[string]any{"addon": "45df7312_zigbee2mqtt"}}, step("lock.unlock", "lock.front")},
	})
	f.automation("morning_routine", "r1", map[string]any{
		"triggers": []any{map[string]any{"trigger": "template", "value_template": "{{ now().hour == 7 and is_state('binary_sensor.bed', 'off') }}"}},
		"actions":  []any{step("input_boolean.turn_on", "input_boolean.morning_done")},
	})
	f.related["entity:input_boolean.morning_done"] = []string{"automation.morning_disarm"}
	f.automation("morning_disarm", "r2", map[string]any{
		"triggers": []any{map[string]any{"trigger": "state", "entity_id": "input_boolean.morning_done", "to": "on"}},
		"actions":  []any{step("alarm_control_panel.alarm_disarm", "alarm_control_panel.home")},
	})
	var many []any
	for i := range 70 {
		id := fmt.Sprintf("light.garden_%02d", i)
		f.ent(id, "hue", "on", nil)
		many = append(many, step("light.turn_off", id))
	}
	f.automation("cover_wait", "c1", map[string]any{
		"triggers": []any{map[string]any{"trigger": "time", "at": "22:00:00"}},
		"actions":  append([]any{map[string]any{"wait_template": "{{ is_state('cover.pool', 'closed') }}"}, map[string]any{"action": "notify.{{ target }}"}}, many...),
	})
}

func TestZigbeeCloseInARealHome(t *testing.T) {
	closing := z2m(`{"time":0}`)
	disarmsOnClose := func(f *fakeHA) {
		permitJoinSwitch(f)
		realHomeShapes(f)
		f.related["entity:"+permitSwitch] = []string{"automation.pairing_closed"}
		f.automation("pairing_closed", "z1", map[string]any{
			"triggers": []any{map[string]any{"trigger": "state", "entity_id": permitSwitch, "to": "off"}},
			"actions":  []any{step("alarm_control_panel.alarm_disarm", "alarm_control_panel.home")},
		})
	}
	mqttOn := func(topic string) func(*fakeHA) {
		return func(f *fakeHA) {
			permitJoinSwitch(f)
			realHomeShapes(f)
			mqttUnlocks(topic)(f)
		}
	}
	cases := []tierCase{
		{name: "a home whose automations the close doesn't set off keeps the close ordinary", setup: func(f *fakeHA) { permitJoinSwitch(f); realHomeShapes(f) },
			args: closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock, reasonAccessAlarm, reasonLimitCut, reasonTemplatedAction, reasonListener}},
		{name: "an automation that disarms when the permit-join switch turns off makes the close typed", setup: disarmsOnClose,
			args: closing, exit: 3, tier: "typed", reasons: []string{reasonAccessAlarm}, absent: []string{reasonAccessLock, reasonLimitCut}},
		{name: "a permit-join consumer that acts on more entities than the check follows makes the close typed", setup: func(f *fakeHA) {
			permitJoinSwitch(f)
			var many []any
			for i := range 70 {
				id := fmt.Sprintf("light.porch_%02d", i)
				f.ent(id, "hue", "on", nil)
				many = append(many, step("light.turn_off", id))
			}
			f.related["entity:"+permitSwitch] = []string{"automation.pairing_lights"}
			f.automation("pairing_lights", "z2", map[string]any{"triggers": []any{map[string]any{"trigger": "state", "entity_id": permitSwitch}}, "actions": many})
		}, args: closing, exit: 3, tier: "typed", reasons: []string{reasonLimitCut}},
	}
	for _, topic := range []string{"zigbee2mqtt/bridge/request/permit_join", "zigbee2mqtt/bridge/response/permit_join", "zigbee2mqtt/bridge/info", "zigbee2mqtt/bridge/logging", "zigbee2mqtt/bridge/#", "+/bridge/info"} { // what a close publishes, not closeTopics itself
		cases = append(cases, tierCase{name: "an MQTT trigger on " + topic + " that unlocks makes the close typed", setup: mqttOn(topic),
			args: closing, exit: 3, tier: "typed", reasons: []string{reasonAccessLock}})
	}
	for _, topic := range []string{"zigbee2mqtt/bridge/state", "zigbee2mqtt/bridge/event", "zigbee2mqtt/bridge/devices", "zigbee2mqtt/bridge/response/device/remove", "+/bridge/state"} {
		cases = append(cases, tierCase{name: "an MQTT trigger on " + topic + " that unlocks keeps the close ordinary", setup: mqttOn(topic),
			args: closing, exit: 0, tier: "ordinary", absent: []string{reasonAccessLock}})
	}
	runTierCases(t, cases)
}
