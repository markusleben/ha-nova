package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An address that parses as Home Assistant reads it keeps its user, host,
// and path, its password hidden; any other with a password (one Go refuses
// or cuts short, characters urlsplit drops, a template around it) is
// hidden whole; one without a password stays as it is.
func TestMaskURLPassword(t *testing.T) {
	h := secretHidden
	for in, want := range map[string]string{
		"rtsp://admin:hunter2@192.168.1.20:554/stream":            "rtsp://admin:" + h + "@192.168.1.20:554/stream",
		"RTSP://Admin:Pw@cam":                                     "RTSP://Admin:" + h + "@cam",
		"ftp://:pw@host":                                          "ftp://:" + h + "@host",
		"rtsp://u:pw@cam/a@b?x=1":                                 "rtsp://u:" + h + "@cam/a@b?x=1",
		"rtsp://u:p%40ss@[fe80::1]:554/x":                         "rtsp://u:" + h + "@[fe80::1]:554/x",
		"rtsp://admin:p@ss@cam/live":                              "rtsp://admin:" + h + "@cam/live",
		"mqtt://u:p#ss@broker":                                    h,
		"https://admin:2024#pw@host/x":                            h,
		"  rtsp://u:pw@cam":                                       h,
		"rt\tsp://u:pw@cam":                                       h,
		"rtsp://admin:hunter2@{{ states('input_text.ip') }}/s":    h,
		"{{ 'rtsp://admin:hunter2@' ~ states('input_text.ip') }}": h,
		"rtsp://192.168.1.20:554/stream":                          "rtsp://192.168.1.20:554/stream",
		"rtsp://admin@cam/stream":                                 "rtsp://admin@cam/stream",
		"http://cam/snapshot.jpg":                                 "http://cam/snapshot.jpg",
		"not an address":                                          "not an address",
		"http://u:pw@cam/?next=rtsp://a:b@cam2":                   h,
		"rtsp://cam:554/stream@main":                              "rtsp://cam:554/stream@main",
		"http://proxy/?to=rtsp://a:b@cam":                         h,
		"rtsp://u:" + h + "@cam/s":                                "rtsp://u:" + h + "@cam/s",
		"rtsp://u:pw:" + h + "@cam":                               h,
		"rtsp://u:" + h + "@x:pw@cam":                             h,
	} {
		got, _ := maskURLPassword(in)
		if got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
		if again, did := maskURLPassword(got); again != got || did {
			t.Errorf("%q: a second pass changed %q to %q", in, got, again)
		}
	}
}

// A hidden value sent back stays refused URL-escaped too, in a list as
// well; a password in a list is a secret set in a chat.
func TestHiddenValueEscapedOrInAList(t *testing.T) {
	for _, marker := range []string{url.QueryEscape(secretHidden), url.PathEscape(secretHidden), url.QueryEscape(url.QueryEscape(secretHidden))} {
		body := `{"method":"POST","path":"/api/config/config_entries/options/flow/o1","body":{"mirrors":["rtsp://m:` + marker + `@mirror/a"]}}`
		if !holdsHiddenValue([]byte(body)) {
			t.Errorf("%s: not seen", marker)
		}
		if refusal := flowHiddenValueSent(runtimePaths{}, "core", []byte(body)); refusal == nil || !strings.Contains(refusal.Error(), "mirrors") {
			t.Errorf("%s: %v", marker, refusal)
		}
	}
	if holdsHiddenValue([]byte(`{"body":{"note":"100% (hidden)"}}`)) {
		t.Error("a stray % is no marker")
	}
	if field := flowSecretSet(map[string]any{"mirrors": []any{"rtsp://mirror/b", "rtsp://m:l1stpw@mirror/a"}}); field != "mirrors" {
		t.Errorf("a password in a list: %q", field)
	}
}

// A form Home Assistant NOVA or the NOVA App already hid counts the same
// as one it hides: a masked address or a whole marker under any name, and
// a default that equals its suggestion only after hiding.
func TestFormHiddenFieldsAfterHiding(t *testing.T) {
	masked := "rtsp://admin:" + secretHidden + "@cam/s"
	schema, _ := json.Marshal([]any{
		map[string]any{"name": "stream_source", "description": map[string]any{"suggested_value": masked}},
		map[string]any{"name": "template", "description": map[string]any{"suggested_value": secretHidden}},
		map[string]any{"name": "still", "default": masked, "description": map[string]any{"suggested_value": masked}},
		map[string]any{"name": "host", "default": "cam", "description": map[string]any{"suggested_value": "cam"}},
	})
	fields, err := decodeOrdered(json.NewDecoder(strings.NewReader(string(schema))))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(formHiddenFields(fields.([]any)))
	if string(got) != `[["stream_source"],["template"],["still"]]` {
		t.Fatalf("hidden %s", got)
	}
}

