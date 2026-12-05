package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Adding a Matter device by its pairing code (radio_codes.go; radio pairing
// spec, D4 option A). The codes are synthetic.

const matterTestCode = "34970112332"

func matterItem(payload string) string {
	return "[" + rawItem("", payload) + "]"
}

// matterHome: a fake home whose matter/commission answer is answer (nil:
// success), recording each commission sent.
func matterHome(answer any) (*fakeHA, *[]map[string]any) {
	f := newFakeHA()
	var sent []map[string]any
	f.extra = func(endpoint string, p map[string]any) (any, bool) {
		if endpoint != "ws" || p["type"] != matterCommission {
			return nil, false
		}
		sent = append(sent, p)
		if answer != nil {
			return answer, true
		}
		return nil, true
	}
	return f, &sent
}

// noMatterCode fails when anything HA NOVA shows names the code.
func noMatterCode(t *testing.T, what string, v any) {
	t.Helper()
	data, _ := json.Marshal(v)
	for _, form := range []string{matterTestCode, "3497-011-2332", "3497011"} {
		if strings.Contains(string(data), form) {
			t.Fatalf("%s shows the code: %s", what, data)
		}
	}
}

func TestMatterCommissionTiers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*fakeHA)
		tier  string
	}{
		{"a home without an unlock: one preview", nil, "preview"},
		{"an automation that unlocks on any trigger: typed", unlocksOnHall, "typed"},
		{"a script that unlocks: typed", func(f *fakeHA) { f.script("door", step("lock.unlock", "lock.front")) }, "typed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := matterHome(nil)
			if tc.setup != nil {
				tc.setup(f)
			}
			paths, _, _ := listeningRelay(t, f)
			exit, env := planRaw(t, paths, matterItem(`{"type":"matter/commission","code":"3497-011-2332"}`))
			if exit != verbExitConfirmation || env.Tier != tc.tier {
				t.Fatalf("exit %d tier %s reasons %s %+v", exit, env.Tier, reasonCodes(env), env.Error)
			}
			if tc.tier == "typed" && !strings.Contains(reasonCodes(env), reasonAccessLock) {
				t.Fatalf("typed without ACCESS_LOCK: %s", reasonCodes(env))
			}
			if !strings.Contains(env.Say, "Matter device by the code you gave") {
				t.Fatalf("say %q", env.Say)
			}
			noMatterCode(t, "the plan envelope", env)
			plan, err := readPlanFile(filepath.Join(planDir(paths), env.Plan.ID+".json"))
			var stored bytes.Buffer
			if err != nil || json.Compact(&stored, plan.RawRequests[0].Payload) != nil || stored.String() != `{"code":"34970112332","network_only":true,"type":"matter/commission"}` {
				t.Fatalf("stored request %s (%v)", plan.RawRequests[0].Payload, err)
			}
			noMatterCode(t, "the stored plan's hash, prompt, and reasons", []any{plan.Hash, plan.Prompt, plan.Reasons, plan.Basis})
			if !memberIntact(plan) {
				t.Fatal("the stored plan's fields don't make its hash")
			}
			check, err := gateVerdict("ws", plan.RawRequests[0].Payload, func() (*relaySession, error) { return newRelaySession(paths, verbOptions{}) })
			want := map[string]gateDecision{"preview": gatePass, "typed": gateTyped}[tc.tier]
			if err != nil || check.Verdict != want {
				t.Fatalf("gate %+v (%v), want %s", check, err, want)
			}
		})
	}
}

