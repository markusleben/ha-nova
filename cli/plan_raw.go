package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
)

// Raw plans (docs/work/2026-10-25-chat-parity-spec.md → Writes): the raw
// writes `ha-nova relay core|ws|files|backups` sends, as one plan of 1 to 20
// items the user confirms once. Every item passes the same guard as `relay`
// (guardRawRequestIn) at planning and again right before apply sends it
// (plan_raw_apply.go). Reads stay with `relay` and ha_read, except the few
// only a plan may send (rawPlanOnlyRead). The hash covers the items exactly;
// the only Home Assistant state in it is the basis (rawNamer.basis).

const planRawUsage = "ha-nova plan raw --file <requests.json>"

const planRawHelp = planRawUsage + `

Read-only: checks a JSON list of 1 to 20 raw Relay requests, each
{"endpoint": "core"|"ws"|"files"|"backups"|"supervisor", "payload": {…}},
the payload exactly as "ha-nova relay <endpoint>" sends it (core: {"method",
"path", "body"}; supervisor: {"method": "POST", "path", "data"}), and stores
one plan for "ha-nova apply". Apply checks each item
again right before sending it, sends them in order, and stops at the first
failure. Leading backups saves are the config snapshot: when one fails,
nothing else is sent and apply offers --no-snapshot. Reads go through
"ha-nova relay", except blueprint/import, camera/stream,
media_source/resolve_media, and a GET on a flow step.
Exit: 3 needs confirmation, 4 refused.`

const planRawMaxItems = 20 // the snapshot batch limit (skills/ha-nova/config-snapshots.md)

// rawRequest is one item: the payload exactly as `ha-nova relay <endpoint>`
// sends it.
type rawRequest struct {
	Endpoint string          `json:"endpoint"`
	Payload  json.RawMessage `json:"payload"`
	// Typed: the skill gates this step with a one-time code (skills/device
	// → Access Check); it only ever raises the item's tier (rawItemTier).
	Typed bool `json:"typed,omitempty"`
}

// rawPlanItem is one previewed item: Change is its plain line.
type rawPlanItem struct {
	Endpoint string     `json:"endpoint"`
	Change   string     `json:"change"`
	Tier     string     `json:"tier"`
	line     string     // Change as a sentence continues it (rawSayWhat)
	goal     actionGoal // the phone's title and button (rawGoal)
	more     string     // what completes an everyday line's goal: a device delete, a Supervisor item
	detail   string     // the request behind an everyday line
	copy     string     // a config snapshot save: the copy's name (rawSteps)
	drops    string     // a scene save, helper update, or flow step: the sentence naming what it removes (sceneNote, helperNote, flowNote)
	stats    *rawImport // a statistics import's figures (rawRunLine)
	kind     string     // the request's endpoint and type or action: steps alike are of one kind (rawAlike)
}

type rawPlanResult struct {
	Items []rawPlanItem `json:"items"`
}

func runPlanRaw(call *verbCall, paths runtimePaths, args []string) int {
	opts := verbOptions{call: call}
	file := ""
	fs := flag.NewFlagSet("plan raw", flag.ContinueOnError)
	addVerbFlags(fs, &opts)
	fs.StringVar(&file, "file", "", "JSON list of 1 to 20 {endpoint, payload} items")
	positional, err := parseVerbArgs(fs, &opts, args, planRawHelp)
	var items []rawRequest
	if err == nil && (len(positional) != 0 || file == "") {
		err = errors.New("Usage: " + planRawUsage)
	}
	if err == nil {
		items, err = readRawRequests(file)
	}
	if err != nil {
		return verbUsageError(call, "plan", err)
	}
	return runReadVerb(paths, "plan", opts, func(s *relaySession, env *verbEnvelope) error {
		_, plan, err := computeRawPlan(s, env, items)
		if err != nil {
			return err
		}
		return savePlan(paths, plan, s.transport.Credential)
	})
}

// readRawRequests reads the --file list; each payload is stored compact, so
// the hash never depends on whitespace.
func readRawRequests(file string) ([]rawRequest, error) {
	raw, err := os.ReadFile(file)
	if err == nil {
		raw, err = strictJSONBytes(raw, "--file")
	}
	var items []rawRequest
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		err = dec.Decode(&items)
	}
	if err != nil {
		return nil, fmt.Errorf("--file must hold a JSON list of {endpoint, payload}: %v", err)
	}
	for i := range items {
		var compact bytes.Buffer
		if json.Compact(&compact, items[i].Payload) == nil {
			items[i].Payload = compact.Bytes()
		}
		if err := pairingIngress(&items[i]); err != nil {
			return nil, fmt.Errorf("item %d: %v; nothing was planned or sent", i+1, err)
		}
	}
	return items, validateRawRequests(items)
}

