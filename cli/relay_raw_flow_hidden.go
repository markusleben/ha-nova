package main

import (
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

// maskedUserinfo: the userinfo of an address whose password HA NOVA or the
// NOVA App hid already, so a second pass leaves it as it is.
var maskedUserinfo = regexp.MustCompile(`://[^\s/?#@:]*:` + regexp.QuoteMeta(secretHidden) + `@`)

// shownWithPassword: text holds an address with a password, read as
// broadly as anything that may show one; one whose password is hidden
// already doesn't. An address Go parses cleanly without a user is looked
// at after its host only (rtsp://cam:554/stream@main is no password).
func shownWithPassword(text string) bool {
	text = maskedUserinfo.ReplaceAllLiteralString(text, "://")
	if urlHoldsPassword(text) {
		return true
	}
	text = urlDropped.Replace(text)
	if u, err := url.Parse(text); err == nil && u.User == nil && u.Host != "" {
		if start := strings.Index(text, "://") + 3; start >= 3 && strings.EqualFold(text[:start-3], u.Scheme) {
			end := len(text)
			if i := strings.IndexAny(text[start:], "/?#"); i >= 0 {
				end = start + i
			}
			text = text[end:]
		}
	}
	return embeddedUserinfo.MatchString(text)
}

// holdsHidden: text carries a marker HA NOVA hid a value with, also
// URL-escaped (%XX, + for a space) as a form or query reads it.
func holdsHidden(text string) bool {
	for _, marker := range []string{secretHidden, phoneSecretHidden} {
		if strings.Contains(text, marker) || strings.Contains(unescaped(text), marker) {
			return true
		}
	}
	return false
}

// unescaped: text with each %XX and + decoded, again until nothing
// changes; a stray % stays.
func unescaped(text string) string {
	for {
		var b strings.Builder
		for i := 0; i < len(text); i++ {
			c := text[i]
			if c == '+' {
				c = ' '
			} else if v, err := strconv.ParseUint(text[i+1:min(i+3, len(text))], 16, 8); c == '%' && i+2 < len(text) && err == nil {
				c, i = byte(v), i+2
			}
			b.WriteByte(c)
		}
		if b.String() == text {
			return text
		}
		text = b.String()
	}
}

// anyHidden: a value, or one in its lists and objects, carries a marker
// (holdsHidden).
func anyHidden(v any) bool {
	switch t := v.(type) {
	case string:
		return holdsHidden(t)
	case []any:
		return slices.ContainsFunc(t, anyHidden)
	case map[string]any:
		for _, x := range t {
			if anyHidden(x) {
				return true
			}
		}
	}
	if fields := jsonFields(v); fields != nil {
		return anyHidden(fields)
	}
	return false
}

// maskURLPassword hides the password of an address that holds one. Only an
// address Go parses as Home Assistant does (no character urlsplit drops,
// no space around it, no password Go cuts short) and that holds no other
// address with a password keeps its user, host, and path: its userinfo
// ends at the last @ before its path, as both read it. Any other is hidden
// whole. A second pass changes nothing.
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
				if colon := strings.Index(text[start:start+max(at, 0)], ":"); at >= 0 && colon >= 0 && !shownWithPassword(text[start+at+1:]) { // a second address with a password: whole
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
// form shows hidden (or HA NOVA or the NOVA App hid already), with no
// default Home Assistant fills in, or one not shown to equal it: a default
// that holds a password or marker may differ from it before hiding.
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
		case (flowValueWhole(field, suggested) || holdsURLPassword(suggested) || anyHidden(suggested)) &&
			!(fills && reflect.DeepEqual(fill, suggested) && !holdsURLPassword(fill) && !anyHidden(fill)):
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

// markerPath: the keys down to the first value in body that holds a
// marker (anyHidden); none without one.
func markerPath(body any) []string {
	fields, _ := body.(map[string]any)
	for _, key := range sortedKeys(fields) {
		if inner, ok := fields[key].(map[string]any); ok {
			if path := markerPath(inner); path != nil {
				return append([]string{key}, path...)
			}
		} else if anyHidden(fields[key]) {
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

// flowLeftOut: the fields a flow step POST leaves out whose stored value it
// may lose (formLeftOut), each by its path joined with "/"; none for any
// other item or without its flow's form (formSecretSet refused the step
// already).
func flowLeftOut(paths runtimePaths, endpoint string, payload map[string]any) []any {
	method, _ := payload["method"].(string)
	raw, _ := payload["path"].(string)
	target, _ := relayCorePath(raw)
	m := rawFlowPath.FindStringSubmatch(target)
	if endpoint != "core" || !strings.EqualFold(strings.TrimSpace(method), http.MethodPost) || m == nil || m[2] == "" {
		return nil
	}
	form, err := readFlowForm(paths, m[2][1:])
	if err != nil {
		return nil
	}
	var out []any
	for _, field := range formLeftOut(form, payload["body"]) {
		out = append(out, strings.Join(field, "/"))
	}
	return out
}

// keepFlowLeftOut keeps item i's flowLeftOut in the plan's basis, before
// the plan is sealed: its preview says it (flowNote), and its apply sends
// it only while it leaves out nothing more (flowLeftOutUnchanged).
func (n *rawNamer) keepFlowLeftOut(i int, endpoint string, payload map[string]any) {
	if n.s == nil {
		return
	}
	if out := flowLeftOut(n.s.paths, endpoint, payload); out != nil {
		if n.flows == nil {
			n.flows = map[string]any{}
		}
		n.flows[strconv.Itoa(i)] = out
	}
}

// flowNote: a flow step that leaves out a field whose stored value it may
// lose (keepFlowLeftOut) says so in its preview; "" for any other item.
func (n *rawNamer) flowNote(lang string, i int) string {
	left, _ := n.flows[strconv.Itoa(i)].([]any)
	var names []string
	for _, x := range left {
		field, _ := x.(string)
		names = append(names, sayText(strings.ReplaceAll(field[strings.LastIndex(field, "/")+1:], "_", " "), true))
	}
	if len(names) == 0 {
		return ""
	}
	return confirmT(lang, "raw.flow_clears", "fields", sayAll(lang, names))
}

// flowLeftOutUnchanged runs right before item i, a flow step, is sent:
// every field it leaves out whose stored value it may lose was in the
// plan's basis, so its preview said so; an earlier item of the plan may
// have shown a new form since.
func flowLeftOutUnchanged(paths runtimePaths, i int, endpoint string, payload, basis map[string]any) error {
	flows, _ := basis["flows"].(map[string]any)
	sealed, _ := flows[strconv.Itoa(i)].([]any)
	for _, x := range flowLeftOut(paths, endpoint, payload) {
		if field, _ := x.(string); !slices.Contains(sealed, x) {
			return rawRefusal("flow step", "the setup form now holds a stored value HA NOVA hid for "+strconv.Quote(field[strings.LastIndex(field, "/")+1:])+
				", which this step leaves out and could clear, and the preview didn't say so")
		}
	}
	return nil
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
	return fmt.Sprintf("the dialog's form %q holds a stored value HA NOVA hid for %s, which this step leaves out and could clear, so nothing more was sent; start the dialog again without declared steps and plan this step from the form it answers with: its preview says what may be cleared", stepID, strings.Join(names, ", "))
}
