package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The App's check of a dialog with declared steps
// (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2). The start's bytes carry
// its steps, so one grant covers the whole dialog. The worker remembers, in
// memory only, a start it rated for a principal (/check) and the flow id its
// answer named (/redact, matched on the exact start bytes), and lets a later
// step through without a grant only for that principal, while the flow shows
// the next declared step, with exactly the declared body, one at a time.
// Anything else is rated on its own; a restart forgets every dialog, and two
// principals sending the same start bind neither (fail closed).

// gateFlowMax bounds what the worker remembers; a start past it binds nothing.
const gateFlowMax = 64

type gateFlowStart struct {
	principal string // "" when two principals sent these bytes: binds nothing
	until     time.Time
}

type gateFlow struct {
	principal, base string
	steps           []rawFlowStep
	row             *rawFlowStepRow
	shown           rawFlowAnswer // the form the flow showed last
	sending         bool          // a covered step is on its way: no second one
	until           time.Time
}

type gateFlowMemory struct {
	mu     sync.Mutex
	starts map[[32]byte]gateFlowStart
	flows  map[string]*gateFlow
	now    func() time.Time
}

var gateFlows = newGateFlowMemory(time.Now)

func newGateFlowMemory(now func() time.Time) *gateFlowMemory {
	return &gateFlowMemory{starts: map[[32]byte]gateFlowStart{}, flows: map[string]*gateFlow{}, now: now}
}

// gateFlowLife: an ask lives gateAskLife, its grant two minutes; a dialog
// that waits longer between its steps is asked for again.
func gateFlowLife() time.Duration { return gateAskLife + 2*time.Minute }

// gatePrincipal: who a /check came from, as the Relay vouches: one device,
// or the shared token; "" for anything else (binds nothing).
func gatePrincipal(raw json.RawMessage) string {
	var p struct {
		Kind     string `json:"kind"`
		DeviceID string `json:"device_id"`
	}
	switch {
	case json.Unmarshal(raw, &p) != nil:
		return ""
	case p.Kind == "device" && p.DeviceID != "":
		return "device:" + p.DeviceID
	case p.Kind == "shared":
		return "shared"
	}
	return ""
}

func (m *gateFlowMemory) prune() {
	at := m.now()
	for key, start := range m.starts {
		if at.After(start.until) {
			delete(m.starts, key)
		}
	}
	for id, flow := range m.flows {
		if at.After(flow.until) {
			delete(m.flows, id)
		}
	}
}

// checked: a start with declared steps a principal sent, rated not refused.
func (m *gateFlowMemory) checked(principal, endpoint string, body []byte, verdict gateDecision) {
	payload, _ := decodeObject(body)
	if steps, _, present, refusal := rawFlowSteps(payload); endpoint != "core" || principal == "" || !present || refusal != nil || len(steps) == 0 || verdict == gateRefuse {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune()
	key := sha256.Sum256(body)
	start, known := m.starts[key]
	switch {
	case known && start.principal != principal:
		principal = ""
	case !known && len(m.starts) >= gateFlowMax:
		return
	}
	m.starts[key] = gateFlowStart{principal: principal, until: m.now().Add(gateFlowLife())}
}

// covers: the step request continues a dialog this principal started with
// declared steps, and is exactly its next step for the form the flow shows.
// It reserves that step until its answer comes back.
func (m *gateFlowMemory) covers(principal, endpoint string, body []byte) bool {
	payload, ok := decodeObject(body)
	raw, _ := payload["path"].(string)
	target := rawFlowPath.FindStringSubmatch(raw)
	if endpoint != "core" || principal == "" || !ok || len(payload) != 3 || payload["method"] != http.MethodPost || target == nil || target[2] == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune()
	flow := m.flows[target[2][1:]]
	if flow == nil || flow.sending || flow.principal != principal || flow.base != target[1] || len(flow.steps) == 0 {
		return false
	}
	next := flow.steps[0]
	if !sameJSON(payload["body"], next.Body) || !rawFlowStepFits(flow.shown, next, flow.row) {
		return false
	}
	flow.sending = true
	return true
}

// answered: what a forwarded core request got back, as the Relay redacts
// it: a remembered start binds its flow id; a dialog's step moves it on, and
// anything else on that flow (a cancel, an end, an undeclared step, however
// its path is written) ends what the worker remembers of it.
func (m *gateFlowMemory) answered(request, response []byte) {
	payload, ok := decodeObject(request)
	if !ok {
		return
	}
	var envelope struct {
		OK   bool            `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(response, &envelope)
	answer, answered := rawFlowAnswerOf(envelope.Data)
	answered = answered && envelope.OK
	raw, _ := payload["path"].(string)
	decoded, _ := relayCorePath(raw)
	target := rawFlowPath.FindStringSubmatch(decoded)
	if target == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune()
	if target[2] == "" {
		key := sha256.Sum256(request)
		start, kept := m.starts[key]
		delete(m.starts, key)
		steps, base, _, refusal := rawFlowSteps(payload)
		if !kept || start.principal == "" || refusal != nil || !answered || answer.Type != "form" || len(m.flows) >= gateFlowMax || raw != decoded {
			return
		}
		startBody, _ := payload["body"].(map[string]any)
		m.flows[answer.FlowID] = &gateFlow{principal: start.principal, base: base, steps: steps, row: rawFlowRow(base, startBody), shown: answer, until: m.now().Add(gateFlowLife())}
		return
	}
	id := target[2][1:]
	flow := m.flows[id]
	if flow == nil {
		return
	}
	method, _ := payload["method"].(string)
	declared := flow.sending && raw == decoded && len(flow.steps) > 0 && strings.EqualFold(method, http.MethodPost) && sameJSON(payload["body"], flow.steps[0].Body)
	if !declared || !answered || answer.FlowID != id || answer.Type != "form" || len(flow.steps) == 1 {
		delete(m.flows, id)
		return
	}
	flow.steps, flow.shown, flow.sending = flow.steps[1:], answer, false
}
