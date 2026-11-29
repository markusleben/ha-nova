package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// Dialogs with declared steps (docs/work/2026-11-29-fewer-asks-0.37-spec.md
// §1, §2): a raw core item that starts a config, options, subentry, or repair
// flow may carry "steps", the forms it fills in after the start, so one plan
// and one confirmation cover the whole dialog. Each step is rated like a POST
// to the flow's step path; a reviewed table lowers the few steps whose effect
// is known. Unknown keeps today's rung (repair and subentry steps typed).

const rawFlowMaxSteps = 5

// rawFlowStepPlaceholder stands for the flow id a step's path gets at apply.
const rawFlowStepPlaceholder = "declared"

type rawFlowStep struct {
	StepID string         `json:"step_id"`
	Body   map[string]any `json:"body"`
}

var rawFlowStepID = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// rawFlowSteps: the declared steps of a core payload, and the flow base its
// path starts. present: the payload names "steps" at all. A shape the CLI
// never sends is a refusal.
func rawFlowSteps(payload map[string]any) (steps []rawFlowStep, base string, present bool, refusal error) {
	value, present := payload["steps"]
	if !present {
		return nil, "", false, nil
	}
	method, _ := payload["method"].(string)
	raw, _ := payload["path"].(string)
	target, plain := relayCorePath(raw)
	m := rawFlowPath.FindStringSubmatch(target)
	if !plain || !strings.EqualFold(strings.TrimSpace(method), http.MethodPost) || m == nil || m[2] != "" || target != raw {
		return nil, "", true, rawRefusal("steps", "only a POST that starts a config, options, subentry, or repair flow (its exact path) declares the steps it fills in")
	}
	list, _ := value.([]any)
	if len(list) == 0 || len(list) > rawFlowMaxSteps {
		return nil, "", true, rawRefusal("steps", fmt.Sprintf("declare 1 to %d steps, each {\"step_id\", \"body\"}", rawFlowMaxSteps))
	}
	for _, item := range list {
		fields, _ := item.(map[string]any)
		id, _ := fields["step_id"].(string)
		body, isObject := fields["body"].(map[string]any)
		if len(fields) != 2 || !rawFlowStepID.MatchString(id) || !isObject {
			return nil, "", true, rawRefusal("steps", "each step is exactly {\"step_id\": the form's step id, \"body\": the fields it fills in}")
		}
		if secret := flowStepSecret(http.MethodPost, m[1]+"/"+rawFlowStepPlaceholder, body); secret != nil {
			return nil, "", true, secret
		}
		steps = append(steps, rawFlowStep{StepID: id, Body: body})
	}
	return steps, m[1], true, nil
}

// rawFlowStepRow: a reviewed dialog step whose effect is known, read from
// the integration's own code. A start matches on its handler and issue;
// a step also on its id and the fields it sets (strings only), and at run
// time on the form Home Assistant shows (exactly fields).
type rawFlowStepRow struct {
	base, handler, issuePrefix, step string
	fields                           []string
	level                            tierLevel
}

// rawFlowStepRows: Homematic(IP) Local's inbox device (repairs.py,
// control_unit.py, read 2026-11-29): its fix flow shows one form, set_name,
// and the submit adds the device under that name. Nothing is removed.
var rawFlowStepRows = []rawFlowStepRow{
	{base: "/api/repairs/issues/fix", handler: "homematicip_local", issuePrefix: "devices_delayed|", step: "set_name", fields: []string{"device_name"}, level: tierPreview},
}

// rawFlowRow: the row for a flow start's body, or nil.
func rawFlowRow(base string, start map[string]any) *rawFlowStepRow {
	handler, _ := start["handler"].(string)
	issue, _ := start["issue_id"].(string)
	for i, row := range rawFlowStepRows {
		if row.base == base && handler == row.handler && strings.HasPrefix(issue, row.issuePrefix) && len(start) == 2 {
			return &rawFlowStepRows[i]
		}
	}
	return nil
}

// fits: a step body this row covers, its listed fields as strings only.
func (row *rawFlowStepRow) fits(step rawFlowStep) bool {
	if row == nil || step.StepID != row.step || len(step.Body) == 0 {
		return false
	}
	for key, value := range step.Body {
		if _, text := value.(string); !text || !slices.Contains(row.fields, key) {
			return false
		}
	}
	return true
}

// shows: the form a flow answered with is the one this row was read for.
func (row *rawFlowStepRow) shows(step string, fields []string) bool {
	return row != nil && step == row.step && slices.Equal(slices.Sorted(slices.Values(fields)), slices.Sorted(slices.Values(row.fields)))
}

// rawFlowStartTier: a repair flow's start runs its first step, so it is
// typed (repair_flow) unless a row says what that step does.
func rawFlowStartTier(target string, body map[string]any) (tierLevel, string, bool) {
	if target != "/api/repairs/issues/fix" || rawFlowRow(target, body) == nil {
		return 0, "", false
	}
	return tierPreview, "", true
}

// rawFlowStepsTier: the highest tier of the declared steps, each rated as a
// POST to its flow's step path, lowered only where its row fits.
func rawFlowStepsTier(n *rawNamer, payload map[string]any) (tierLevel, string) {
	steps, base, present, refusal := rawFlowSteps(payload)
	if !present {
		return tierOrdinary, ""
	}
	if refusal != nil {
		return tierRefused, "steps"
	}
	start, _ := payload["body"].(map[string]any)
	row := rawFlowRow(base, start)
	level, why := tierOrdinary, ""
	for _, step := range steps {
		stepLevel, stepWhy := rawRequestTier(n, "core", map[string]any{"method": http.MethodPost, "path": base + "/" + rawFlowStepPlaceholder, "body": step.Body})
		if row.fits(step) {
			stepLevel, stepWhy = row.level, ""
		}
		if stepLevel > level {
			level, why = stepLevel, stepWhy
		}
	}
	return level, why
}

// rawFlowAnswer: what a flow answered: its id, its type, and for a form its
// step id and field names.
type rawFlowAnswer struct {
	FlowID string `json:"flow_id"`
	Type   string `json:"type"`
	StepID string `json:"step_id"`
	Schema []struct {
		Name string `json:"name"`
	} `json:"data_schema"`
}

func (a rawFlowAnswer) fields() []string {
	var names []string
	for _, field := range a.Schema {
		names = append(names, field.Name)
	}
	return names
}

// rawFlowAnswerOf reads a core answer's body ({status, body}); ok only for a
// 200 with a flow id Home Assistant makes.
func rawFlowAnswerOf(data json.RawMessage) (rawFlowAnswer, bool) {
	var reply struct {
		Status int           `json:"status"`
		Body   rawFlowAnswer `json:"body"`
	}
	if json.Unmarshal(data, &reply) != nil || reply.Status != http.StatusOK || !flowIDPattern.MatchString(reply.Body.FlowID) {
		return rawFlowAnswer{}, false
	}
	return reply.Body, true
}

// rawFlowStepFits: the form a flow shows is the one the step was declared
// for, and, for a step its row lowered, the one the row was read for.
func rawFlowStepFits(answer rawFlowAnswer, step rawFlowStep, row *rawFlowStepRow) bool {
	if answer.Type != "form" || answer.StepID != step.StepID {
		return false
	}
	return !row.fits(step) || row.shows(answer.StepID, answer.fields())
}

func sameJSON(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && reflect.DeepEqual(x, y)
}
