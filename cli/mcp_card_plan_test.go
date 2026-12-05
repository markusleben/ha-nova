package main

import (
	"slices"
	"strings"
	"testing"
)

// A plan card's fields (mcp_card_plan.go): a preview call that asks in the
// chat is ready for the card's button; a typed one never is, and both list
// their rows with names and values as the say shows them.
func TestCardPlanFields(t *testing.T) {
	f := newFakeHA()
	f.ent("switch.kettle", "tplink", "on", map[string]any{"friendly_name": "Kettle"})
	f.ent("switch.fridge", "tplink", "on", map[string]any{"friendly_name": "Fridge"})
	f.related["area:kitchen"] = []string{"switch.kettle", "switch.fridge"}
	exit, env, _, _ := runPlanForTest(t, f, "switch.turn_off", "--area", "kitchen")
	if exit != verbExitConfirmation || env.Tier != "preview" || !env.Ready || env.Button != "Turn off" || env.Reason != "This acts on 2 devices at once." {
		t.Fatalf("preview: exit %d tier %s ready %v button %q reason %q", exit, env.Tier, env.Ready, env.Button, env.Reason)
	}
	want := []cardRow{{Name: "Fridge", Before: "on", After: "off"}, {Name: "Kettle", Before: "on", After: "off"}}
	slices.SortFunc(env.Rows, func(a, b cardRow) int { return strings.Compare(a.Name, b.Name) })
	if !slices.Equal(env.Rows, want) {
		t.Fatalf("rows %+v", env.Rows)
	}

	f = newFakeHA()
	f.states["lock.front"]["attributes"].(map[string]any)["friendly_name"] = "Front Door"
	exit, env, _, _ = runPlanForTest(t, f, "lock.unlock", "lock.front")
	if exit != verbExitConfirmation || env.Ready || env.Button != "Unlock" || env.Reason != "This unlocks a door." ||
		!slices.Equal(env.Rows, []cardRow{{Name: "Front Door", Before: "locked", After: "unlocked"}}) {
		t.Fatalf("typed: exit %d ready %v button %q reason %q rows %+v", exit, env.Ready, env.Button, env.Reason, env.Rows)
	}

	if exit, env, _, _ := runPlanForTest(t, newFakeHA(), "light.turn_off", "light.kitchen"); exit != 0 || env.Ready || env.Rows != nil || env.Reason != "" {
		t.Fatalf("ordinary: exit %d %+v", exit, env.verbEnvelope)
	}
}