// validateRawRequests holds for every raw plan: planning checks fresh input
// with it, apply the stored items.
func validateRawRequests(items []rawRequest) error {
	if len(items) == 0 || len(items) > planRawMaxItems {
		return fmt.Errorf("a raw plan holds 1 to %d items", planRawMaxItems)
	}
	for i, item := range items {
		payload, ok := decodeObject(item.Payload)
		if !ok || !bytes.HasPrefix(bytes.TrimSpace(item.Payload), []byte("{")) {
			return fmt.Errorf("item %d: payload must be a JSON object", i+1)
		}
		switch item.Endpoint {
		case "ws", "files", "backups":
		case "core":
			method, _ := payload["method"].(string)
			target, _ := payload["path"].(string)
			for key := range payload {
				if key != "method" && key != "path" && key != "body" && key != "steps" {
					return fmt.Errorf("item %d: a core payload holds method, path, body, and a flow start's steps only, not %q", i+1, key)
				}
			}
			if method != http.MethodGet && method != http.MethodPost && method != http.MethodDelete || !strings.HasPrefix(target, "/api/") || !plainRelayPath(target) {
				return fmt.Errorf("item %d: a core payload needs method GET, POST, or DELETE and a plain path under /api/ (no spaces, backslashes, or #)", i+1)
			}
		case "supervisor":
			if payload["method"] != http.MethodPost || len(payload) > 3 || len(payload) == 3 && payload["data"] == nil {
				return fmt.Errorf("item %d: a supervisor payload holds method POST, path, and data only", i+1)
			}
		default:
			return fmt.Errorf("item %d: endpoint must be core, ws, files, backups, or supervisor, not %q", i+1, item.Endpoint)
		}
	}
	if err := pairingAlone(items); err != nil {
		return err
	}
	return rawMovesAlone(items)
}

