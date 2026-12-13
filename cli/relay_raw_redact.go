package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// redactSecrets hides, in every Relay response before an agent, --jq, a file,
// or a snapshot sees it:
//   - what lets anyone act as a Companion phone without a login
//     (confirm_phone.go): its webhook id — the prefix of a mobile_app entity's
//     registry unique_id, and data.webhook_id of the app's notification events
//     (Android sends it; automation traces keep the event) — and, with nonces,
//     a phone confirmation's live action ids. A webhook id lets anyone fire a
//     tap as the phone's user, redirect its pushes, or call services. Other
//     webhook ids (an automation's webhook trigger) stay.
//   - stored codes, passwords, and keys: a lock's or alarm panel's
//     default_code (entity registry options, also in the old values of
//     entity_registry_updated events), the backup encryption password
//     (backup/config/info), the Thread network dataset (otbr/info), an MQTT
//     alarm panel's code in its discovery payload (mqtt/device/debug_info),
//     and the current value of a secret field in a config or options flow
//     form.
//   - a camera's or image entity's short-lived access_token attribute and the
//     token parameter of its entity_picture (the path stays): the token opens
//     /api/camera_proxy_stream (live video) or the image for minutes, with no
//     login. Frames come from /api/camera_proxy/<id> with the Relay's own auth.
//     With nonces (a live ws or core response), also in text that prints one
//     (hideStreamTokenText): a template's output, a media browser thumbnail.
//
// A set value becomes a fixed marker, an empty one stays empty, so "is a code
// set" stays readable. Nothing the skills or verbs read needs the values;
// writes that carry a marker back are refused (holdsHiddenValue).
func redactSecrets(body []byte, nonces bool) []byte { return redactFrom(body, nonces, 0) }