func TestMatterCommissionShapes(t *testing.T) {
	for name, items := range map[string]string{
		"Bluetooth (network_only false)":   matterItem(`{"type":"matter/commission","code":"34970112332","network_only":false}`),
		"another field":                    matterItem(`{"type":"matter/commission","code":"34970112332","ip_addr":"10.0.0.9"}`),
		"no pairing code":                  matterItem(`{"type":"matter/commission","code":"3497011233"}`),
		"with another step":                "[" + rawItem("", `{"type":"matter/commission","code":"34970112332"}`) + "," + rawItem("", `{"type":"input_boolean/create","name":"Guest"}`) + "]",
		"a field twice":                    matterItem(`{"type":"matter/commission","code":"34970112332","code":"34970112333"}`),
		"on the network by address":        matterItem(`{"type":"matter/commission_on_network","pin":34970112}`),
		"inside a collect_events envelope": matterItem(`{"message":{"type":"matter/commission","code":"34970112332","network_only":true},"collect_events":{"max_events":1}}`),
	} {
		t.Run(name, func(t *testing.T) {
			f, sent := matterHome(nil)
			paths, _, _ := listeningRelay(t, f)
			exit, env := planRaw(t, paths, items)
			if exit == verbExitConfirmation || exit == 0 || len(*sent) > 0 {
				t.Fatalf("planned: exit %d tier %s, sent %d", exit, env.Tier, len(*sent))
			}
			noMatterCode(t, "the refusal", env)
		})
	}
}

func TestMatterCommissionOnlyThroughAPlan(t *testing.T) {
	err, _ := relayRawChecks(runtimePaths{}, verbOptions{}, "ws", []byte(`{"type":"matter/commission","code":"34970112332","network_only":true}`))
	if err == nil || !strings.Contains(err.Error(), "plan raw") || strings.Contains(err.Error(), matterTestCode) {
		t.Fatalf("ha-nova relay: %v", err)
	}
}

func TestMatterCommissionApply(t *testing.T) {
	for _, tc := range []struct {
		name, status, say string
		answer            any
	}{
		{"accepted", "", "", nil},
		{"refused, Home Assistant's message repeating the code", "failed", "refused", fakeRelayFailure{"UPSTREAM_WS_COMMAND_ERROR", "HA rejected 'matter/commission': 1: commissioning with " + matterTestCode + " failed"}},
		{"the Relay stops waiting", "unverified", "still adding the device", fakeRelayFailure{"UPSTREAM_WS_TIMEOUT", "WS request timed out after 10000ms"}},
		{"the Relay fails otherwise", "unverified", "can't tell whether Home Assistant got the request", fakeRelayFailure{"UPSTREAM_ERROR", "boom " + matterTestCode}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, sent := matterHome(tc.answer)
			paths, _, _ := listeningRelay(t, f)
			_, env := planRaw(t, paths, matterItem(`{"type":"matter/commission","code":"`+matterTestCode+`"}`))
			_, applied := applyRaw(t, paths, env)
			if len(*sent) != 1 || (*sent)[0]["code"] != matterTestCode || (*sent)[0]["network_only"] != true {
				t.Fatalf("sent %v", *sent)
			}
			if tc.status == "" && applied.Error != nil || tc.status != "" && applied.Status != tc.status || !strings.Contains(applied.Say, tc.say) {
				t.Fatalf("status %q say %q, want %q / %q (%+v)", applied.Status, applied.Say, tc.status, tc.say, applied.Error)
			}
			noMatterCode(t, "the apply envelope", applied)
			if entries, _ := os.ReadDir(planDir(paths)); len(entries) > 0 {
				t.Fatalf("the plan file outlived its apply: %v", entries)
			}
		})
	}
}

func TestMatterCodeKeptOutOfThePublicHash(t *testing.T) {
	items := []rawRequest{{Endpoint: "ws", Payload: json.RawMessage(`{"code":"34970112332","network_only":true,"type":"matter/commission"}`)}}
	keyed := pairingKeyed(items, pairingMAC(items, "credential-a"))
	if strings.Contains(string(keyed[0].Payload), matterTestCode) || string(keyed[0].Payload) == string(pairingKeyed(items, pairingMAC(items, "credential-b"))[0].Payload) {
		t.Fatalf("keyed %s", keyed[0].Payload)
	}
	if string(items[0].Payload) != `{"code":"34970112332","network_only":true,"type":"matter/commission"}` {
		t.Fatalf("the sent request changed: %s", items[0].Payload)
	}
}

