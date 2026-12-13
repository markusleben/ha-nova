package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Passwords and other secrets never go through a chat (skills/integration-setup
// → Flow steps, skills/health → Repairs). A config, options, subentry, or
// repair flow step that fills a field the flow's last form marked secret
// (formSecretSet), or one whose name says it is (flowStepSecret), is refused
// before it is sent; an apply whose flow now shows such a form tells the
// model to send the user to Home Assistant instead (flowAnswered).

// rawFlowPath: a flow as started (1: its base) or one of its steps.
var rawFlowPath = regexp.MustCompile(`^(/api/(?:config/config_entries/(?:(?:options|subentries)/)?flow|repairs/issues/fix))(/[A-Za-z0-9_-]+)?$`)

// rawFlowSecret: a flow that sets or asks for field, a secret; path is the
// flow step a DELETE cancels. optional: the form it asks with can go
// without every secret field it has (formSecretAsk); shown names those it
// needs only when the user's choices show them.
type rawFlowSecret struct {
	field, path, shown string
	optional, hidden   bool // hidden: the step sends back a value HA NOVA hid (flowHiddenValueSent)
}

func (r rawFlowSecret) Error() string {
	if r.hidden {
		return rawRefusal("flow step that sends "+strconv.Quote(r.field)+" back with a value HA NOVA hid", "sending it would replace the stored password or key; the user finishes it in Home Assistant ("+r.place()+")").Error()
	}
	return rawRefusal("flow step that sets "+strconv.Quote(r.field)+" (a password or other secret)", "secrets don't belong in a chat; the user finishes it in Home Assistant ("+r.place()+")").Error()
}

func (r rawFlowSecret) place() string {
	if strings.HasPrefix(r.path, "/api/repairs/") {
		return "Settings > System > Repairs"
	}
	return "Settings > Devices & services"
}

// next: the setup isn't finished. A step that can go without its secret
// fields leaves them out, in any flow; one that needs a secret, or a value
// it holds kept, is completed in Home Assistant. Only a flow the agent
// started is cancelled.
func (r rawFlowSecret) next() string {
	ui := "tell them to complete that step in Home Assistant under " + r.place() +
		". If you started this flow, cancel it with a plan (core DELETE " + r.path + ") so they start it there; leave one Home Assistant started (a discovered device, a reauthentication) or the user opened as it is: it waits there for them."
	if r.hidden {
		return "The setup isn't finished: the step sends " + r.field + " back with a value HA NOVA hid (a stored password or key, or the password in a stored address), and sending it would replace the real one; secrets don't belong in a chat: never ask the user for " + r.field + " here. " +
			strings.ToUpper(ui[:1]) + ui[1:] + " Only if they want that stored value cleared: plan the step again without " + r.field + "."
	}
	if !r.optional {
		return "The setup isn't finished: its next step needs " + r.field + ", a password or other secret, and secrets don't belong in a chat: never ask the user for " + r.field + " here. " +
			strings.ToUpper(ui[:1]) + ui[1:]
	}
	shown := ""
	if r.shown != "" {
		shown = r.shown + " shows only for some choices on this form and is needed when it shows: leave it out only with choices that hide it. "
	}
	return "The setup isn't finished: its next step has " + r.field + ", a password or other secret it can go without, and secrets don't belong in a chat: never ask the user for " + r.field + " here. " +
		"Leave " + r.field + " out of the step (no value at all) and send only the fields the user chose, with the usual preview; leaving it out may clear a value it holds now: say so in the preview. " + shown +
		"Only if they want to set or keep it, or Home Assistant answers that the step needs it: " + ui
}

// flowStepSecret: a flow step POST that sets a field whose name says it is
// a secret (secretFlowField, in a section too: a non-empty string, or a
// number for a PIN, code, key, or password); nil otherwise.
func flowStepSecret(method, path string, body any) error {
	if m := rawFlowPath.FindStringSubmatch(path); method == http.MethodPost && m != nil && m[2] != "" {
		if field := flowSecretSet(body); field != "" {
			return rawFlowSecret{field: field, path: path}
		}
	}
	return nil
}

func flowSecretSet(body any) string {
	fields, _ := body.(map[string]any)
	for _, key := range sortedKeys(fields) {
		if section, ok := fields[key].(map[string]any); ok {
			if field := flowSecretSet(section); field != "" {
				return field
			}
		} else if secretFlowValue(key, fields[key]) {
			return key
		}
	}
	return ""
}

// secretFlowValue: value, set under key, is a secret: a non-empty string
// whose name says so (secretFlowField) or a URL with a password, or a
// number for a PIN, code, key, or password; in a list too.
func secretFlowValue(key string, value any) bool {
	name := strings.ToLower(key)
	switch value := value.(type) {
	case string:
		return value != "" && (urlHoldsPassword(value) || secretFlowField(map[string]any{"name": key}))
	case []any: // a multi-value field
		return slices.ContainsFunc(value, func(x any) bool { return secretFlowValue(key, x) })
	case map[string]any:
		return flowSecretSet(value) != ""
	case json.Number: // a token or PSK is never a number
		return secretFlowNames[name] || strings.Contains(name, "password") || strings.Contains(name, "passphrase") ||
			slices.ContainsFunc(secretFlowSuffixes, func(suffix string) bool { return strings.HasSuffix(name, suffix) })
	}
	return false
}

// flowFormFile: a file that keeps the secret fields of a form a flow
// answered a plan's apply with at a time (flowAnswered). Each answer gets
// its own file and the flow's newest counts, so two applies at once never
// write over each other's, and a prune by the time in the name never
// removes a newer file than it saw.
func flowFormFile(paths runtimePaths, flowID string, at time.Time) string {
	return filepath.Join(flowFormDir(paths), fmt.Sprintf("%s.%020d.json", flowID, at.UnixNano()))
}

// flowFormDir holds every flow's files; uninstall removes it.
func flowFormDir(paths runtimePaths) string { return filepath.Join(paths.CacheDir, "flow-forms") }

// flowFormTime: the time in the name of a flow's file, or of a temporary
// file writing one; false for any other name.
func flowFormTime(name string) (time.Time, bool) {
	name, _, _ = strings.Cut(name, ".tmp-")
	stem, isForm := strings.CutSuffix(name, ".json")
	_, at, _ := strings.Cut(stem, ".")
	nanos, err := strconv.ParseInt(at, 10, 64)
	return time.Unix(0, nanos), isForm && err == nil
}

// flowFormFiles: a flow's files, oldest first; none without the folder.
func flowFormFiles(paths runtimePaths, flowID string) ([]string, error) {
	dir := flowFormDir(paths)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var files []string
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, flowID+".") && strings.HasSuffix(name, ".json") {
			files = append(files, filepath.Join(dir, name))
		}
	}
	return files, err
}

