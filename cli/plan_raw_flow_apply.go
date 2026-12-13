package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// runFlowSteps sends a dialog's declared steps after its start answered
// (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2), each only while the
// flow the start opened shows exactly the form it was confirmed for,
// through the raw guard (the live form's secret fields included), and never
// with an ask of its own: a step the App holds (428) stops the run. A form
// other than the declared one stops it too. A stopped dialog is cancelled.
// It returns the last answer and, when it stopped, the item's status and why.
func runFlowSteps(paths runtimePaths, s *relaySession, base string, start map[string]any, steps []rawFlowStep, data json.RawMessage) (json.RawMessage, string, string) {
	startBody, _ := start["body"].(map[string]any)
	row := rawFlowRow(base, startBody)
	opened, ok := rawFlowAnswerOf(data)
	if !ok {
		return data, "rejected", "the dialog answered without a form for its first declared step, so nothing more was sent"
	}
	path := base + "/" + opened.FlowID
	for i, step := range steps {
		answer, ok := rawFlowAnswerOf(data)
		stop := func(status, why string) (json.RawMessage, string, string) {
			if ok && (answer.Type == "create_entry" || answer.Type == "abort") {
				return data, status, why
			}
			cancel, _ := json.Marshal(map[string]any{"method": http.MethodDelete, "path": path})
			gone, err := s.sendWriteOnce("core", cancel, "")
			if done, _ := rawSent("core", cancel, gone, err); done == "done" {
				return data, status, why + "; HA NOVA cancelled the unfinished dialog"
			}
			return data, status, why + "; HA NOVA couldn't cancel the unfinished dialog, so it may stay open in Home Assistant until it times out"
		}
		switch {
		case !ok || answer.FlowID != opened.FlowID:
			return stop("diverged", fmt.Sprintf("the dialog didn't answer with the form %q the user confirmed (declared step %d), so nothing more was sent", step.StepID, i+1))
		case !rawFlowStepFits(answer, step, row):
			return stop("diverged", fmt.Sprintf("the dialog showed %s %q instead of the form %q the user confirmed, so nothing more was sent", answer.Type, answer.StepID, step.StepID))
		}
		if _, _, unkept := flowAnswered(paths, http.MethodPost, base, data); unkept != nil {
			if s.flowForms == nil {
				s.flowForms = map[string]error{}
			}
			s.flowForms[path] = unkept
		}
		if why := flowStepClears(paths, opened.FlowID, step.StepID, step.Body); why != "" {
			return stop("refused", why)
		}
		raw, _ := json.Marshal(map[string]any{"method": http.MethodPost, "path": path, "body": step.Body})
		body, refusal, err := guardRawRequestIn(s, "core", raw)
		switch {
		case refusal != nil:
			return stop("refused", refusal.Error())
		case err != nil:
			return stop("not_sent", err.Error())
		}
		next, werr := s.sendWriteOnce("core", body, "")
		var held *relayCallError
		if errors.As(werr, &held) && held.code == "GATE_APPROVAL_REQUIRED" {
			return stop("held", fmt.Sprintf("the NOVA App asked for a new confirmation before declared step %d (it may have restarted, or the dialog took too long), so nothing more was sent", i+1))
		}
		if status, why := rawSent("core", body, next, werr); status != "done" {
			if status == "unknown" { // never cancelled or sent again: it may have gone through
				return next, status, why
			}
			return stop(status, why)
		}
		data = next
	}
	return data, "", ""
}

// gateCarriesSteps: a gated App rates a dialog's declared steps with its
// start (GET /health flows 1). An older App drops them and would rate the
// start alone, so such a plan is refused before anything is sent.
func (s *relaySession) gateCarriesSteps() error {
	on, err := s.gateOn()
	if err != nil || !on {
		return err
	}
	ctx, cancel := context.WithTimeout(planAsks, afterCheck)
	defer cancel()
	var health struct {
		Flows int `json:"flows"`
	}
	if err := s.readHealth(ctx, &health); err != nil {
		return err
	}
	if health.Flows != 1 {
		return refusedWith("FLOW_STEPS_NEED_APP_UPDATE", "this NOVA App can't confirm a dialog together with its steps",
			"Tell the user nothing changed: their NOVA App needs an update to confirm a whole dialog at once (ha-nova update). Until then, plan the dialog's start alone, apply it, then plan each step with the flow id it answered.")
	}
	return nil
}