func TestMatterAnswerThroughTheApp(t *testing.T) {
	for response, want := range map[string]string{
		`{"ok":true,"data":{"node":"` + matterTestCode + `"}}`:                                                  `{"ok":true,"data":null}`,
		`{"ok":false,"error":{"code":"UPSTREAM_WS_COMMAND_ERROR","message":"bad code ` + matterTestCode + `"}}`: `{"ok":false,"error":{"code":"UPSTREAM_WS_COMMAND_ERROR","message":"Home Assistant did not add the device; its own message is not shown, as it can repeat the code"}}`,
		`{"ok":false,"error":{"code":"UPSTREAM_WS_TIMEOUT","message":"WS request timed out"}}`:                  `{"ok":false,"error":{"code":"UPSTREAM_WS_TIMEOUT","message":"the Relay stopped waiting; Home Assistant may still be adding the device"}}`,
	} {
		got, err := gateRedact(runtimePaths{}, "ws", []byte(`{"type":"matter/commission","code":"`+matterTestCode+`","network_only":true}`), []byte(response))
		if err != nil || string(got.(map[string][]byte)["response_b64"]) != want {
			t.Fatalf("%s: %v (%v)", response, got, err)
		}
	}
}

func TestExpiredMatterPlanGoesAtStart(t *testing.T) {
	paths := runtimePaths{CacheDir: t.TempDir()}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	write := func(id, payload string) string {
		path := filepath.Join(planDir(paths), id+".json")
		if err := os.MkdirAll(planDir(paths), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := writePlanFile(path, storedPlan{ID: id, Kind: "raw", ExpiresAt: past, RawRequests: []rawRequest{{Endpoint: "ws", Payload: json.RawMessage(payload)}}}); err != nil {
			t.Fatal(err)
		}
		return path
	}
	matter := write("p_matter", `{"type":"matter/commission","code":"34970112332","network_only":true}`)
	other := write("p_other", `{"type":"input_boolean/create","name":"Guest"}`)
	prunePairingCodes(paths)
	if _, err := os.Stat(matter); !os.IsNotExist(err) {
		t.Fatalf("the expired Matter plan is still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("an expired plan without a code went too: %v", err)
	}
}

const smartStartTestQR = "900132782003515253545541424344453132333435212223242500100435301537022065520001000000300578"

func TestSmartStartProvisioning(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*fakeHA)
		tier  string
	}{
		{"a home without an unlock: one preview", nil, "preview"},
		{"an automation that unlocks: typed", unlocksOnHall, "typed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeHA()
			var sent []map[string]any
			f.extra = func(endpoint string, p map[string]any) (any, bool) {
				if p["type"] == zwaveProvision {
					sent = append(sent, p)
					return nil, true
				}
				return nil, false
			}
			if tc.setup != nil {
				tc.setup(f)
			}
			paths, _, _ := listeningRelay(t, f)
			exit, env := planRaw(t, paths, matterItem(`{"type":"zwave_js/provision_smart_start_node","entry_id":"Ezw","qr_code_string":"`+smartStartTestQR+`"}`))
			if exit != verbExitConfirmation || env.Tier != tc.tier || !strings.Contains(env.Say, "Z-Wave device by SmartStart") {
				t.Fatalf("exit %d tier %s say %q %+v", exit, env.Tier, env.Say, env.Error)
			}
			noSmartStartCode(t, "the plan envelope", env)
			plan, _ := readPlanFile(filepath.Join(planDir(paths), env.Plan.ID+".json"))
			payload, _ := decodeObject(plan.RawRequests[0].Payload)
			info, _ := payload["qr_provisioning_information"].(map[string]any)
			if _, raw := payload["qr_code_string"]; raw || info["dsk"] != "51525-35455-41424-34445-31323-33435-21222-32425" {
				t.Fatalf("stored %s", plan.RawRequests[0].Payload)
			}
			noSmartStartCode(t, "the stored plan's hash and prompt", []any{plan.Hash, plan.Prompt, plan.Reasons})
			if !memberIntact(plan) {
				t.Fatal("the stored plan's fields don't make its hash")
			}
			check, err := gateVerdict("ws", plan.RawRequests[0].Payload, func() (*relaySession, error) { return newRelaySession(paths, verbOptions{}) })
			if want := map[string]gateDecision{"preview": gatePass, "typed": gateTyped}[tc.tier]; err != nil || check.Verdict != want {
				t.Fatalf("gate %+v (%v), want %s", check, err, want)
			}
			if tc.tier == "preview" {
				_, applied := applyRaw(t, paths, env)
				if applied.Error != nil || len(sent) != 1 || sent[0]["entry_id"] != "Ezw" {
					t.Fatalf("apply %+v, sent %v", applied.Error, sent)
				}
				noSmartStartCode(t, "the apply envelope", applied)
			}
		})
	}
}

