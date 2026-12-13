package main

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
)

// A stored address can hold a password (rtsp://user:pw@camera) under any
// field name. A flow form's current values never show it: only its
// password part is hidden (maskURLPassword), so the model still sees the
// rest. Sending the hidden value back is refused with the step handed to
// Home Assistant (flowHiddenValueSent), and a step that leaves out a field
// whose current value was hidden says in its preview that the stored value
// may be cleared (flowNote).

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

// maskURLPassword hides the password of an address that holds one: from
// the user's colon to the last @, so a password with an @ stays hidden
// (an @ in the path hides more, never less). Without that shape the whole
// value is hidden.
func maskURLPassword(text string) (string, bool) {
	if !urlHoldsPassword(text) {
		return text, false
	}
	scheme, at := strings.Index(text, "://"), strings.LastIndex(text, "@")
	if scheme < 0 || at < scheme+3 {
		return secretHidden, true
	}
	colon := strings.Index(text[scheme+3:at], ":")
	if colon < 0 {
		return secretHidden, true
	}
	return text[:scheme+3+colon+1] + secretHidden + text[at:], true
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
		return urlHoldsPassword(t)
	case []any:
		for _, x := range t {
			if holdsURLPassword(x) {
				return true
			}
		}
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

// flowValueHidden: the redacted form shows value, a field's current value,
// hidden (hideFlowSecrets).
func flowValueHidden(field map[string]any, value any) bool {
	if value == nil || value == "" {
		return false
	}
	if secretFlowField(field) {
		_, text := value.(string)
		return text || field["secret"] == true || jsonFields(jsonFields(field["selector"])["text"])["type"] == "password"
	}
	return holdsURLPassword(value)
}

// formHiddenFields: the paths of a serialized data_schema's fields whose
// current value the form shows hidden and only the form holds: a
// suggested value, with no default Home Assistant fills in for a field
// left out.
func formHiddenFields(fields []any) [][]string {
	var found [][]string
	for _, x := range fields {
		field := jsonFields(x)
		name, _ := field["name"].(string)
		_, fills := field["default"]
		switch section, ok := field["schema"].([]any); {
		case name == "":
		case ok && field["type"] == "expandable":
			for _, inner := range formHiddenFields(section) {
				found = append(found, append([]string{name}, inner...))
			}
		case !fills && flowValueHidden(field, jsonFields(field["description"])["suggested_value"]):
			found = append(found, []string{name})
		}
	}
	return found
}

// flowHiddenValueSent: a flow step POST whose body sends a value HA NOVA
// hid back (a section's field by its own name); nil otherwise.
func flowHiddenValueSent(endpoint string, body []byte) error {
	payload, _ := decodeObject(body)
	method, _ := payload["method"].(string)
	raw, _ := payload["path"].(string)
	target, _ := relayCorePath(raw)
	if m := rawFlowPath.FindStringSubmatch(target); endpoint != "core" || !strings.EqualFold(strings.TrimSpace(method), http.MethodPost) || m == nil || m[2] == "" {
		return nil
	}
	if field := hiddenFieldIn(payload["body"]); field != "" {
		return rawFlowSecret{field: field, path: target, hidden: true}
	}
	return nil
}

func hiddenFieldIn(body any) string {
	fields, _ := body.(map[string]any)
	for _, key := range sortedKeys(fields) {
		if section, ok := fields[key].(map[string]any); ok {
			if field := hiddenFieldIn(section); field != "" {
				return field
			}
		} else if plain, err := marshalPlain(fields[key]); err == nil && bytes.Contains(plain, []byte(secretHidden)) {
			return key
		}
	}
	return ""
}

// flowNote: a flow step that leaves out a field whose current value HA
// NOVA hid and only the form held may clear that stored value; its preview
// says so. "" for any other item.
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
	for _, field := range form.Hidden {
		value := payload["body"]
		for _, key := range field {
			inner, _ := value.(map[string]any)
			value = inner[key]
		}
		if len(field) > 0 && (value == nil || value == "") {
			names = append(names, sayText(strings.ReplaceAll(field[len(field)-1], "_", " "), true))
		}
	}
	if len(names) == 0 {
		return ""
	}
	return confirmT(lang, "raw.flow_clears", "fields", sayAll(lang, names))
}
