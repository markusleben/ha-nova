package main

import "testing"

// An update plan binds the device its entity belongs to: an id handed to
// another item's update while the person was asked is drift.
func TestUpdatePlanBindsItsDevice(t *testing.T) {
	e := &tierEngine{acted: []string{"update.a", "light.b"}, reg: map[string]registryEntry{"update.a": {pl: "hacs", di: "dev-1"}, "light.b": {pl: "hue", di: "dev-2"}},
		states: map[string]*entityState{"update.a": {Attributes: map[string]any{}}, "light.b": {Attributes: map[string]any{}}}}
	got := basisEntities(e)
	if got["update.a"].(map[string]any)["device"] != "dev-1" {
		t.Fatalf("update: %v", got["update.a"])
	}
	if _, bound := got["light.b"].(map[string]any)["device"]; bound {
		t.Fatalf("light: %v", got["light.b"])
	}
}
