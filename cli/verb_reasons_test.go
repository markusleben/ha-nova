package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A long list prints the reasons that set the tier, each code's first one
// ahead of a second, and counts every reason per code; a short one is as it
// was.
func TestShortReasonsKeepsWhatSetTheTier(t *testing.T) {
	var reasons []tierReason
	decisive := map[string]bool{}
	for i := range 3 {
		r := tierReason{Code: reasonAccessLock, EntityID: fmt.Sprintf("automation.unlock_%d", i)}
		reasons, decisive[r.key()] = append(reasons, r), true
	}
	for i := range 300 {
		reasons = append(reasons, tierReason{Code: reasonOwnedMember, EntityID: fmt.Sprintf("light.l%d", i), Via: "automation.a/actions/0"})
	}
	gap := tierReason{Code: reasonTemplatedAction, Via: "script.s/sequence/0"}
	reasons, decisive[gap.key()] = append(reasons, gap), true
	shown, counts := shortReasons(reasons, decisive)
	if got := reasonCodesOf(shown); got != "ACCESS_LOCK,TEMPLATED_ACTION,ACCESS_LOCK,ACCESS_LOCK" {
		t.Fatalf("shown %s", got)
	}
	if counts[reasonAccessLock] != 3 || counts[reasonOwnedMember] != 300 || counts[reasonTemplatedAction] != 1 || len(counts) != 3 {
		t.Fatalf("counts %v", counts)
	}
	if shown, counts := shortReasons(reasons[:reasonsShown], nil); len(shown) != reasonsShown || counts != nil {
		t.Fatalf("a short list changed: %d %v", len(shown), counts)
	}
	if shown, _ := shortReasons(reasons, nil); len(shown) != reasonsShown { // no decisive set: the first ones
		t.Fatalf("unknown decisive: %d", len(shown))
	}
}

func reasonCodesOf(reasons []tierReason) string {
	var codes []string
	for _, r := range reasons {
		codes = append(codes, r.Code)
	}
	return strings.Join(codes, ",")
}

// bigHome: an automation that unlocks and 40 scripts with a templated step,
// as a whole-home census at a real home (2026-12-03) read hundreds.
func bigHome() *fakeHA {
	f := newFakeHA()
	unlocksOnHall(f)
	for i := range 40 {
		f.script(fmt.Sprintf("s%02d", i), map[string]any{"action": "{{ 'light.turn_on' }}"})
	}
	return f
}

// The plan, its apply, and the stored plan: the output is short by
// default, --all-reasons lists every one, and the plan file keeps all.
func TestPlanAndApplyPrintShortReasons(t *testing.T) {
	g := &fakeGate{}
	h := gatedHarness(t, bigHome(), g)
	plan := h.plan("zha.permit", "--set", "duration=120")
	stored, err := readPlanFile(h.planFiles()[0])
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tier != "typed" || len(plan.Reasons) != reasonsShown || plan.Reasons[0].Code != reasonAccessLock ||
		plan.ReasonCounts[reasonTemplatedAction] != 40 || plan.ReasonCounts[reasonAccessLock] != 1 || len(stored.Reasons) < 41 {
		t.Fatalf("plan: tier %s reasons %s counts %v stored %d", plan.Tier, reasonCodesOf(plan.Reasons), plan.ReasonCounts, len(stored.Reasons))
	}
	_, all := h.run(runPlanCommand, "call", "zha.permit", "--set", "duration=120", "--all-reasons")
	if len(all.Reasons) != len(stored.Reasons) || all.ReasonCounts != nil {
		t.Fatalf("--all-reasons: %d of %d, counts %v", len(all.Reasons), len(stored.Reasons), all.ReasonCounts)
	}
	exit, applied := h.run(runApplyCommand, "--plan", plan.Plan.ID)
	if exit != verbExitOK || len(applied.Reasons) > reasonsShown || applied.ReasonCounts[reasonTemplatedAction] != 40 {
		t.Fatalf("apply: exit %d %+v reasons %d counts %v", exit, applied.Error, len(applied.Reasons), applied.ReasonCounts)
	}
	if !slices.ContainsFunc(applied.Reasons, func(r tierReason) bool { return r.Code == reasonAccessLock }) {
		t.Fatalf("apply lost the reason that set the tier: %s", reasonCodesOf(applied.Reasons))
	}
}