// secretURLPassword: a URL with user info and a password that url.Parse
// refuses (a #, /, {, space, or non-ASCII letter in the password), read as
// broadly as Home Assistant's urlsplit, which keeps spaces there.
// secretURLCutPassword: one Go parses as a host and port because the
// password has a # or ? after its digits, or starts with /
// (https://admin:2024#pw@host), which the stored URL still holds.
// urlDropped: what urlsplit removes before it reads a URL.
var (
	secretURLPassword    = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://[^/?#]*:[^@]*@`)
	secretURLCutPassword = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://[^/?#@]*:(?:[0-9]*[#?]|/)[^/?#@]*@`)
	urlDropped           = strings.NewReplacer("\t", "", "\r", "", "\n", "")
)

// flowIDPattern: a flow id as Home Assistant makes it, safe as a file name.
var flowIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// keptForm: what a flow's newest file keeps of its last form, each field
// by its path (a section's name, then the field's): its secret fields, and
// those whose current value HA NOVA hid and only the form held
// (formHiddenFields).
type keptForm struct {
	Secrets [][]string `json:"secrets"`
	Hidden  [][]string `json:"hidden,omitempty"`
}

// readFlowForm: a flow's newest file; none without a file or with one
// holding null; an older file holds the secret fields alone; an unreadable
// file is an error.
func readFlowForm(paths runtimePaths, flowID string) (keptForm, error) {
	files, err := flowFormFiles(paths, flowID)
	if err != nil || len(files) == 0 {
		return keptForm{}, err
	}
	data, err := os.ReadFile(files[len(files)-1])
	switch {
	case errors.Is(err, fs.ErrNotExist): // pruned since: untouched for 30 days
		return keptForm{}, nil
	case err != nil:
		return keptForm{}, err
	}
	var form keptForm
	if json.Unmarshal(data, &form.Secrets) != nil {
		if err := json.Unmarshal(data, &form); err != nil {
			return keptForm{}, fmt.Errorf("%s: %w", files[len(files)-1], err)
		}
	}
	return form, nil
}

