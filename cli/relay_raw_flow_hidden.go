package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A stored address can hold a password (rtsp://user:pw@camera) under any
// field name. A flow form's current values and placeholders never show it:
// only the password part is hidden where the address parses cleanly, the
// whole value where it doesn't (maskURLPassword). Sending the hidden value
// back is refused with the step handed to Home Assistant
// (flowHiddenValueSent); a step that leaves out a field whose stored value
// would then be lost says so in its preview (flowNote), and a dialog's
// declared step stops there (flowStepClears).

// urlHoldsPassword: text is an address with a password, as Home
// Assistant's urlsplit reads it: whatever Go parses, and the forms Go
// refuses or cuts short (secretURLPassword, secretURLCutPassword).
func urlHoldsPassword(text string) bool {
	text = strings.TrimSpace(strings.TrimLeftFunc(urlDropped.Replace(text), func(r rune) bool { return r <= ' ' }))
	password := secretURLCutPassword.MatchString(text)
	if u, err := url.Parse(text); err != nil {
		password = password || secretURLPassword.MatchString(text) // one Go can't parse: mqtt://u:p#ss@broker
	} else if !password {
		_, password = u.User.Password() // rtsp://admin:hunter2@camera
	}
	return password
}

// embeddedUserinfo: an address with a user and password anywhere in a
// text, as a template holds one ({{ 'rtsp://u:pw@' ~ host }}); read side
// only, so it may hide more than an address with a password.
var embeddedUserinfo = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s/?#@]*:[^\s@]*@`)

// shownWithPassword: text holds an address with a password, read as
// broadly as anything that may show one.
func shownWithPassword(text string) bool {
	return urlHoldsPassword(text) || embeddedUserinfo.MatchString(urlDropped.Replace(text))
}

// maskURLPassword hides the password of an address that holds one. Only an
// address Go parses as Home Assistant does (no character urlsplit drops,
// no space around it, no password Go cuts short) keeps its user, host, and
// path: its userinfo ends at the last @ before its path, as both read it.
// Any other is hidden whole.
func maskURLPassword(text string) (string, bool) {
	if !shownWithPassword(text) {
		return text, false
	}
	if clean := text == strings.TrimSpace(urlDropped.Replace(text)); clean && !secretURLCutPassword.MatchString(text) {
		if u, err := url.Parse(text); err == nil && u.User != nil {
			_, has := u.User.Password()
			start := strings.Index(text, "://") + 3
			if has && start >= 3 {
				end := len(text)
				if i := strings.IndexAny(text[start:], "/?#"); i >= 0 {
					end = start + i
				}
				at := strings.LastIndex(text[start:end], "@")
				if colon := strings.Index(text[start:start+max(at, 0)], ":"); at >= 0 && colon >= 0 {
					return text[:start+colon+1] + secretHidden + text[start+at:], true
				}
			}
		}
	}
	return secretHidden, true
}

// maskURLPasswords hides the password of every address in a value, in its
// lists and objects too.
func maskURLPasswords(v any) (any, bool) {
	switch t := v.(type) {
	case string:
		return maskURLPassword(t)
	case []any:
		changed := false
		for i, x := range t {
			if masked, did := maskURLPasswords(x); did {
				t[i], changed = masked, true
			}
		}
		return t, changed
	}
	if fields := jsonFields(v); fields != nil {
		changed := false
		for key, x := range fields {
			if masked, did := maskURLPasswords(x); did {
				fields[key], changed = masked, true
			}
		}
		return v, changed
	}
	return v, false
}

// holdsURLPassword: a value maskURLPasswords would change, read only.
func holdsURLPassword(v any) bool {
	switch t := v.(type) {
	case string:
		return shownWithPassword(t)
	case []any:
		return slices.ContainsFunc(t, holdsURLPassword)
	case map[string]any:
		for _, x := range t {
			if holdsURLPassword(x) {
				return true
			}
		}
	}
	if fields := jsonFields(v); fields != nil {
		return holdsURLPassword(fields)
	}
	return false
}

// flowValueWhole: hideFlowSecrets hides value, a current value of field,
// whole: a secret field's text, or any value of a field marked secret or a
// password box.
func flowValueWhole(field map[string]any, value any) bool {
	if value == nil || value == "" || !secretFlowField(field) {
		return false
	}
	_, text := value.(string)
	return text || field["secret"] == true || jsonFields(jsonFields(field["selector"])["text"])["type"] == "password"
}

// formHiddenFields: the paths of a serialized data_schema's fields whose
// stored value a step that leaves them out may lose: a suggested value the
// form shows hidden, with no default Home Assistant fills in, or one
// that differs from it.
func formHiddenFields(fields []any) [][]string {
	var found [][]string
	for _, x := range fields {
		field := jsonFields(x)
		name, _ := field["name"].(string)
		fill, fills := field["default"]
		suggested := jsonFields(field["description"])["suggested_value"]
		switch section, ok := field["schema"].([]any); {
		case name == "":
		case ok && field["type"] == "expandable":
			for _, inner := range formHiddenFields(section) {
				found = append(found, append([]string{name}, inner...))
			}
		case (flowValueWhole(field, suggested) || holdsURLPassword(suggested)) && !(fills && reflect.DeepEqual(fill, suggested)):
			found = append(found, []string{name})
		}
	}
	return found
}

// formLeftOut: the fields of form.Hidden a step body leaves out or empties.
func formLeftOut(form keptForm, body any) [][]string {
	var out [][]string
	for _, field := range form.Hidden {
		value := body
		for _, key := range field {
			inner, _ := value.(map[string]any)
			value = inner[key]
		}
		if len(field) > 0 && (value == nil || value == "") {
			out = append(out, field)
		}
	}
	return out
}

// markerPath: the keys down to the first value in body that holds the
// marker; none without one.
func markerPath(body any) []string {
	fields, _ := body.(map[string]any)
	for _, key := range sortedKeys(fields) {
		if inner, ok := fields[key].(map[string]any); ok {
			if path := markerPath(inner); path != nil {
				return append([]string{key}, path...)
			}
		} else if plain, err := marshalPlain(fields[key]); err == nil && bytes.Contains(plain, []byte(secretHidden)) {
			return []string{key}
		}
	}
	return nil
}

// flowHiddenValueSent: a flow step POST whose body sends a value HA NOVA
// hid back, named by the form field the flow's last form has there (a
// section's field by its own name, an object value by its field), else by
// its top key; a flow start's declared step likewise. nil otherwise.
func flowHiddenValueSent(paths runtimePaths, endpoint string, body []byte) error {
	payload, _ := decodeObject(body)
	method, _ := payload["method"].(string)
	raw, _ := payload["path"].(string)
	target, _ := relayCorePath(raw)
	m := rawFlowPath.FindStringSubmatch(target)
	if endpoint != "core" || !strings.EqualFold(strings.TrimSpace(method), http.MethodPost) || m == nil {
		return nil
	}
	if m[2] == "" { // a start: its declared steps
		steps, _ := payload["steps"].([]any)
		for _, x := range steps {
			step, _ := x.(map[string]any)
			if path := markerPath(step["body"]); path != nil {
				id, _ := step["step_id"].(string)
				return rawRefusal("declared step "+strconv.Quote(id)+" that sends "+strconv.Quote(path[0])+" back with a value HA NOVA hid",
					"sending it would replace the stored password or key; leave "+path[0]+" out of that step only if the user wants that stored value cleared, else they complete the dialog in Home Assistant ("+rawFlowSecret{path: target}.place()+")")
			}
		}
		return nil
	}
	path := markerPath(payload["body"])
	if path == nil {
		return nil
	}
	name := path[0]
	if form, err := readFlowForm(paths, m[2][1:]); err == nil {
		for _, field := range slices.Concat(form.Hidden, form.Secrets) {
			if len(field) <= len(path) && slices.Equal(field, path[:len(field)]) {
				name = field[len(field)-1]
				break
			}
		}
	}
	return rawFlowSecret{field: name, path: target, hidden: true}
}

// flowNote: a flow step that leaves out a field whose stored value it may
// lose (formHiddenFields) says so in its preview; "" for any other item.
func (n *rawNamer) flowNote(lang, endpoint string, payload map[string]any) string {
	method, _ := payload["method"].(string)
	raw, _ := payload["path"].(string)
	target, _ := relayCorePath(raw)
	m := rawFlowPath.FindStringSubmatch(target)
	if n.s == nil || endpoint != "core" || !strings.EqualFold(strings.TrimSpace(method), http.MethodPost) || m == nil || m[2] == "" {
		return ""
	}
	form, err := readFlowForm(n.s.paths, m[2][1:])
	if err != nil { // formSecretSet refused the step already
		return ""
	}
	var names []string
	for _, field := range formLeftOut(form, payload["body"]) {
		names = append(names, sayText(strings.ReplaceAll(field[len(field)-1], "_", " "), true))
	}
	if len(names) == 0 {
		return ""
	}
	return confirmT(lang, "raw.flow_clears", "fields", sayAll(lang, names))
}

// flowStepClears: why a dialog's declared step can't go on: the form it
// answers leaves a stored value its body would lose, which no preview said
// (flowNote); "" otherwise or without the form.
func flowStepClears(paths runtimePaths, flowID, stepID string, body map[string]any) string {
	form, err := readFlowForm(paths, flowID)
	if err != nil {
		return ""
	}
	var names []string
	for _, field := range formLeftOut(form, body) {
		names = append(names, field[len(field)-1])
	}
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("the dialog's form %q holds a stored value HA NOVA hid for %s, which this step leaves out and could clear, so nothing more was sent; plan that step on its own: its preview says so", stepID, strings.Join(names, ", "))
}
