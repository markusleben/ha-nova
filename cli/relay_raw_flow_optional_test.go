package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// samsungtvAuthForm: SamsungTV Smart's reconfigure_auth form (#1390): a
// choice, an optional API key, and an optional SmartThings entry.
func samsungtvAuthForm(apiKey map[string]any) []any {
	return []any{
		map[string]any{"name": "auth_method", "required": true, "selector": map[string]any{"select": map[string]any{"options": []any{"none", "pat"}}}},
		apiKey,
		map[string]any{"name": "st_entry_unique_id", "optional": true, "selector": map[string]any{"select": map[string]any{"options": []any{}}}},
	}
}

func flowFormAnswer(t *testing.T, id string, schema []any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(map[string]any{"status": 200, "body": map[string]any{"type": "form", "flow_id": id, "handler": "samsungtv_smart", "step_id": "reconfigure_auth", "data_schema": schema}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A form's secret field that the step can go without (optional, or shown
// only for some values, its section's condition too, which the hand-off
// names) asks to be left out; one the form requires, always shown, keeps the
// hand-off to Home Assistant, a default or not, and so does a field that
// says neither (fail closed).
func TestFlowFormSecretAskLeavesOutWhatTheStepCanGoWithout(t *testing.T) {
	key := func(extra map[string]any) map[string]any {
		field := map[string]any{"name": "api_key", "type": "string"}
		for k, v := range extra {
			field[k] = v
		}
		return field
	}
	pat := map[string]any{"field": "auth_method", "value": "pat"}
	for _, tc := range []struct {
		name         string
		schema       []any
		field, shown string
		optional     bool
	}{
		{"optional", samsungtvAuthForm(key(map[string]any{"optional": true})), "api_key", "", true},
		{"optional with an empty default", samsungtvAuthForm(key(map[string]any{"optional": true, "default": ""})), "api_key", "", true},
		{"optional, shown for another choice", samsungtvAuthForm(key(map[string]any{"optional": true, "visible": pat})), "api_key", "", true},
		{"required", samsungtvAuthForm(key(map[string]any{"required": true})), "api_key", "", false},
		{"required with a default", samsungtvAuthForm(key(map[string]any{"required": true, "default": "x"})), "api_key", "", false},
		{"required, shown for another choice", samsungtvAuthForm(key(map[string]any{"required": true, "visible": pat})), "api_key", "api_key", true},
		{"required, shown for a list of conditions", samsungtvAuthForm(key(map[string]any{"required": true, "visible": []any{pat}})), "api_key", "api_key", true},
		{"required, never shown", samsungtvAuthForm(key(map[string]any{"required": true, "visible": false})), "api_key", "api_key", true},
		{"required, always shown", samsungtvAuthForm(key(map[string]any{"required": true, "visible": true})), "api_key", "", false},
		{"required, an empty condition list", samsungtvAuthForm(key(map[string]any{"required": true, "visible": []any{}})), "api_key", "", false},
		{"neither required nor optional", samsungtvAuthForm(key(nil)), "api_key", "", false},
		{"optional and marked both", samsungtvAuthForm(key(map[string]any{"optional": true, "required": true})), "api_key", "", false},
		{"in a section shown for another choice", []any{map[string]any{"name": "cloud", "type": "expandable", "visible": pat, "schema": []any{key(map[string]any{"required": true})}}}, "api_key", "api_key", true},
		{"in an always shown section", []any{map[string]any{"name": "cloud", "type": "expandable", "schema": []any{key(map[string]any{"required": true})}}}, "api_key", "", false},
		{"one optional, one required", append(samsungtvAuthForm(key(map[string]any{"optional": true})), map[string]any{"name": "password", "required": true, "type": "string"}), "password", "", false},
		{"two optional", append(samsungtvAuthForm(key(map[string]any{"optional": true})), map[string]any{"name": "token", "optional": true, "type": "string"}), "api_key, token", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths, _ := rawRelay(t, nil)
			_, asks, unkept := flowAnswered(paths, http.MethodPost, "/api/config/config_entries/flow/f1", flowFormAnswer(t, "f1", tc.schema))
			if unkept != nil || asks == nil || asks.field != tc.field || asks.shown != tc.shown || asks.optional != tc.optional {
				t.Fatalf("asks %+v, unkept %v", asks, unkept)
			}
			secrets, err := readFlowForm(paths, "f1")
			if err != nil || len(secrets) == 0 {
				t.Fatalf("kept %v, %v", secrets, err)
			}
			if next := asks.next(); tc.shown != "" && !strings.Contains(next, "api_key shows only for some choices on this form and is needed when it shows: leave it out only with choices that hide it") {
				t.Fatalf("next %q", next)
			}
		})
	}
}

// A form HA NOVA couldn't keep keeps the strict hand-off: a later plan
// couldn't check its secret fields, so none is left out there.
func TestFlowFormNotKeptHandsOffEvenAnOptionalSecret(t *testing.T) {
	paths, _ := rawRelay(t, nil)
	if err := os.MkdirAll(paths.CacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(flowFormDir(paths), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, asks, unkept := flowAnswered(paths, http.MethodPost, "/api/config/config_entries/flow/f1",
		flowFormAnswer(t, "f1", samsungtvAuthForm(map[string]any{"name": "api_key", "optional": true, "type": "string"})))
	if unkept == nil || asks == nil || asks.optional || !strings.Contains(asks.next(), "needs api_key") {
		t.Fatalf("asks %+v, unkept %v", asks, unkept)
	}
}

// #1390: a config (reconfigure too), options, subentry, or repair step whose
// form has a secret field it can go without is planned with that field left
// out, empty, or null; any value in it is still refused, also one a visible
// condition would hide, since it would have passed through the chat.
func TestPlanRawFlowStepWithoutItsOptionalSecret(t *testing.T) {
	for base, place := range map[string]string{
		"/api/config/config_entries/flow":            "Settings > Devices & services",
		"/api/config/config_entries/options/flow":    "Settings > Devices & services",
		"/api/config/config_entries/subentries/flow": "Settings > Devices & services",
		"/api/repairs/issues/fix":                    "Settings > System > Repairs",
	} {
		for _, apiKey := range []map[string]any{
			{"name": "api_key", "optional": true, "type": "string"},
			{"name": "api_key", "required": true, "type": "string", "visible": map[string]any{"field": "auth_method", "value": "pat"}},
		} {
			paths, sent := rawRelay(t, nil)
			flow := base + "/f1"
			_, asks, unkept := flowAnswered(paths, http.MethodGet, flow, flowFormAnswer(t, "f1", samsungtvAuthForm(apiKey)))
			if unkept != nil || asks == nil || !asks.optional {
				t.Fatalf("%s: asks %+v, unkept %v", base, asks, unkept)
			}
			next := asks.next()
			if !strings.Contains(next, "never ask the user for api_key") || !strings.Contains(next, "Leave api_key out of the step") ||
				!strings.Contains(next, place) || !strings.Contains(next, "core DELETE "+flow) || strings.Contains(next, "needs api_key") {
				t.Fatalf("%s: next %q", base, next)
			}
			step := func(body string) string {
				return `[{"endpoint":"core","payload":{"method":"POST","path":"` + flow + `","body":` + body + `}}]`
			}
			for _, body := range []string{`{"auth_method":"none"}`, `{"auth_method":"none","api_key":""}`, `{"auth_method":"none","api_key":null}`} {
				if exit, env := planRaw(t, paths, step(body)); exit != verbExitConfirmation {
					t.Fatalf("%s %s: exit %d %+v", base, body, exit, env.Error)
				}
			}
			for _, body := range []string{`{"auth_method":"none","api_key":"abc123"}`, `{"auth_method":"pat","api_key":"abc123"}`, `{"auth_method":"none","api_key":" "}`, `{"auth_method":"none","api_key":["abc123"]}`} {
				if exit, env := planRaw(t, paths, step(body)); exit != verbExitRefused || env.Error == nil || !strings.Contains(env.Error.Message, `"api_key"`) {
					t.Fatalf("%s %s: exit %d %+v", base, body, exit, env.Error)
				}
			}
			if len(sent()) != 0 {
				t.Fatalf("%s: planning sent %v", base, sent())
			}
		}
	}
}

// #1390 as it happened: a reconfigure flow's menu choice answers with a
// form whose API key is optional; the apply's next step says to leave it
// out, not to finish in Home Assistant.
func TestPlanRawReconfigureMenuChoiceToAnOptionalSecretForm(t *testing.T) {
	paths, _ := rawRelay(t, map[string]func(map[string]any) any{
		"POST /api/config/config_entries/flow/f1": func(map[string]any) any {
			var form map[string]any
			_ = json.Unmarshal(flowFormAnswer(t, "f1", samsungtvAuthForm(map[string]any{"name": "api_key", "optional": true, "default": "", "type": "string"})), &form)
			return form
		},
	})
	_, env := planRaw(t, paths, `[{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/flow/f1","body":{"next_step_id":"reconfigure_auth"}}}]`)
	exit, env := applyRaw(t, paths, env)
	if exit != 0 || !strings.Contains(env.NextStep, "Leave api_key out of the step") || strings.Contains(env.NextStep, "needs api_key") {
		t.Fatalf("exit %d next_step %q %+v", exit, env.NextStep, env.Error)
	}
	if exit, env := planRaw(t, paths, `[{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/flow/f1","body":{"auth_method":"none"}}}]`); exit != verbExitConfirmation {
		t.Fatalf("the step without the key: exit %d %+v", exit, env.Error)
	}
}
