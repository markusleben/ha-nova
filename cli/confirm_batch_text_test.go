package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// A batch's texts (docs/work/2026-10-29-batch-confirmation-spec.md §6): one
// list in the window, the form, and the chat; the phone's count and its
// most sensitive item; the window budget. Chat apps: mcp_batch_test.go.

// batchFourList: batchFour's list, every item named, through the status.
const batchFourList = "I'm about to make these 4 changes in Home Assistant, in this order:\n" +
	"1. Change the automation “Night mode”.\n2. Change the script “Arrival”.\n3. Delete the automation “Kitchen motion old”.\n4. Delete the script “Old arrival”.\n" +
	"One confirmation covers all 4, so I need you to confirm it. A copy of each one deleted is saved first, so it can be restored. " +
	"HA NOVA checks each one again right before it is sent and stops at the first one that doesn't go through. Nothing has changed yet."

// batchFourPrompt: the same list in the window and the form, under its
// question, and what the one confirmation covers.
const batchFourPrompt = "Change or delete 4 automations and scripts?\n\n" +
	"1. Change the automation “Night mode”.\n2. Change the script “Arrival”.\n3. Delete the automation “Kitchen motion old”.\n4. Delete the script “Old arrival”.\n\n" +
	"One confirmation covers all 4. A copy of each one deleted is saved first, so it can be restored. " +
	"HA NOVA checks each one again right before it is sent and stops at the first one that doesn't go through."

// The window shows the list the chat shows; one answer sends all four.
func TestBatchWindowShowsEveryItem(t *testing.T) {
	h := newWriteHarness(t, batchHome())
	w := useWindow(t, windowConfirmed)
	exit, env := h.batch(batchFour(h)...)
	if exit != 3 || env.Plan.Channel != channelWindow || env.Plan.Code != "" || env.Say != batchFourList+" "+sayWindowAsk("en") ||
		!strings.Contains(env.NextStep, "apply --plan "+env.Plan.ID+" --wait without --confirm") || strings.Contains(env.NextStep, "up to 10 minutes, in Claude Code") ||
		!strings.HasSuffix(env.NextStep, " Give that apply up to 10 minutes: it checks each one again, sends it, and checks it after, in turn.") {
		t.Fatalf("plan batch: exit %d say %q next %q", exit, env.Say, env.NextStep)
	}
	exit, applied := h.run(runApplyCommand, "--plan", env.Plan.ID)
	if exit != 0 || itemStatuses(batchItems(t, applied)) != "verified,verified,verified,verified" || len(w.messages) != 1 || w.messages[0] != windowShown("en", batchFourPrompt, false) {
		t.Fatalf("apply: exit %d %+v window %q", exit, applied.Error, w.messages)
	}
}

// The window and the linked phone ask at once: the first answer sends the
// list once; answered on the computer, the phone's question goes away.
func TestBatchWindowAndPhoneRaceSendOnce(t *testing.T) {
	for name, windowFirst := range map[string]bool{"window first": true, "phone first": false} {
		t.Run(name, func(t *testing.T) {
			h := newWriteHarness(t, batchHome())
			p := usePhones(t, "mobile_app_iphone")
			first, late := make(chan struct{}), make(chan struct{})
			gate := map[bool]chan struct{}{true: first, false: late}
			w := useRaceWindow(t, windowConfirmed, gate[windowFirst], false)
			p.tapWhen(t, gate[!windowFirst], true)
			_, env := h.batch(batchFour(h)...)
			go func() { p.waitSent(); close(first); time.Sleep(250 * time.Millisecond); close(late) }()
			exit, applied := h.run(runApplyCommand, "--plan", env.Plan.ID)
			if exit != 0 || applied.Status != "verified" || len(h.writes()) != 4 || w.messages[0] != windowShown("en", batchFourPrompt, true) {
				t.Fatalf("exit %d %+v writes %d window %q", exit, applied.Error, len(h.writes()), w.messages)
			}
			<-late
			time.Sleep(50 * time.Millisecond)
			if len(h.writes()) != 4 || windowFirst != p.withdrawn() || !windowFirst && p.last()["title"] != "Done: Change or delete 4 automations and scripts" {
				t.Fatalf("after the race: writes %d sent %v cleared %v", len(h.writes()), p.sent, p.cleared)
			}
		})
	}
}

