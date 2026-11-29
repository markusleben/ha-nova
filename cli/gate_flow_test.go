package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The worker lets a dialog's declared step through only for the device that
// started it, while the flow shows that step, with exactly its body
// (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2).

const flowStartBytes = `{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"zha","issue_id":"x"},"steps":[{"step_id":"confirm","body":{"ok":"yes"}},{"step_id":"done","body":{}}]}`

func flowAnswer(id, typ, step string) []byte {
	return []byte(`{"ok":true,"data":{"status":200,"body":{"flow_id":"` + id + `","type":"` + typ + `","step_id":"` + step + `","data_schema":[]}}}`)
}

func TestGateFlowCoversOnlyTheDeclaredStep(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	m := newGateFlowMemory(func() time.Time { return at })
	step := []byte(`{"method":"POST","path":"/api/repairs/issues/fix/f1","body":{"ok":"yes"}}`)
	m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	if m.covers("dev-a", "core", step) {
		t.Fatal("a start the worker never rated for a device binds nothing")
	}
	m.checked("dev-a", "core", []byte(flowStartBytes), gateTyped)
	m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	for name, c := range map[string]struct {
		device string
		body   string
	}{
		"another device": {"dev-b", string(step)},
		"another body":   {"dev-a", `{"method":"POST","path":"/api/repairs/issues/fix/f1","body":{"ok":"no"}}`},
		"another flow":   {"dev-a", `{"method":"POST","path":"/api/repairs/issues/fix/f2","body":{"ok":"yes"}}`},
		"another kind":   {"dev-a", `{"method":"POST","path":"/api/config/config_entries/flow/f1","body":{"ok":"yes"}}`},
		"a GET":          {"dev-a", `{"method":"GET","path":"/api/repairs/issues/fix/f1"}`},
		"no device":      {"", string(step)},
	} {
		if m.covers(c.device, "core", []byte(c.body)) {
			t.Errorf("%s: covered", name)
		}
	}
	if !m.covers("dev-a", "core", step) {
		t.Fatal("the declared step must pass")
	}
	m.answered(step, flowAnswer("f1", "form", "other"))
	if m.covers("dev-a", "core", []byte(`{"method":"POST","path":"/api/repairs/issues/fix/f1","body":{}}`)) {
		t.Fatal("a flow that shows another step than declared is rated alone")
	}
}

func TestGateFlowEndsWithTheDialogOrItsLife(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	m := newGateFlowMemory(func() time.Time { return at })
	step := []byte(`{"method":"POST","path":"/api/repairs/issues/fix/f1","body":{"ok":"yes"}}`)
	start := func() {
		m.checked("dev-a", "core", []byte(flowStartBytes), gateTyped)
		m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	}
	start()
	m.answered([]byte(`{"method":"DELETE","path":"/api/repairs/issues/fix/f1"}`), []byte(`{"ok":true,"data":{"status":200,"body":{}}}`))
	if m.covers("dev-a", "core", step) {
		t.Fatal("a cancelled dialog covers nothing")
	}
	start()
	at = at.Add(gateFlowLife() + time.Second)
	if m.covers("dev-a", "core", step) {
		t.Fatal("an expired dialog covers nothing")
	}
	m.checked("dev-a", "core", []byte(flowStartBytes), gateRefuse)
	m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	if m.covers("dev-a", "core", step) {
		t.Fatal("a refused start binds nothing")
	}
}

func TestGateRatesADialogWithItsSteps(t *testing.T) {
	closed := func() (*relaySession, error) { return nil, http.ErrServerClosed }
	start := `{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"homematicip_local","issue_id":"devices_delayed|HmIP-RF|000A1B2C3D4E5F"},"steps":[{"step_id":"set_name","body":%s}]}`
	for body, want := range map[string]gateDecision{
		`{"device_name":"Bad Heizung"}`:                       gatePass,
		`{"device_name":"Bad Heizung","delete_device":"yes"}`: gateTyped,
		`{"device_name":true}`:                                gateTyped,
	} {
		if check, _ := gateVerdict("core", []byte(fmt.Sprintf(start, body)), closed); check.Verdict != want {
			t.Errorf("step %s: %s, want %s", body, check.Verdict, want)
		}
	}
	unknown := `{"method":"POST","path":"/api/repairs/issues/fix","body":{"handler":"zha","issue_id":"x"},"steps":[{"step_id":"confirm","body":{}}]}`
	if check, _ := gateVerdict("core", []byte(unknown), closed); check.Verdict != gateTyped {
		t.Errorf("an unreviewed repair dialog: %s", check.Verdict)
	}
	if check, _ := gateVerdict("core", []byte(`{"method":"POST","path":"/api/repairs/issues/fix","body":{},"steps":"x"}`), closed); check.Verdict != gateRefuse {
		t.Errorf("malformed steps: %s", check.Verdict)
	}
}

func TestGateFlowBindsNeitherOfTwoStartersNorAStepTwice(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	step := []byte(`{"method":"POST","path":"/api/repairs/issues/fix/f1","body":{"ok":"yes"}}`)
	m := newGateFlowMemory(func() time.Time { return at })
	m.checked("device:a", "core", []byte(flowStartBytes), gateTyped)
	m.checked("device:b", "core", []byte(flowStartBytes), gateTyped)
	m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	if m.covers("device:a", "core", step) || m.covers("device:b", "core", step) {
		t.Fatal("a start two principals sent binds neither")
	}
	m = newGateFlowMemory(func() time.Time { return at })
	m.checked("device:a", "core", []byte(flowStartBytes), gateTyped)
	m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	if !m.covers("device:a", "core", step) || m.covers("device:a", "core", step) {
		t.Fatal("a declared step passes once until its answer comes back")
	}
	m.answered(step, flowAnswer("f1", "form", "done"))
	if !m.covers("device:a", "core", []byte(`{"method":"POST","path":"/api/repairs/issues/fix/f1","body":{}}`)) {
		t.Fatal("the answer moves the dialog on to its next declared step")
	}
	m = newGateFlowMemory(func() time.Time { return at })
	m.checked("shared", "core", []byte(flowStartBytes), gateTyped)
	m.answered([]byte(flowStartBytes), flowAnswer("f1", "form", "confirm"))
	m.answered([]byte(`{"method":"POST","path":"/api/repairs/issues/fix/f1?x=1","body":{"ok":"yes"}}`), flowAnswer("f1", "form", "confirm"))
	if m.covers("shared", "core", step) {
		t.Fatal("a request on the flow written another way ends what the worker remembers")
	}
	for i := range gateFlowMax + 1 {
		m.checked("shared", "core", []byte(strings.Replace(flowStartBytes, `"x"`, `"x`+strconv.Itoa(i)+`"`, 1)), gateTyped)
	}
	if len(m.starts) > gateFlowMax {
		t.Fatalf("%d starts remembered", len(m.starts))
	}
}

func TestGatePrincipal(t *testing.T) {
	for raw, want := range map[string]string{
		`{"kind":"device","device_id":"d1"}`: "device:d1",
		`{"kind":"shared"}`:                  "shared",
		`{"kind":"device"}`:                  "",
		`{"kind":"other"}`:                   "",
		`null`:                               "",
		``:                                   "",
	} {
		if got := gatePrincipal(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %q", raw, got)
		}
	}
}