// A plan's earlier item that shows a flow's form leaves the next item,
// which leaves out a field whose stored value it may lose, unsent: its
// preview didn't say so. A step whose preview said so is sent.
func TestPlanRawFlowLeftOutAfterAnEarlierItem(t *testing.T) {
	paths, sent := rawRelay(t, map[string]func(map[string]any) any{
		"POST /api/config/config_entries/options/flow": func(map[string]any) any {
			return map[string]any{"status": 200, "body": cameraForm("o1")}
		},
		"POST /api/config/config_entries/options/flow/o1": func(map[string]any) any {
			return map[string]any{"status": 200, "body": map[string]any{"type": "create_entry", "flow_id": "o1"}}
		},
	})
	start := `{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/options/flow","body":{"handler":"e1"}}}`
	step := `{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/options/flow/o1","body":{"framerate":5}}}`
	_, env := planRaw(t, paths, "["+start+","+step+"]")
	if strings.Contains(env.Say, "May clear") {
		t.Fatalf("no form yet: %q", env.Say)
	}
	exit, env := applyRaw(t, paths, env)
	if exit == 0 || env.Error == nil || !strings.Contains(env.Error.Message, `stored value HA NOVA hid for "`) || !strings.Contains(env.Error.Message, "the preview didn't say so") {
		t.Fatalf("left out unseen: exit %d %+v", exit, env.Error)
	}
	if calls := strings.Join(sent(), " | "); strings.Contains(calls, "/options/flow/o1") {
		t.Fatalf("sent %s", calls)
	}
	exit, env = planRaw(t, paths, "["+step+"]")
	if exit != verbExitConfirmation || !strings.Contains(env.Say, "May clear the stored value of") {
		t.Fatalf("preview: exit %d %q", exit, env.Say)
	}
	if exit, env = applyRaw(t, paths, env); exit != 0 || !strings.Contains(strings.Join(sent(), " | "), "POST /api/config/config_entries/options/flow/o1") {
		t.Fatalf("said in the preview: exit %d %+v", exit, env.Error)
	}
}

// cameraForm: a camera's options form (#1391): a stream and a still image
// address with passwords, under names that don't say secret; one more in a
// section, a list, and an object; a field Home Assistant fills in by
// default.
func cameraForm(id string) map[string]any {
	return map[string]any{"type": "form", "flow_id": id, "handler": "generic", "step_id": "init", "data_schema": []any{
		map[string]any{"name": "stream_source", "optional": true, "type": "string", "description": map[string]any{"suggested_value": "rtsp://admin:hunter2@192.168.1.20/stream"}},
		map[string]any{"name": "still_image_url", "optional": true, "type": "string", "default": "http://viewer:snap5hot@192.168.1.20/still.jpg"},
		map[string]any{"name": "advanced", "type": "expandable", "schema": []any{
			map[string]any{"name": "backup_source", "optional": true, "type": "string", "description": map[string]any{"suggested_value": "rtsp://admin:s3ction@192.168.1.21/stream"}},
		}},
		map[string]any{"name": "mirrors", "optional": true, "default": []any{"rtsp://m:l1stpw@mirror/a", "rtsp://mirror/b"}},
		map[string]any{"name": "target", "optional": true, "description": map[string]any{"suggested_value": map[string]any{"url": "https://u:0bjectpw@host/x"}}},
		map[string]any{"name": "camera_credentials", "optional": true, "description": map[string]any{"suggested_value": []any{"rtsp://c:cr3dpw@cam/x"}}},
		map[string]any{"name": "fallback_source", "optional": true, "type": "string", "default": "", "description": map[string]any{"suggested_value": "rtsp://f:fa11pw@cam/x"}},
		map[string]any{"name": "framerate", "optional": true, "type": "integer", "description": map[string]any{"suggested_value": 2}},
	}, "description_placeholders": map[string]any{"stream_source": "rtsp://admin:hunter2@192.168.1.20/stream", "password": "pl4cepw", "docs": "https://www.home-assistant.io/integrations/generic"}}
}

var cameraPasswords = []string{"hunter2", "snap5hot", "s3ction", "l1stpw", "0bjectpw", "cr3dpw", "fa11pw", "pl4cepw"}