// A window that can't open makes the batch a chat batch with a code, said
// and with the same list; the window batch is used up.
func TestBatchWindowFallbackKeepsTheList(t *testing.T) {
	h := newWriteHarness(t, batchHome())
	useWindow(t, windowFailed)
	_, old := h.batch(batchFour(h)...)
	exit, env := h.run(runApplyCommand, "--plan", old.Plan.ID)
	if exit != 3 || env.Plan == nil || env.Plan.Channel != channelChat || env.Plan.Code == "" || len(h.writes()) != 0 ||
		env.Say != sayNoWindowHere("en")+" "+batchFourList+"\n"+sayChatNote("en")+sayCodeBlock("en", env.Plan.Code) || !strings.HasSuffix(env.NextStep, "up to 10 minutes: it checks each one again, sends it, and checks it after, in turn.") {
		t.Fatalf("fallback: exit %d say %q next %q", exit, env.Say, env.NextStep)
	}
	if exit, applied := h.run(runApplyCommand, "--plan", env.Plan.ID, "--confirm", env.Plan.Code); exit != 0 || len(h.writes()) != 4 {
		t.Fatalf("the fallback batch: exit %d %+v", exit, applied.Error)
	}
	if files := h.planFiles(); len(files) != 0 {
		t.Fatalf("plans left: %v", files)
	}
}

// The phone asks with the count, the most sensitive item with its reason,
// and Confirm; its result takes the question's place.
func TestBatchPhoneAsksWithTheCountAndTheMostSensitive(t *testing.T) {
	for name, c := range map[string]struct {
		refuse        string
		exit          int
		title, result string
	}{
		"done":   {"", 0, "Done: Change or delete 4 automations and scripts", "Each one worked; HA NOVA checked them in Home Assistant."},
		"partly": {"/s1", 6, "Partly done: Change or delete 4 automations and scripts", "2 of 4 went through. The computer says why."},
	} {
		t.Run(name, func(t *testing.T) {
			h := newWriteHarness(t, batchHome())
			p := usePhones(t, "mobile_app_iphone")
			p.answer = func(ok, _ string) []phoneEvent { return []phoneEvent{tap(ok, "owner-id", "REMOTE")} }
			ids := []string{h.writePlan("automation", "a1", map[string]any{"alias": "Night mode", "actions": []any{step("light.turn_on", "light.hall")}}),
				h.member("delete", "automation.kitchen_motion_old"),
				h.writePlan("script", "s1", map[string]any{"alias": "Arrival", "sequence": []any{step("lock.unlock", "lock.front")}}),
				h.member("delete", "script.old_arrival")}
			exit, env := h.batch(ids...)
			if exit != 3 || env.Plan.Channel != channelPhone || env.Plan.Code != "" || !strings.HasSuffix(env.Say, sayPhoneAsk("en", "Confirm", "")) ||
				!strings.Contains(env.Say, "\n3. Change the script “Arrival”. ") {
				t.Fatalf("plan batch: exit %d say %q", exit, env.Say)
			}
			if c.refuse != "" {
				h.f.configWrite = writeThen(c.refuse, nil, coreReply(400, map[string]any{"message": "Message malformed"}))
			}
			if exit, applied := h.run(runApplyCommand, "--plan", env.Plan.ID); exit != c.exit || len(p.sent) != 2 {
				t.Fatalf("apply: exit %d %+v notifications %d", exit, applied.Error, len(p.sent))
			}
			confirm := p.sent[0]["data"].(map[string]any)["actions"].([]any)[0].(map[string]any)
			message := p.sent[0]["message"].(string)
			if p.sent[0]["title"] != "Change or delete 4 automations and scripts?" || confirm["title"] != "Confirm" ||
				!strings.HasPrefix(message, "Most sensitive: Change the script “Arrival”. ") || !strings.Contains(message, "Requested by “"+phoneHost("en")+"” through HA NOVA.") ||
				strings.Contains(message, "Kitchen") || strings.Contains(message, "Night") {
				t.Fatalf("the ask: %q %q button %v", p.sent[0]["title"], message, confirm["title"])
			}
			if p.sent[1]["title"] != c.title || p.sent[1]["message"] != c.result {
				t.Fatalf("the result: %q %q", p.sent[1]["title"], p.sent[1]["message"])
			}
		})
	}
}

// Every phone title names the count and what happens, on one line at 20.
func TestBatchPhoneTitles(t *testing.T) {
	member := func(op, domain string) batchMember {
		return batchMember{stored: storedPlan{ConfigAction: &configAction{Op: op, Domain: domain}, ConfigRequest: &configRequest{Op: op, Domain: domain}}}
	}
	for _, c := range []struct {
		members []batchMember
		want    string
	}{
		{[]batchMember{member("delete", "automation"), member("delete", "automation")}, "Delete 2 automations?"},
		{[]batchMember{member("delete", "script"), member("delete", "script")}, "Delete 2 scripts?"},
		{[]batchMember{member("delete", "script"), member("delete", "automation")}, "Delete 2 automations and scripts?"},
		{[]batchMember{member("write", "automation"), member("write", "automation")}, "Change 2 automations?"},
		{[]batchMember{member("write", "script"), member("write", "script")}, "Change 2 scripts?"},
		{[]batchMember{member("write", "automation"), member("write", "script")}, "Change 2 automations and scripts?"},
		{[]batchMember{member("write", "automation"), member("delete", "automation")}, "Change or delete 2 automations?"},
		{[]batchMember{member("delete", "script"), member("write", "script")}, "Change or delete 2 scripts?"},
		{[]batchMember{member("write", "script"), member("delete", "automation")}, "Change or delete 2 automations and scripts?"},
	} {
		rp := batchReplan{members: c.members, lang: "en"}
		if got := (actionGoal{whole: batchPhoneTitle(rp)}).title("en", ""); got != c.want {
			t.Errorf("title %q, want %q", got, c.want)
		}
		for len(rp.members) < batchMaxMembers {
			rp.members = append(rp.members, c.members[0])
		}
		if title := (actionGoal{whole: batchPhoneTitle(rp)}).title("en", ""); utf8.RuneCountInString(title) > 44 || !strings.Contains(title, " 20 ") {
			t.Errorf("at 20: %q", title)
		}
	}
}