func TestSmartStartShapes(t *testing.T) {
	for name, payload := range map[string]string{
		"an S2-only code":                        `{"type":"zwave_js/provision_smart_start_node","entry_id":"Ezw","qr_code_string":"900032782003515253545541424344453132333435212223242500100435301537022065520001000000300578"}`,
		"a placeholder device named":             `{"type":"zwave_js/provision_smart_start_node","entry_id":"Ezw","qr_code_string":"` + smartStartTestQR + `","device_name":"Hall switch"}`,
		"no entry":                               `{"type":"zwave_js/provision_smart_start_node","qr_code_string":"` + smartStartTestQR + `"}`,
		"a planned entry":                        `{"type":"zwave_js/provision_smart_start_node","entry_id":"Ezw","planned_provisioning_entry":{"dsk":"51525-35455-41424-34445-31323-33435-21222-32425","securityClasses":[0]}}`,
		"classic inclusion":                      `{"type":"zwave_js/add_node","entry_id":"Ezw"}`,
		"information without its product fields": `{"type":"zwave_js/provision_smart_start_node","entry_id":"Ezw","qr_provisioning_information":{"version":1,"dsk":"51525-35455-41424-34445-31323-33435-21222-32425"}}`,
		"information with its version as text":   `{"type":"zwave_js/provision_smart_start_node","entry_id":"Ezw","qr_provisioning_information":{"version":"1","securityClasses":[0],"requestedSecurityClasses":[0],"dsk":"51525-35455-41424-34445-31323-33435-21222-32425","genericDeviceClass":1,"specificDeviceClass":1,"installerIconType":1,"manufacturerId":1,"productType":1,"productId":1,"applicationVersion":"1.0"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHA()
			paths, _, sent := listeningRelay(t, f)
			exit, env := planRaw(t, paths, matterItem(payload))
			if exit == verbExitConfirmation || exit == 0 || sent() > 0 {
				t.Fatalf("planned: exit %d tier %s", exit, env.Tier)
			}
			noSmartStartCode(t, "the refusal", env)
		})
	}
}

func noSmartStartCode(t *testing.T, what string, v any) {
	t.Helper()
	data, _ := json.Marshal(v)
	for _, form := range []string{"51525-35455", "5152535455", smartStartTestQR[:30]} {
		if strings.Contains(string(data), form) {
			t.Fatalf("%s shows the code: %s", what, data)
		}
	}
}

func TestSmartStartKeysHiddenInAnswers(t *testing.T) {
	got := string(redactSecrets([]byte(`[{"id":"d1","identifiers":[["zwave_js","provision_51525-35455-41424-34445-31323-33435-21222-32425"]]},{"dsk":"51525-35455-41424-34445-31323-33435-21222-32425","nodeId":4}]`), true))
	if strings.Contains(got, "51525") || !strings.Contains(got, "provision_") {
		t.Fatalf("redacted %s", got)
	}
}

func TestPairingAskedAlone(t *testing.T) {
	f, _ := matterHome(nil)
	paths, _, _ := listeningRelay(t, f)
	ask, err := gatePrepareAsk(paths, "Laptop", []gateAskRequest{
		{Endpoint: "ws", Body: []byte(`{"type":"matter/commission","code":"` + matterTestCode + `","network_only":true}`)},
		{Endpoint: "ws", Body: []byte(`{"type":"input_boolean/create","name":"Guest"}`)},
	})
	if err != nil || ask.Verdict != gateRefuse || ask.Body != "" {
		t.Fatalf("bundled ask: %+v %v", ask, err)
	}
}