// redactFrom is redactSecrets with its lists kept as bytes from level top
// (decodeAt); -1 decodes every element.
func redactFrom(body []byte, nonces bool, top int) []byte {
	if !mayHoldSecret(body, nonces) {
		return body
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	v, err := decodeAt(dec, top, nonces)
	if err == nil {
		_, err = dec.Token()
		if err == io.EOF {
			err = nil
		} else if err == nil {
			err = errors.New("trailing data")
		}
	}
	if err != nil && top >= 0 { // a row Decode refuses (one nested past its depth limit) is the whole walk's to judge
		return redactFrom(body, nonces, -1)
	}
	if err != nil { // plain text, or trailing data: never rewrite a malformed response into a valid one
		if hidden, did := hideStreamTokenText(string(body)); nonces && did {
			return []byte(hidden)
		}
		return body
	}
	v, changed := redactValue(v, nonces)
	if !changed {
		return body
	}
	out, err := marshalPlain(v)
	if err != nil {
		return body
	}
	return out
}

// mayHoldSecret: body spells something redactValue hides, in any case
// (redactValue folds case: a phone event's name, a key); without one,
// nothing in it is hidden. It lowers a window at a time, so a large answer
// costs no copy of its size; windows overlap by more than any word's bytes.
func mayHoldSecret(body []byte, nonces bool) bool {
	const window, overlap = 64 << 10, 64
	for start := 0; start < len(body); start += window {
		lower := bytes.ToLower(body[start:min(len(body), start+window+overlap)])
		has := func(word string) bool { return bytes.Contains(lower, []byte(word)) }
		if has("mobile_app") || has("ios.notification") || nonces && has("hanova_") || has("default_code") ||
			has("create_backup") || has("active_dataset_tlvs") || has("dsk") || has("provision_") || has("data_schema") || has("description_placeholders") || has("discovery_data") ||
			has(`/config"`) || has(`"camera.`) || has(`"image.`) || has("access_token") ||
			has(`\u`) || nonces && has("oken") { // an escaped key spells none of these
			return true
		}
	}
	return false
}

// jsonObject keeps an object's key order, so a redacted config keeps its
// order (variables run top-down; snapshot verify compares order).
type jsonObject struct {
	keys []string
	vals map[string]any
	dup  bool // the source repeated a key
}

func (o *jsonObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := marshalPlain(key)
		v, err := marshalPlain(o.vals[key])
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func marshalPlain(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

// decodeOrdered decodes one JSON value; objects become *jsonObject.
func decodeOrdered(dec *json.Decoder) (any, error) { return decodeAt(dec, -1, false) }

// decodeAt is decodeOrdered, except on the way to a response's list: the
// list itself, a Relay answer's data, a core answer's data.body, or the
// compact registry's data.entities (level 0, 1, 2: the object keys taken
// from the top; -1 off that way). There an
// element that spells no secret and no escape stays its own bytes, so only
// the elements that may hold one are decoded and written again: in a large
// home's entity registry or state list that is a few rows of thousands
// (MAR-307). redactValue looks at nothing above an element, so each element
// is redacted as it would be in the whole.
func decodeAt(dec *json.Decoder, level int, nonces bool) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('{'):
		o := &jsonObject{vals: map[string]any{}}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ := keyTok.(string)
			next := -1
			if level == 0 && key == "data" || level == 1 && (key == "body" || key == "entities") {
				next = level + 1
			}
			v, err := decodeAt(dec, next, nonces)
			if err != nil {
				return nil, err
			}
			if _, dup := o.vals[key]; dup {
				o.dup = true // re-encoded, so no hidden duplicate survives
			} else {
				o.keys = append(o.keys, key)
			}
			o.vals[key] = v
		}
		_, err = dec.Token()
		return o, err
	case json.Delim('['):
		list := []any{}
		for dec.More() {
			var v any
			if level < 0 {
				v, err = decodeAt(dec, -1, false)
			} else {
				v, err = decodeElement(dec, nonces)
			}
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err = dec.Token()
		return list, err
	}
	return tok, nil
}

// decodeElement decodes one list element, or keeps its bytes when it spells
// no secret and no escape (a nested JSON string escapes its quotes).
func decodeElement(dec *json.Decoder, nonces bool) (any, error) {
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if !mayHoldSecret(raw, nonces) && !bytes.Contains(raw, []byte(`\`)) {
		return raw, nil
	}
	sub := json.NewDecoder(bytes.NewReader(raw))
	sub.UseNumber()
	return decodeOrdered(sub)
}

// jsonFields returns an object's fields, or nil.
func jsonFields(v any) map[string]any {
	if o, ok := v.(*jsonObject); ok {
		return o.vals
	}
	return nil
}

const (
	phoneSecretHidden = "(hidden: a phone's webhook id or confirmation id)"
	secretHidden      = "(hidden: a stored code, password, or key)"
)

// secretFlowNames, secretFlowParts, secretFlowSuffixes: flow form fields
// whose current value is a secret even without a password selector or
// Secret() flag. No bare "_code" suffix: country_code and zip_code are not
// secrets; only string values are hidden, so max_tokens or use_psk stay.
var (
	secretFlowNames = map[string]bool{"code": true, "pin": true, "key": true, "apikey": true, "bindkey": true, "passkey": true,
		"default_code": true, "pin_code": true, "user_code": true, "usercode": true, "installer_code": true, "master_code": true,
		"alarm_code": true, "disarm_code": true, "arm_code": true, "access_code": true, "pass": true, "pwd": true, "passcode": true,
		"pincode": true, "pairing_code": true, "otp": true, "otp_code": true, "mfa_code": true, "2fa": true}
	secretFlowParts    = []string{"password", "passphrase", "secret", "token", "psk"}
	secretFlowSuffixes = []string{"_key", "_pin"}
)

// hideSet replaces m[key] with the marker when it is set (not null, not "").
func hideSet(m map[string]any, key string) bool {
	if x, ok := m[key]; ok && x != nil && x != "" && x != secretHidden {
		m[key] = secretHidden
		return true
	}
	return false
}

func redactValue(v any, nonces bool) (any, bool) {
	changed := false
	switch t := v.(type) {
	case string:
		if nonces && strings.Contains(t, "HANOVA_") {
			return phoneSecretHidden, true
		}
		if dsk, placeholder := strings.CutPrefix(t, "provision_"); placeholder && dskPattern.MatchString(dsk) { // a SmartStart placeholder device's identifier (radio_codes.go)
			return "provision_" + secretHidden, true
		}
		if hidden, did := hideStreamTokenText(t); nonces && did {
			return hidden, true
		}
	case *jsonObject:
		changed = redactObject(t.vals, nonces) || t.dup
	case []any:
		for i, x := range t {
			if redacted, did := redactValue(x, nonces); did {
				t[i], changed = redacted, true
			}
		}
	}
	return v, changed
}

// redactObject hides the secrets in one object and its children.
func redactObject(t map[string]any, nonces bool) bool {
	changed := false
	if t["platform"] == "mobile_app" {
		for _, key := range []string{"unique_id", "previous_unique_id"} {
			if id, ok := t[key].(string); ok && id != "" {
				t[key], changed = phoneSecretHidden, true
			}
		}
	}
	if eventType, ok := t["event_type"].(string); ok && phoneEventName(eventType) {
		if data := jsonFields(t["data"]); data != nil && data["webhook_id"] != nil {
			data["webhook_id"], changed = phoneSecretHidden, true
		}
	}
	if id, _ := t["entity_id"].(string); streamTokenEntity(id) { // a state: get_states, /api/states, an event's old_state and new_state
		changed = hideStreamToken(t, "attributes") || changed
	}
	if picture, _ := t["entity_picture"].(string); t["access_token"] != nil && streamProxyPicture(picture) { // bare attributes, as a trace keeps them
		changed = hideStreamTokenAttrs(t) || changed
	}
	for id, x := range t { // a compressed state keyed by entity id: subscribe_entities, history/history_during_period
		if !streamTokenEntity(id) {
			continue
		}
		states, isList := x.([]any)
		if !isList {
			states = []any{x, jsonFields(x)["+"]}
		}
		for _, state := range states {
			if fields := jsonFields(state); fields != nil {
				changed = hideStreamToken(fields, "a") || changed
			}
		}
	}
	changed = hideSet(t, "default_code") || changed
	changed = hideSet(t, "dsk") || changed // a Z-Wave device's key: whoever holds it can add the device
	changed = hideSet(t, "active_dataset_tlvs") || changed
	if backup := jsonFields(t["create_backup"]); backup != nil {
		changed = hideSet(backup, "password") || changed
	}
	if fields, ok := t["data_schema"].([]any); ok { // a config or options flow form
		changed = hideFlowSecrets(fields) || changed
	}
	if placeholders := jsonFields(t["description_placeholders"]); placeholders != nil { // a flow answer's
		changed = hidePlaceholders(placeholders) || changed
	}
	if payload := jsonFields(jsonFields(t["discovery_data"])["payload"]); payload != nil { // mqtt/device/debug_info: an MQTT alarm panel's code
		changed = hideSet(payload, "code") || changed
	}
	if data, ok := t["data"].(string); ok { // a snapshot saved as a JSON string
		if hidden := redactSecrets([]byte(data), nonces); string(hidden) != data {
			t["data"], changed = string(hidden), true
		}
	}
	if topic, _ := t["topic"].(string); strings.HasSuffix(topic, "/config") { // a retained discovery message from mqtt/subscribe
		if payload, ok := t["payload"].(string); ok {
			if hidden, did := hideDiscoveryCode(payload); did {
				t["payload"], changed = hidden, true
			}
		}
	}
	for key, x := range t {
		if redacted, did := redactValue(x, nonces); did {
			t[key], changed = redacted, true
		}
	}
	return changed
}

// hideDiscoveryCode hides an MQTT discovery config's code, also in a
// device config's components (cmps or components); the payload stays a
// JSON string.
func hideDiscoveryCode(payload string) (string, bool) {
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	config := jsonFields(v)
	if err != nil || config == nil {
		return payload, false
	}
	changed := hideSet(config, "code")
	for _, key := range []string{"cmps", "components"} { // HA accepts the abbreviation and the full key
		for _, c := range jsonFields(config[key]) {
			if component := jsonFields(c); component != nil {
				changed = hideSet(component, "code") || changed
			}
		}
	}
	out, err := marshalPlain(v)
	if !changed || err != nil {
		return payload, false
	}
	return string(out), true
}

// hideFlowSecrets hides the current value of each secret field of a
// serialized data_schema, inside a collapsible section too (HA nests none
// deeper): a text one, or any value of a field marked secret or a password
// box (a PIN as a number); a number whose name only says so is a setting.
// Any other field's address with a password shows without its password.
func hideFlowSecrets(fields []any) bool {
	changed := false
	for _, x := range fields {
		field := jsonFields(x)
		if field == nil {
			continue
		}
		if section, ok := field["schema"].([]any); ok && field["type"] == "expandable" {
			changed = hideFlowSecrets(section) || changed
			continue
		}
		for _, owner := range []map[string]any{field, jsonFields(field["description"])} {
			for _, key := range []string{"default", "suggested_value"} {
				if owner == nil {
					continue
				}
				if flowValueWhole(field, owner[key]) {
					changed = hideSet(owner, key) || changed
				} else if masked, did := maskURLPasswords(owner[key]); did { // an address with a password, whatever the field's name: its password part
					owner[key], changed = masked, true
				}
			}
		}
	}
	return changed
}

// hidePlaceholders: a flow answer's description_placeholders can repeat
// what a form holds (a validation step shows the input it checked): a
// value under a secret name is hidden, any other address with a password
// shows without its password.
func hidePlaceholders(placeholders map[string]any) bool {
	changed := false
	for key, value := range placeholders {
		if text, _ := value.(string); text != "" && secretFlowField(map[string]any{"name": key}) {
			changed = hideSet(placeholders, key) || changed
		} else if masked, did := maskURLPasswords(value); did {
			placeholders[key], changed = masked, true
		}
	}
	return changed
}

// secretFlowField: one serialized data_schema field that holds a secret: a
// Secret() field, a password text selector, or a secret field name.
func secretFlowField(m map[string]any) bool {
	if m["secret"] == true {
		return true
	}
	if text := jsonFields(jsonFields(m["selector"])["text"]); text != nil && text["type"] == "password" {
		return true
	}
	name, _ := m["name"].(string)
	name = strings.ToLower(name)
	for _, suffix := range []string{"_id", "_url", "_file", "_filename"} {
		if strings.HasSuffix(name, suffix) {
			return false
		}
	}
	for _, part := range secretFlowParts {
		if strings.Contains(name, part) {
			return true
		}
	}
	for _, suffix := range secretFlowSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return secretFlowNames[name]
}

// hiddenValueNext: what to do instead of writing a hidden marker back,
// which would replace the real value (a lock's code, a password).
const hiddenValueNext = "it holds a value HA NOVA hid, and sending it would replace the real code, password, or key. " +
	"For a lock's or alarm panel's options, leave out options_domain and options entirely; " +
	"for a backup, leave out password (the backup gets none); for a setup or options form, leave that field out where the step can go without it (say it may clear the value), else send the user to the Home Assistant UI"

// holdsHiddenValue: the decoded body carries a hidden marker (decoded, so a
// \u escape cannot hide one; UseNumber, so 1e1000 still decodes).
func holdsHiddenValue(body []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return false // not JSON: the Relay rejects it
	}
	plain, err := marshalPlain(v)
	return err != nil || bytes.Contains(plain, []byte(secretHidden)) || bytes.Contains(plain, []byte(phoneSecretHidden))
}
