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
// memory only, a start it rated for a device (/check) and the flow id its
// answer named (/redact, matched on the exact start bytes), and lets a later
// step through without a grant only for that device, while the flow shows
// the next declared step, with exactly the declared body. Anything else is
// rated on its own; a restart forgets every dialog (fail closed).

type gateFlowStart struct {
	device string
	until  time.Time
}

type gateFlow struct {
	device, base string
	steps        []rawFlowStep
	row          *rawFlowStepRow
	shown        rawFlowAnswer // the form the flow showed last
	until        time.Time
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

// checked: a start with declared steps a device sent, rated not refused.
func (m *gateFlowMemory) checked(device, endpoint string, body []byte, verdict gateDecision) {
	payload, _ := decodeObject(body)
	if steps, _, present, refusal := rawFlowSteps(payload); endpoint != "core" || device == "" || !present || refusal != nil || len(steps) == 0 || verdict == gateRefuse {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune()
	m.starts[sha256.Sum256(body)] = gateFlowStart{device: device, until: m.now().Add(gateFlowLife())}
}

// covers: the step request continues a dialog this device started with
// declared steps, and is exactly its next step for the form the flow shows.
func (m *gateFlowMemory) covers(device, endpoint string, body []byte) bool {
	payload, ok := decodeObject(body)
	raw, _ := payload["path"].(string)
	target := rawFlowPath.FindStringSubmatch(raw)
	if endpoint != "core" || device == "" || !ok || len(payload) != 3 || payload["method"] != http.MethodPost || target == nil || target[2] == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune()
	flow := m.flows[target[2][1:]]
	if flow == nil || flow.device != device || flow.base != target[1] || len(flow.steps) == 0 {
		return false
	}
	next := flow.steps[0]
	return sameJSON(payload["body"], next.Body) && rawFlowStepFits(flow.shown, next, flow.row)
}

// answered: what a forwarded core request got back, as the Relay redacts
// it: a remembered start binds its flow id; a dialog's step moves it on, and
// anything else on that flow (a cancel, an end, an undeclared step) ends
// what the worker remembers of it.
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
	target := rawFlowPath.FindStringSubmatch(raw)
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
		if !kept || refusal != nil || !answered || answer.Type != "form" {
			return
		}
		startBody, _ := payload["body"].(map[string]any)
		m.flows[answer.FlowID] = &gateFlow{device: start.device, base: base, steps: steps, row: rawFlowRow(base, startBody), shown: answer, until: m.now().Add(gateFlowLife())}
		return
	}
	id := target[2][1:]
	flow := m.flows[id]
	if flow == nil {
		return
	}
	method, _ := payload["method"].(string)
	declared := len(flow.steps) > 0 && strings.EqualFold(method, http.MethodPost) && sameJSON(payload["body"], flow.steps[0].Body)
	if !declared || !answered || answer.FlowID != id || answer.Type != "form" || len(flow.steps) == 1 {
		delete(m.flows, id)
		return
	}
	flow.steps, flow.shown = flow.steps[1:], answer
}