// formSecretSet: a flow step POST that fills a field its flow's last form
// marked secret, in that field's section, whatever its name. Forms it can't
// read stop the step, and so does a form this plan couldn't keep (unkept,
// by flow step path): nothing is planned or sent.
func formSecretSet(paths runtimePaths, unkept map[string]error, endpoint string, body []byte) (refusal, err error) {
	payload, _ := decodeObject(body)
	method, _ := payload["method"].(string)
	raw, _ := payload["path"].(string)
	target, _ := relayCorePath(raw)
	m := rawFlowPath.FindStringSubmatch(target)
	if endpoint != "core" || strings.ToUpper(strings.TrimSpace(method)) != http.MethodPost || m == nil || m[2] == "" {
		return nil, nil
	}
	if why := unkept[target]; why != nil {
		return rawRefusal("flow step", fmt.Sprintf("HA NOVA couldn't keep the setup form this flow answered with (%v), so this plan sends it nothing more; "+
			"the setup isn't finished: the user completes this step in Home Assistant under %s", why, rawFlowSecret{path: target}.place())), nil
	}
	form, err := readFlowForm(paths, m[2][1:])
	if err != nil {
		return nil, fmt.Errorf("cannot read the setup forms HA NOVA keeps (%w), so nothing was sent; the setup isn't finished: the user completes this step in Home Assistant under %s",
			err, rawFlowSecret{path: target}.place())
	}
	for _, field := range form.Secrets {
		value := payload["body"]
		for _, key := range field {
			inner, _ := value.(map[string]any)
			value = inner[key]
		}
		if len(field) > 0 && value != nil && value != "" {
			return rawFlowSecret{field: field[len(field)-1], path: target}, nil
		}
	}
	return nil, nil
}

// flowAnswered keeps the secret fields of the form a flow request at the
// core path raw got back in a newer file (none: null, once the flow has a
// file) and returns the flow's step path and the hand-off when that form
// asks for one. A flow that ends (create_entry, abort) or is cancelled
// (DELETE) loses its files. unkept says why they could not be kept
// (noteFlowForms).
func flowAnswered(paths runtimePaths, method, raw string, data json.RawMessage) (flow string, asks *rawFlowSecret, unkept error) {
	target, _ := relayCorePath(raw)
	m := rawFlowPath.FindStringSubmatch(target)
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	body := jsonFields(jsonFields(v)["body"])
	flowID, _ := body["flow_id"].(string)
	switch {
	case m != nil && m[2] != "" && strings.EqualFold(method, http.MethodDelete):
		flowID, body = m[2][1:], map[string]any{"type": "abort"}
	case m == nil || err != nil || !flowIDPattern.MatchString(flowID):
		return "", nil, nil
	}
	flow = m[1] + "/" + flowID
	files, err := flowFormFiles(paths, flowID)
	var secrets, hidden [][]string
	switch schema, _ := body["data_schema"].([]any); body["type"] {
	case "create_entry", "abort":
		for _, file := range files {
			if gone := os.Remove(file); gone != nil && !errors.Is(gone, fs.ErrNotExist) {
				err = gone
			}
		}
		return flow, nil, err
	case "form":
		found := formSecretFields(schema, true)
		for _, secret := range found {
			secrets = append(secrets, secret.path)
		}
		asks = formSecretAsk(found, flow)
		hidden = formHiddenFields(schema)
	}
	defer func() {
		if unkept != nil && asks != nil { // a later plan can't check this form's secret fields: none is left out there
			asks.optional, asks.shown = false, ""
		}
	}()
	if asks == nil && len(hidden) == 0 && err == nil && len(files) == 0 {
		return flow, nil, nil
	}
	at := time.Now()
	if len(files) > 0 {
		if newest, named := flowFormTime(filepath.Base(files[len(files)-1])); named && !at.After(newest) { // a clock set back never outranks a newer form
			at = newest.Add(time.Nanosecond)
		}
	}
	file := flowFormFile(paths, flowID, at)
	out, err := json.Marshal(secrets) // the shape an older HA NOVA reads, while it says all
	if len(hidden) > 0 {
		out, err = json.Marshal(keptForm{Secrets: secrets, Hidden: hidden})
	}
	if err == nil {
		err = os.MkdirAll(filepath.Dir(file), 0o700)
	}
	if err == nil {
		err = writeFileAtomic(file, out, 0o600)
	}
	if err == nil {
		err = pruneFlowForms(filepath.Dir(file))
	}
	return flow, asks, err
}