// computeRawPlan checks every item (rawPlanRefusal, then the raw guard),
// tiers it (rawItemTier), seals the plan, and then words each item in the
// plan's language; what the hash covers is read before the seal. plan raw
// and apply's recompute run exactly this; one refused item refuses the
// whole plan.
func computeRawPlan(s *relaySession, env *verbEnvelope, items []rawRequest) (*tierEngine, storedPlan, error) {
	if err := validateRawRequests(items); err != nil {
		return nil, storedPlan{}, refused("PLAN_INVALID", err.Error())
	}
	if len(items) > 1 && slices.ContainsFunc(items, func(item rawRequest) bool { return rawAccessTarget(item.Endpoint, item.Payload).warning != "" }) {
		return nil, storedPlan{}, refusedWith("PLAN_INVALID", "the Marketplace warning is accepted in a plan of its own; nothing was planned or sent", "Plan the acceptance alone, apply it, then plan the rest.")
	}
	if slices.ContainsFunc(items, func(item rawRequest) bool {
		payload, _ := decodeObject(item.Payload)
		_, steps := payload["steps"]
		return item.Endpoint == "core" && steps
	}) {
		if err := s.gateCarriesSteps(); err != nil {
			return nil, storedPlan{}, err
		}
	}
	e := newTierEngine(s)
	n := newRawNamer(s, e)
	result, copies := rawPlanResult{}, rawCopies(items)
	for i, item := range items {
		payload, _ := decodeObject(item.Payload)
		refusal := rawLogRefusal(item.Endpoint, payload)
		if refusal == nil {
			refusal = rawPlanRefusal(item.Endpoint, payload)
		}
		if refusal == nil && item.Endpoint == "supervisor" && s.transport.Via == relayViaCloud { // before the user types a code
			refusal = errSupervisorViaCloud
		}
		var err error
		if refusal == nil {
			_, refusal, err = guardRawRequestIn(s, item.Endpoint, item.Payload)
		}
		if refusal == nil && err == nil && item.Endpoint == "backups" && payload["action"] == "delete" {
			refusal, err = n.snapshotListed(payload)
		}
		if refusal == nil && err == nil {
			refusal, err = n.kept(items[:i], item.Endpoint, payload)
		}
		if err != nil {
			return nil, storedPlan{}, err
		}
		if refusal != nil {
			next := "Tell the user which step can't be done this way and why (the message says it). Plan the other steps without it only if they still want them."
			if errors.As(refusal, new(rawReadRefusal)) {
				next = "That step only reads: read it with ha_read (ha-nova relay on a computer), then plan the other steps."
			}
			var guided interface{ next() string } // a refusal that says what to do instead
			if errors.As(refusal, &guided) {
				next = guided.next()
			}
			return nil, storedPlan{}, &verbFailure{exit: verbExitRefused, code: "REFUSED", next: next,
				message: fmt.Sprintf("item %d: %s; nothing was planned or sent", i+1, strings.TrimSuffix(refusal.Error(), "; nothing was sent"))}
		}
		level, why := rawItemTier(n, item, payload)
		reason := tierReason{Code: reasonRawWrite, Via: fmt.Sprintf("requests[%d]", i)}
		if level == tierTyped {
			say, known := rawWhys[why]
			if !known {
				panic("raw plan: no reason text for " + why)
			}
			reason.Code, reason.Detail = reasonRawTyped, say("en") // the plan's JSON and hash keep English
		}
		e.raise(level, reason)
		if item.Endpoint == "ws" && payload["type"] == "config/device_registry/remove" {
			n.deviceEntities(payload["device_id"])
		}
		n.bindRename(item.Endpoint, payload)
		n.keepFlowLeftOut(i, item.Endpoint, payload)
		flows := max(e.rawShoppingList(item.Endpoint, payload), e.rawListeners(item.Endpoint, payload), e.rawJoin(item.Endpoint, payload))
		e.markTyped = e.markTyped || why == "skill_typed" && flows < tierTyped
		level = max(level, flows)
		entry := rawPlanItem{Endpoint: item.Endpoint, Tier: level.String()}
		if i < len(copies) {
			entry.copy = copies[i]
		}
		result.Items = append(result.Items, entry)
	}
	if err := n.renamesMatchCopy(items); err != nil {
		return nil, storedPlan{}, &verbFailure{exit: verbExitRefused, code: "REFUSED", message: err.Error() + "; nothing was planned or sent",
			next: "Read each entry again (config/entity_registry/get; a device: config/device_registry/list), save exactly those rows in the copy, and plan again."}
	}
	if e.calmNames(n, items) {
		e.level, result.Items[0].Tier = tierOrdinary, tierOrdinary.String()
	}
	for _, removes := range n.removing {
		if removes == "unreadable" {
			return nil, storedPlan{}, errors.New("cannot read the device and entity registries to tell what deleting the device removes, so nothing was planned or sent; try again")
		}
	}
	plan := storedPlan{Kind: "raw", RawRequests: items, PairingMAC: pairingMAC(items, s.transport.Credential), Basis: n.basis()}
	plan, err := sealPlan(e, env, plan, planActionOf(plan))
	lang := textLang(plan)
	for i, item := range items {
		payload, _ := decodeObject(item.Payload)
		var line everydayLine
		switch n.listed = nil; {
		case item.Endpoint == "supervisor":
			line = rawSupervisorEveryday(lang, s, payload)
		case item.Endpoint == "ws" && payload["type"] == "config/device_registry/remove":
			line = n.deviceDelete(lang, payload["device_id"])
		default:
			verb, object := rawItemLine(n, lang, item.Endpoint, payload)
			if steps, _, _, _ := rawFlowSteps(payload); item.Endpoint == "core" { // a dialog's declared steps: what each fills in
				for _, step := range steps {
					object = withFields(lang, object, flowFields(lang, step.Body))
				}
			}
			line.goal = actionGoal{raw: verb, names: rawNames(lang, object, n.listed), all: true}
		}
		entry := &result.Items[i]
		entry.line, entry.goal, entry.more, entry.detail = line.text(lang), line.goal, line.more, line.detail
		entry.drops = cmp.Or(n.sceneNote(lang, payload), n.helperNote(lang, item.Endpoint, payload), n.flowNote(lang, i))
		wsType, _ := payload["type"].(string)
		action, _ := payload["action"].(string)
		method, _ := payload["method"].(string)
		entry.Change, entry.stats, entry.kind = upperFirst(entry.line), n.statsImport(item.Endpoint, payload), item.Endpoint+" "+wsType+action+method
	}
	env.Result = result
	noteFlowForms(s, env)
	if err == nil {
		env.Say, plan.Prompt = confirmationSay(e, env, plan, ""), confirmationPrompt(e, env, plan, "")
	}
	return e, plan, err
}

