package main

import (
	"encoding/json"
	"testing"
)

// The ids offer after a device rename reads Home Assistant's own new ids in
// exactly one shape, on the raw route, the read verbs, and the App gate alike
// (docs/work/2026-11-30-ids-from-device-name-spec.md).
func TestAutomaticEntityIDsReadHasOneShape(t *testing.T) {
	check := func(body string) (raw, read error, recognized bool) {
		var payload map[string]any
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatal(err)
		}
		return checkRawRelayRequest("ws", []byte(body)), checkReadOnlyRequest("ws", payload), gateRecognized("ws", payload, []byte(body))
	}
	if raw, read, recognized := check(`{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":["climate.hmip_psm_000a1b2c3d4e5f","sensor.hmip_psm_000a1b2c3d4e5f_temperature"]}`); raw != nil || read != nil || !recognized {
		t.Fatalf("the read is refused: raw %v, read %v, gate %v", raw, read, recognized)
	}
	for name, body := range map[string]string{
		"overrides":     `{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":["light.a"],"overrides":{"light.a":"Lamp"}}`,
		"no ids":        `{"type":"config/entity_registry/get_automatic_entity_ids"}`,
		"empty ids":     `{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":[]}`,
		"one id string": `{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":"light.a"}`,
		"not an id":     `{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":["Lamp"]}`,
	} {
		if raw, read, recognized := check(body); raw == nil || read == nil || recognized {
			t.Errorf("%s passes: raw %v, read %v, gate %v", name, raw, read, recognized)
		}
	}
	twice := `{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":["light.a"],"entity_ids":["light.b"]}`
	if checkRawRelayRequest("ws", []byte(twice)) == nil || !gateDuplicateKeys([]byte(twice)) {
		t.Error("a key named twice passes the raw route or the gate") // the gate refuses any body naming a key twice before it rates it
	}
}