// 20 deletes fit the window on one shared line that names every one, also
// with 60-character names (the longest sayText keeps) under the window's
// question; 20 members with a reason each are refused, never cut, and their
// plans come back.
func TestBatchWindowBudget(t *testing.T) {
	f := newFakeHA()
	name := func(i int) string { return fmt.Sprintf("Long automation name %02d %s", i, strings.Repeat("y", 6)) }
	longer := func(i int) string { return fmt.Sprintf("Long automation name %02d %s", i, strings.Repeat("y", 36)) }
	for i := 1; i <= batchMaxMembers; i++ {
		f.storeConfig(fmt.Sprintf("/api/config/automation/config/l%d", i), map[string]any{"alias": name(i), "actions": []any{step("light.turn_on", "light.hall")}})
		f.storeConfig(fmt.Sprintf("/api/config/automation/config/m%d", i), map[string]any{"alias": longer(i), "actions": []any{step("light.turn_on", "light.hall")}})
	}
	h := newWriteHarness(t, f)
	var deletes, unlocks []string
	for i := 1; i <= batchMaxMembers; i++ {
		deletes = append(deletes, h.member("delete", "automation."+strings.ReplaceAll(strings.ToLower(name(i)), " ", "_")))
	}
	exit, env := h.batch(deletes...)
	if exit != 3 || env.Plan == nil {
		t.Fatalf("20 deletes: exit %d %+v", exit, env.Error)
	}
	stored, err := readPlanFile(filepath.Join(planDir(h.paths), env.Plan.ID+".json"))
	text := confirmText(stored, false)
	lines, fits := windowFits("en", text)
	t.Logf("the longest window: %d lines", lines)
	if err != nil || !fits || !strings.Contains(text, "\n1–20. Delete 20 automations: “"+name(1)+"”, “"+name(2)+"”, ") || !strings.Contains(text, " and “"+name(20)+"”.\n") {
		t.Fatalf("%d lines (%v): %s", lines, err, text)
	}
	useWindow(t)
	var long []string
	for i := 1; i <= batchMaxMembers; i++ {
		long = append(long, h.member("delete", "automation."+strings.ReplaceAll(strings.ToLower(longer(i)), " ", "_")))
	}
	if exit, env := h.batch(long...); exit != 3 || env.Plan.Channel != channelWindow {
		t.Fatalf("20 deletes, 60-character names: exit %d %+v", exit, env.Error)
	}
	for i := 1; i <= batchMaxMembers; i++ {
		unlocks = append(unlocks, h.writePlan("automation", fmt.Sprintf("l%d", i), map[string]any{"alias": name(i), "actions": []any{step("lock.unlock", "lock.front")}}))
	}
	before := h.planFiles()
	exit, refused := h.batch(unlocks...)
	if exit != 4 || refused.Error.Code != "BATCH_TOO_LONG" || !strings.Contains(refused.Error.Next, "Split the list") ||
		strings.Join(h.planFiles(), ",") != strings.Join(before, ",") {
		t.Fatalf("20 unlocks: exit %d %+v files %d", exit, refused.Error, len(h.planFiles()))
	}
	if size := splitSize(t, refused.Error.Next, "[(]each"); size < 2 || size >= batchMaxMembers {
		t.Fatalf("split into batches of %d: %q", size, refused.Error.Next)
	} else if exit, env := h.batch(unlocks[:size]...); exit != 3 || env.Plan.Channel != channelWindow {
		t.Fatalf("a batch of %d: exit %d %+v", size, exit, env.Error)
	}
	var failure *verbFailure
	if err := batchWindowFits(storedPlan{Lang: "en", Prompt: strings.Repeat("A name that grew.\n", windowMaxLines)}, "apply"); !errors.As(err, &failure) ||
		failure.code != "BATCH_TOO_LONG" || !strings.Contains(failure.next, "used up") {
		t.Fatalf("at apply: %v", err)
	}
}
