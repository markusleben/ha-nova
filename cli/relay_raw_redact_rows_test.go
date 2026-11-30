package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// A response's list is redacted row by row: a row that spells no secret and
// no escape stays its own bytes, every other row is redacted as it is in the
// whole response (MAR-307: a large home's registry and state list).
func TestRedactListRowsOnTheirOwn(t *testing.T) {
	mustJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	plain := `{"entity_id":"light.a","platform":"mqtt","unique_id":"u1","options":{},"name":"Küche <1> & 2"}`
	repeated := `{"entity_id":"light.b","platform":"mqtt","platform":"hue"}`
	rows := []string{
		plain,
		repeated,
		`{"entity_id":"sensor.p","platform":"mobile_app","unique_id":"abc123webhook_battery"}`,
		`{"entity_id":"lock.front","options":{"lock":{"default_code":"4711"}}}`,
		`{"entity_id":"camera.door","state":"idle","attributes":{"access_token":"tok123","entity_picture":"/api/camera_proxy/camera.door?token=tok123"}}`,
		// A snapshot kept as a JSON string: only its escapes say what it holds.
		mustJSON(map[string]any{"id": "s1", "data": mustJSON(map[string]any{"topic": "homeassistant/alarm_control_panel/a/config", "payload": mustJSON(map[string]any{"name": "Alarm", "code": "1234"})})}),
	}
	list := "[" + strings.Join(rows, ",") + "]"
	bodies := map[string]string{
		"ws list":              `{"ok":true,"data":` + list + `}`,
		"core list":            `{"ok":true,"data":{"status":200,"body":` + list + `}}`,
		"compact registry":     `{"ok":true,"data":{"entity_categories":{"0":"config"},"entities":` + list + `}}`,
		"bare list":            list,
		"a flow form is whole": `{"ok":true,"data":{"type":"form","data_schema":[{"name":"password","default":"s3cr3t"},{"name":"host","default":"h"}]}}`,
		"an event list":        `{"ok":true,"data":[{"event_type":"mobile_app_notification_action","data":{"webhook_id":"wh-777","action":"A"}},{"event_type":"state_changed","data":{}}]}`,
		// redactValue folds an event name's case: so does the row guard.
		"a mixed-case event":       `{"ok":true,"data":[{"platform":"mobile_app","unique_id":"abc123webhook_battery"},{"event_type":"Mobile_App_Notification_Action","data":{"webhook_id":"wh-777"}}]}`,
		"a mixed-case event alone": `{"ok":true,"data":[{"event_type":"state_changed","data":{}},{"event_type":"IOS.NOTIFICATION.SENT","data":{"webhook_id":"wh-777"}}]}`,
	}
	for name, body := range bodies {
		for _, nonces := range []bool{false, true} {
			got := redactSecrets([]byte(body), nonces)
			whole := redactFrom([]byte(body), nonces, -1)
			var a, b any
			if err := json.Unmarshal(got, &a); err != nil {
				t.Fatalf("%s: not JSON: %v\n%s", name, err, got)
			}
			if err := json.Unmarshal(whole, &b); err != nil || !reflect.DeepEqual(a, b) {
				t.Errorf("%s nonces=%v: row by row differs from the whole\n got %s\nwant %s", name, nonces, got, whole)
			}
			for _, secret := range []string{"abc123webhook", "4711", "tok123", "1234", "s3cr3t", "wh-777"} {
				if bytes.Contains(got, []byte(secret)) {
					t.Errorf("%s nonces=%v: %s left in %s", name, nonces, secret, got)
				}
			}
			if strings.Contains(body, plain) && (!bytes.Contains(got, []byte(plain)) || !bytes.Contains(got, []byte(repeated))) {
				t.Errorf("%s: a row without a secret was written again: %s", name, got)
			}
		}
	}
}

// A malformed row is still never rewritten into a valid answer.
func TestRedactListMalformedStays(t *testing.T) {
	for _, body := range []string{
		`{"ok":true,"data":[{"platform":"mobile_app","unique_id":"x"},{"a":]}`,
		`{"ok":true,"data":[{"platform":"mobile_app","unique_id":"x"}]} trailing`,
	} {
		if got := redactSecrets([]byte(body), false); string(got) != body {
			t.Errorf("malformed %q became %q", body, got)
		}
	}
}

// A row Decode refuses, nested past its depth limit, sends the whole answer
// down the full walk: it comes out exactly as the whole walk writes it.
func TestRedactListDeepRowFallsBack(t *testing.T) {
	for _, depth := range []int{9990, 10001} {
		deep := strings.Repeat("[", depth) + strings.Repeat("]", depth)
		body := `{"ok":true,"data":[{"platform":"mobile_app","x":` + deep + `,"default_code":"4711"},{"lock":{"default_code":"9999"}}]}`
		if got := redactSecrets([]byte(body), false); !bytes.Equal(got, redactFrom([]byte(body), false, -1)) {
			t.Errorf("depth %d: the answer differs from the full walk", depth)
		}
	}
}

// The guard finds a word across its windows, and in any case Go folds.
func TestMayHoldSecretWindows(t *testing.T) {
	pad := strings.Repeat("x", 64<<10-4)
	for _, body := range []string{pad + "mobile_app", pad + pad + "\"Camera.door", strings.Repeat("y", 200<<10) + "MOBILE_APP"} {
		if !mayHoldSecret([]byte(body), false) {
			t.Errorf("missed the word at %d bytes", len(body))
		}
	}
	if !mayHoldSecret([]byte(`?to\u212aen=1`), true) {
		t.Error("missed an escaped token name")
	}
	if !mayHoldSecret([]byte("?to\u212aen=1"), true) { // the Kelvin sign folds to k
		t.Error("missed a Kelvin-sign token name")
	}
	if mayHoldSecret([]byte(pad+pad), true) {
		t.Error("found a word in padding")
	}
}