// A flow's form answer (config, options, subentry, and repair flows share
// its shape) hides the passwords of its addresses, whatever the field's
// name, on every read path: a relay answer, a WebSocket event, and a
// Supervisor answer; the rest of each address stays.
func TestRedactFlowFormAddressPasswords(t *testing.T) {
	envelope, _ := json.Marshal(map[string]any{"ok": true, "data": map[string]any{"status": 200, "body": cameraForm("f1")}})
	event, _ := json.Marshal(map[string]any{"type": "event", "event": map[string]any{"flow": cameraForm("f2")}})
	for name, got := range map[string]string{
		"core":       string(redactRawResponse("core", envelope)),
		"ws":         string(redactRawResponse("ws", event)),
		"supervisor": string(redactRawResponse("supervisor", envelope)),
		"no nonces":  string(redactSecrets(envelope, false)),
	} {
		for _, pw := range cameraPasswords {
			if strings.Contains(got, pw) {
				t.Errorf("%s: %q shows: %s", name, pw, got)
			}
		}
		if name == "supervisor" { // its own pass hides each address's userinfo first: hidden whole here
			continue
		}
		for _, kept := range []string{"192.168.1.20/stream", "rtsp://mirror/b", `"framerate"`, "https://www.home-assistant.io/integrations/generic"} {
			if !strings.Contains(got, kept) {
				t.Errorf("%s: %q missing: %s", name, kept, got)
			}
		}
	}
	if got := string(redactRawResponse("core", envelope)); !strings.Contains(got, "rtsp://admin:"+secretHidden+"@192.168.1.20/stream") || !strings.Contains(got, "http://viewer:"+secretHidden+"@192.168.1.20/still.jpg") {
		t.Fatalf("the user and host stay: %s", got)
	}
}

// The apply result shows the form without the passwords; a step that
// sends a hidden value back is refused, names the field, and hands the
// step to Home Assistant; one that leaves out a field whose current value
// only the form held says in its preview that the stored value may be
// cleared; a field Home Assistant fills in by default says nothing.
func TestPlanRawFlowHiddenAddressPassword(t *testing.T) {
	paths, _ := rawRelay(t, map[string]func(map[string]any) any{
		"POST /api/config/config_entries/options/flow": func(map[string]any) any {
			return map[string]any{"status": 200, "body": cameraForm("o1")}
		},
	})
	_, env := planRaw(t, paths, `[{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/options/flow","body":{"handler":"e1"}}}]`)
	exit, env := applyRaw(t, paths, env)
	if exit != 0 {
		t.Fatalf("apply: exit %d %+v", exit, env.Error)
	}
	result, _ := json.Marshal(env)
	for _, pw := range cameraPasswords {
		if strings.Contains(string(result), pw) {
			t.Fatalf("%q in the apply result: %s", pw, result)
		}
	}
	step := func(body string) string {
		return `[{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/options/flow/o1","body":` + body + `}}]`
	}
	masked := "rtsp://admin:" + secretHidden + "@192.168.1.20/stream"
	for field, body := range map[string]string{
		"stream_source": `{"stream_source":"` + masked + `","framerate":5}`,
		"backup_source": `{"advanced":{"backup_source":"` + masked + `"},"framerate":5}`,
		"target":        `{"target":{"url":"` + masked + `"},"framerate":5}`,
	} {
		exit, env := planRaw(t, paths, step(body))
		if exit != verbExitRefused || env.Error == nil || !strings.Contains(env.Error.Message, `"`+field+`" back with a value HA NOVA hid`) ||
			!strings.Contains(env.Error.Next, "complete that step in Home Assistant under Settings > Devices & services") ||
			!strings.Contains(env.Error.Next, "core DELETE /api/config/config_entries/options/flow/o1") ||
			!strings.Contains(env.Error.Next, "Only if they want that stored value cleared: plan the step again without "+field) {
			t.Fatalf("%s sent back: exit %d %+v", field, exit, env.Error)
		}
	}
	exit, env = planRaw(t, paths, step(`{"framerate":5}`))
	if exit != verbExitConfirmation || !strings.Contains(env.Say, "May clear the stored value of") ||
		!strings.Contains(env.Say, "stream source") || !strings.Contains(env.Say, "backup source") || !strings.Contains(env.Say, "target") ||
		!strings.Contains(env.Say, "camera credentials") || !strings.Contains(env.Say, "fallback source") ||
		strings.Contains(env.Say, "still image url") || strings.Contains(env.Say, "mirrors") {
		t.Fatalf("left out: exit %d say %q %+v", exit, env.Say, env.Error)
	}
	exit, env = planRaw(t, paths, step(`{"stream_source":"rtsp://192.168.1.30/stream","advanced":{"backup_source":"rtsp://192.168.1.31/stream"},"target":{"url":"https://host/y"},"camera_credentials":["rtsp://cam/x"],"fallback_source":"rtsp://cam/y","framerate":5}`))
	if exit != verbExitConfirmation || strings.Contains(env.Say, "May clear") {
		t.Fatalf("all set anew: exit %d say %q %+v", exit, env.Say, env.Error)
	}
}