// rawPlanRefusal: what `relay` sends but a plan does not hold. A plan holds
// changes; reads go through `relay` (ha_read in chat apps), except
// rawPlanOnlyRead.
func rawPlanRefusal(endpoint string, payload map[string]any) error {
	read := rawReadRefusal(endpoint)
	action, _ := payload["action"].(string)
	switch endpoint {
	case "files":
		switch action {
		case "write_file", "delete_file", "restore_file":
			return nil
		case "list_dir", "read_file", "list_deleted":
			return read
		}
		return errors.New("a plan writes a file with write_file, deletes one with delete_file, or puts back a deleted image with restore_file")
	case "backups":
		switch action {
		case "save", "delete", "prune":
			return nil
		case "list", "load":
			return read
		}
		return errors.New("a plan saves, deletes, or prunes config snapshots (save, delete, prune)")
	case "ws":
		if _, typed := payload["type"]; !typed {
			return errors.New("a plan sends one WebSocket message with its type, never a collect_events envelope; watch events with ha-nova relay ws (ha_read in chat apps)")
		}
		if body, _ := json.Marshal(payload); rawRelayRead("ws", body) && !rawPlanOnlyRead("ws", payload) {
			return read
		}
	case "core":
		if payload["method"] == http.MethodGet && !rawPlanOnlyRead("core", payload) {
			return read
		}
	}
	return nil
}

// rawReadRefusal: a read in a plan; it belongs to relay and ha_read.
type rawReadRefusal string

func (endpoint rawReadRefusal) Error() string {
	return "it only reads: read it with ha-nova relay " + string(endpoint) + " (ha_read in chat apps), not in a plan"
}

// rawPlanOnlyRead: the reads only a plan sends, so the user sees them
// first: Home Assistant fetches a URL or hands out a live link
// (mcpPlannedReads), or a GET on a flow step re-runs it and can finish the
// flow (flowStepPath).
func rawPlanOnlyRead(endpoint string, payload map[string]any) bool {
	if endpoint == "ws" {
		wsType, _ := payload["type"].(string)
		return mcpPlannedReads[wsType]
	}
	target, _ := payload["path"].(string)
	return endpoint == "core" && payload["method"] == http.MethodGet && plainRelayPath(target) && !strings.ContainsAny(target, "%?") &&
		path.Clean(target) == target && flowStepPath.MatchString(target)
}

// rawCopies: the names of the config snapshot saves a raw plan opens with,
// HA NOVA's own copies, which its confirmation and apply say once and never
// count as steps; none for a plan of saves only (each is then a step).
func rawCopies(items []rawRequest) []string {
	var names []string
	for _, item := range items {
		payload, _ := decodeObject(item.Payload)
		if item.Endpoint != "backups" || payload["action"] != "save" {
			return names
		}
		category, _ := payload["category"].(string)
		name, _ := payload["name"].(string)
		names = append(names, sayText(category+"/"+name, true))
	}
	return nil
}

// rawCopyNote: "HA NOVA saves a copy first (…)."; "" without copies.
func rawCopyNote(lang string, copies []string) string {
	if len(copies) == 0 {
		return ""
	}
	return confirmT(lang, "raw.copy_first", "count", len(copies), "names", sayList(lang, copies))
}

// rawNoCopies: a raw plan's text with its copy sentence swapped for the
// no-copy note, for an apply that skips the copies (--no-snapshot); ok is
// false when the text holds none.
func rawNoCopies(plan storedPlan, text string) (string, bool) {
	lang := textLang(plan)
	copied := rawCopyNote(lang, rawCopies(plan.RawRequests))
	if copied == "" || !strings.Contains(text, copied) {
		return text, false
	}
	return strings.Replace(text, copied, sayNoCopyNote(lang), 1), true
}

// rawSteps: the items that change the home, and the copies that lead them
// (rawCopies).
func rawSteps(env *verbEnvelope) (steps []rawPlanItem, copies []string) {
	result, _ := env.Result.(rawPlanResult)
	for _, item := range result.Items {
		if item.copy == "" {
			break
		}
		copies = append(copies, item.copy)
	}
	return result.Items[len(copies):], copies
}

// rawGoal: the phone's verb and object, the step's own for one step.
// Steps all alike (imports, deletes) keep the question but get their own
// button ("Import", like the window's question).
func rawGoal(lang string, env *verbEnvelope) actionGoal {
	steps, _ := rawSteps(env)
	if len(steps) == 1 {
		return steps[0].goal
	}
	goal := actionGoal{raw: "confirm", names: []string{confirmT(lang, "raw.steps", "count", len(steps))}}
	if len(rawRuns(steps)) == 1 {
		goal.whole, goal.raw, goal.names = upperFirst(goal.text(lang)), steps[0].goal.raw, nil
	}
	return goal
}