// pruneFlowForms removes the files written more than 30 days ago, and the
// temporary files a write left behind an hour ago, by the time in their
// names.
func pruneFlowForms(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		kept := 30 * 24 * time.Hour
		if strings.Contains(entry.Name(), ".tmp-") {
			kept = time.Hour
		}
		if at, named := flowFormTime(entry.Name()); !named || time.Since(at) < kept {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// relayFlowAnswered is flowAnswered for ha-nova relay core, on the reply
// before redaction: the request was sent, so a form it can't keep is said.
func relayFlowAnswered(paths runtimePaths, method, target string, reply []byte) {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(reply, &envelope) != nil {
		return
	}
	if _, _, unkept := flowAnswered(paths, strings.TrimSpace(method), target, envelope.Data); unkept != nil {
		printWarn("HA NOVA couldn't keep the setup form this flow answered with (%v): its next step can't be checked against that form", unkept)
	}
}

// noteFlowForms says once in a raw plan's result that a flow's form could
// not be kept: the plan sent that flow nothing more (formSecretSet).
func noteFlowForms(s *relaySession, env *verbEnvelope) {
	if len(s.flowForms) == 0 || slices.ContainsFunc(env.Notices, func(n verbNotice) bool { return n.Kind == "flow_forms" }) {
		return
	}
	env.Notices = append(env.Notices, verbNotice{Kind: "flow_forms",
		Text: fmt.Sprintf("HA NOVA couldn't keep the setup form a flow answered with (%v): this plan sent that flow nothing more, and a later plan can't check its steps against that form",
			s.flowForms[slices.Min(slices.Collect(maps.Keys(s.flowForms)))])})
}

// formSecret: a secret field of a form, by its path (in a collapsible
// section, its name first), and what the step needs of it.
type formSecret struct {
	path []string
	need secretNeed
}

type secretNeed int

const (
	secretOptional  secretNeed = iota // marked optional
	secretWhenShown                   // required, but a visible condition (HA 2026.11+) hides it for some choices
	secretRequired                    // required, or marked neither way
)

// formSecretFields: a serialized data_schema's secret fields: one marked
// secret or a password box, or a text field whose name says it is
// (secretFlowField); a number, toggle, or choice is never one by its name.
// shown: its section always shows (its own visible condition).
func formSecretFields(fields []any, shown bool) []formSecret {
	var found []formSecret
	for _, x := range fields {
		field := jsonFields(x)
		selector := jsonFields(field["selector"])
		_, text := selector["text"]
		name, _ := field["name"].(string)
		always := shown && alwaysShown(field["visible"])
		switch section, ok := field["schema"].([]any); {
		case name == "":
		case ok && field["type"] == "expandable":
			for _, inner := range formSecretFields(section, always) {
				found = append(found, formSecret{path: append([]string{name}, inner.path...), need: inner.need})
			}
		case field["secret"] == true || jsonFields(selector["text"])["type"] == "password",
			(field["type"] == "string" || text) && secretFlowField(field):
			need := secretRequired
			switch {
			case field["optional"] == true && field["required"] != true:
				need = secretOptional
			case !always:
				need = secretWhenShown
			}
			found = append(found, formSecret{path: []string{name}, need: need})
		}
	}
	return found
}

// alwaysShown: a field's visible condition shows it whatever the other
// fields hold: none, true, or an empty list (HA's is_field_visible).
func alwaysShown(visible any) bool {
	list, isList := visible.([]any)
	return visible == nil || visible == true || isList && len(list) == 0
}

// formSecretAsk: the hand-off for a form with secret fields: the first one
// it requires, else all of them, which the step can leave out (shown: those
// it needs when they show); nil without.
func formSecretAsk(found []formSecret, flow string) *rawFlowSecret {
	if i := slices.IndexFunc(found, func(f formSecret) bool { return f.need == secretRequired }); i >= 0 {
		return &rawFlowSecret{field: found[i].path[len(found[i].path)-1], path: flow}
	}
	if len(found) == 0 {
		return nil
	}
	var names, shown []string
	for _, f := range found {
		names = append(names, f.path[len(f.path)-1])
		if f.need == secretWhenShown {
			shown = append(shown, f.path[len(f.path)-1])
		}
	}
	return &rawFlowSecret{field: strings.Join(names, ", "), path: flow, shown: strings.Join(shown, ", "), optional: true}
}