// A dialog's declared step that sends a hidden value back is refused at
// planning, naming the step and the field; one that leaves out a field
// whose stored value it may lose stops before it is sent, and the dialog is
// cancelled.
func TestPlanRawDeclaredStepAndAHiddenValue(t *testing.T) {
	paths, sent := rawRelay(t, map[string]func(map[string]any) any{
		"POST /api/config/config_entries/flow": func(map[string]any) any {
			return map[string]any{"status": 200, "body": cameraForm("d1")}
		},
	})
	start := func(body string) string {
		return `[{"endpoint":"core","payload":{"method":"POST","path":"/api/config/config_entries/flow","body":{"handler":"generic"},"steps":[{"step_id":"init","body":` + body + `}]}}]`
	}
	masked := "rtsp://admin:" + secretHidden + "@192.168.1.20/stream"
	if exit, env := planRaw(t, paths, start(`{"stream_source":"`+masked+`"}`)); exit != verbExitRefused || env.Error == nil ||
		!strings.Contains(env.Error.Message, `declared step "init" that sends "stream_source" back with a value HA NOVA hid`) || strings.Contains(env.Error.Next, "core DELETE") {
		t.Fatalf("declared step sending it back: exit %d %+v", exit, env.Error)
	}
	_, env := planRaw(t, paths, start(`{"framerate":5}`))
	exit, env := applyRaw(t, paths, env)
	if exit == 0 || env.Error == nil || !strings.Contains(env.Error.Message, "holds a stored value HA NOVA hid for stream_source") ||
		!strings.Contains(env.Error.Message, "start the dialog again without declared steps") {
		t.Fatalf("declared step leaving it out: exit %d %+v", exit, env.Error)
	}
	if calls := strings.Join(sent(), " | "); !strings.Contains(calls, "DELETE /api/config/config_entries/flow/d1") || strings.Contains(calls, "POST /api/config/config_entries/flow/d1") {
		t.Fatalf("sent %s", calls)
	}
}

// A form without such a field keeps the file an older HA NOVA reads; one
// with it keeps both lists.
func TestFlowFormFileShape(t *testing.T) {
	paths, _ := rawRelay(t, nil)
	plain, _ := json.Marshal(map[string]any{"status": 200, "body": map[string]any{"type": "form", "flow_id": "p1", "data_schema": []any{map[string]any{"name": "password", "type": "string"}}}})
	camera, _ := json.Marshal(map[string]any{"status": 200, "body": cameraForm("c1")})
	for id, data := range map[string][]byte{"p1": plain, "c1": camera} {
		if _, _, unkept := flowAnswered(paths, "POST", "/api/config/config_entries/flow", data); unkept != nil {
			t.Fatal(unkept)
		}
		files, _ := flowFormFiles(paths, id)
		if len(files) == 0 {
			t.Fatalf("%s: no file", id)
		}
		content, err := os.ReadFile(files[len(files)-1])
		if err != nil {
			t.Fatal(err)
		}
		if want := id == "p1"; strings.HasPrefix(string(content), "[") != want {
			t.Fatalf("%s: %s", id, content)
		}
	}
}

// A file an older HA NOVA wrote holds the secret fields alone, and still
// counts.
func TestFlowFormOlderFileStillCounts(t *testing.T) {
	paths, _ := rawRelay(t, nil)
	file := flowFormFile(paths, "f1", time.Now())
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`[["entry"]]`), 0o600); err != nil {
		t.Fatal(err)
	}
	form, err := readFlowForm(paths, "f1")
	if err != nil || len(form.Secrets) != 1 || form.Secrets[0][0] != "entry" || form.Hidden != nil {
		t.Fatalf("form %+v, %v", form, err)
	}
	body := []byte(`{"method":"POST","path":"/api/config/config_entries/flow/f1","body":{"entry":"x"}}`)
	if refusal, err := formSecretSet(paths, nil, "core", body); refusal == nil || err != nil {
		t.Fatalf("refusal %v, %v", refusal, err)
	}
	if refusal := flowHiddenValueSent(paths, "core", []byte(`{"method":"POST","path":"/api/config/config_entries/flow/f1","body":{"x":1}}`)); refusal != nil {
		t.Fatalf("no hidden value: %v", refusal)
	}
}
