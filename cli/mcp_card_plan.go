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

// cardPlanFields sets a call plan's reason, button, rows, and ready. ready
// is the allowlist the card's button needs (spec: "an allowlist, not a
// guess"): for now only a service call on the targets the plan froze that
// asks for an OK in the chat (natural: no code, phone, or window). A typed
// plan, a plan whose targets resolved to nothing, and every other kind get
// no button.
func cardPlanFields(e *tierEngine, env *verbEnvelope, plan storedPlan) {
	if frozeNothing(plan.Request, plan.Action) {
		return
	}
	lang := textLang(plan)
	if reasons := sayReasons(e, env, plan, true); len(reasons) > 0 {
		env.Reason = reasons[0]
	}
	env.Button = sayGoal(e, env, plan, "").button(lang)
	env.Ready = plan.Kind == "call" && plan.Tier == tierPreview.String() && plan.Confirm == "natural"
	domain, _ := splitID(plan.Action.Service)
	for _, d := range env.Deltas {
		if len(env.Rows) == cardRowsMax {
			break
		}
		if d.After == "" || d.Before == d.After || d.Field == "state" && domain == "script" {
			continue
		}
		name := sayText(e.sayName(env, d.EntityID), false)
		after := sayValue(d.After)
		if d.Field == "state" {
			after = plan.valueText(d.EntityID, d.Field, d.After)
		} else {
			name += " · " + sayValue(d.Field)
		}
		env.Rows = append(env.Rows, cardRow{Name: name, Before: plan.valueText(d.EntityID, d.Field, d.Before), After: after})
	}
}
