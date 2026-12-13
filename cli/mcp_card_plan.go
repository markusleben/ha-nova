package main

// Plan card fields (docs/work/mcp-apps.md, "Server changes" 3): what a card
// shows of a plan that asks, next to the assistant's text. Like the other
// card fields they describe and nothing reads them back.

// cardRow: one change a card lists, in the plan's language.
type cardRow struct {
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// cardRowsMax: a card shows 4 rows, all of them up to 12, and above that
// the first 4 and a pointer to the reply; one more row than 12 tells it so.
const cardRowsMax = 13

// cardPlanFields sets a stored call plan's reason, button, rows, and
// ready. ready marks a final preview, the allowlist the card's button and
// code need (spec: "an allowlist, not a guess"): for now only a service
// call on the targets the plan froze. A plan without targets and every
// other kind get none; the card itself offers the button only for a plan
// that asks for an OK in the chat, and shows a code only on a typed one.
func cardPlanFields(e *tierEngine, env *verbEnvelope, plan storedPlan) {
	if e == nil || frozeNothing(plan.Request, plan.Action) {
		return
	}
	lang := textLang(plan)
	if reasons := sayReasons(e, env, plan, true); len(reasons) > 0 {
		env.Reason = reasons[0]
	}
	env.Button = sayGoal(e, env, plan, "").button(lang)
	env.Ready = plan.Kind == "call" && len(plan.Action.EntityIDs) > 0 && !plan.Action.ThenRestart
	domain, _ := splitID(plan.Action.Service)
	for _, d := range env.Deltas {
		if len(env.Rows) == cardRowsMax {
			break
		}
		_, isFlag := sayFlag(lang, d.Field, plan.Action.Data[d.Field])
		switch {
		case d.Before == d.After, isFlag: // the goal and reason say a flag
			continue
		case d.Field == "state" && (d.After == "" || domain == "script"):
			continue
		}
		name, before, after := sayText(e.sayName(env, d.EntityID), false), plan.valueText(d.EntityID, d.Field, d.Before), sayValue(d.After) // an explicit "" clears the field: shown as “”
		if d.Field == "state" {
			after = plan.valueText(d.EntityID, d.Field, d.After)
		} else {
			name += " · " + sayValue(d.Field)
		}
		if d.Before == "" {
			before = "–" // the field wasn't set
		}
		env.Rows = append(env.Rows, cardRow{Name: name, Before: before, After: after})
	}
}
