package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Opening and closing a Zigbee network from chat (docs/work/2026-11-30-radio-pairing-spec.md,
// D1, D2, D5 option A): ZHA's zha.permit and Zigbee2MQTT's permit_join
// request, each in one strict shape. Opening is a preview, and typed when
// any automation or script in the home reaches a typed action
// (joinListeners); closing is ordinary, and typed only when what it sets
// off reaches one (closeListeners).
// Install codes stay in the Home Assistant UI.

// zigbeePermitTopic: Zigbee2MQTT's permit_join request on the default base
// topic. Any other topic or request keeps the mqtt.publish rule (typed).
const zigbeePermitTopic = zigbeeBridge + "permit_join"

var ieeePattern = regexp.MustCompile(`^([0-9a-fA-F]{2}:){7}[0-9a-fA-F]{2}$`)

// zigbeePermit: the stack a call opens or closes, and for how many seconds
// (0 closes); ok is false for anything outside the strict shape: zha.permit
// with a whole duration 0-254 and an ieee only while opening; mqtt.publish
// of a JSON object {"time": 0-254} (a "device" name only while opening) to
// the permit_join topic, retain absent or false, no other field.
func zigbeePermit(service string, data map[string]any) (stack string, seconds int, ok bool) {
	whole := func(v any) (int, bool) {
		n, isNumber := v.(float64)
		return int(n), isNumber && n >= 0 && n <= 254 && n == math.Trunc(n)
	}
	only := func(m map[string]any, keys ...string) bool {
		for key := range m {
			if !slices.Contains(keys, key) {
				return false
			}
		}
		return true
	}
	switch service {
	case "zha.permit":
		seconds, timed := whole(data["duration"])
		ieee, via := data["ieee"]
		text, _ := ieee.(string)
		return "zha", seconds, timed && only(data, "duration", "ieee") && (!via || seconds > 0 && ieeePattern.MatchString(text))
	case "mqtt.publish":
		payload, isText := data["payload"].(string)
		retain, retained := data["retain"]
		var body map[string]any
		if data["topic"] != zigbeePermitTopic || !isText || isTemplated(payload) || retained && retain != false || !only(data, "topic", "payload", "retain") ||
			gateDuplicateKeys([]byte(payload)) || json.Unmarshal([]byte(payload), &body) != nil || body == nil {
			return "", 0, false
		}
		seconds, timed := whole(body["time"])
		device, via := body["device"]
		name, _ := device.(string)
		named := strings.TrimSpace(name) != "" && len([]rune(name)) <= 60
		return "zigbee2mqtt", seconds, timed && only(body, "time", "device") && (!via || seconds > 0 && named)
	}
	return "", 0, false
}

// canonicalPermitJoin: a direct permit_join call's payload as the one JSON
// text sent, shown, and hashed (a --set object, spaces, key order); a
// payload that doesn't parse, or names a key twice, stays as given for
// validate to refuse.
func canonicalPermitJoin(service string, data map[string]any) {
	if service != "mqtt.publish" || data["topic"] != zigbeePermitTopic {
		return
	}
	body, _ := data["payload"].(map[string]any)
	if text, isText := data["payload"].(string); isText && !gateDuplicateKeys([]byte(text)) {
		_ = json.Unmarshal([]byte(text), &body)
	}
	if body != nil {
		canonical, _ := json.Marshal(body)
		data["payload"] = string(canonical)
	}
}

// installCodeKeys: zha.permit fields that carry a device's install code (a
// secret: whoever holds it can add the device); staticRefusal sends them to
// the Home Assistant UI until the plan file can keep a secret (phase 2).
var installCodeKeys = []string{"install_code", "qr_code", "source_ieee"}

// zigbeePermitInvalid: why a direct call can't open or close a Zigbee
// network as asked; nil for every other call, and for an install code,
// which staticRefusal answers.
func zigbeePermitInvalid(req planCallRequest) error {
	if req.Service == "zha.permit" && slices.ContainsFunc(installCodeKeys, func(key string) bool { _, set := req.Data[key]; return set }) {
		return nil
	}
	_, _, ok := zigbeePermit(req.Service, req.Data)
	targeted := len(req.EntityIDs) > 0 || req.Match != "" || req.Area != "" || req.Device != ""
	switch {
	case req.Service == "zha.permit" && (!ok || targeted):
		return fmt.Errorf("zha.permit takes only duration, a whole number of seconds from 1 to 254 (0 closes the network), and while opening an ieee (xx:xx:xx:xx:xx:xx:xx:xx) of the router to join through; no targets")
	case req.Service == "mqtt.publish" && req.Data["topic"] == zigbeePermitTopic && (!ok || targeted):
		return fmt.Errorf(`a permit_join request takes only topic and payload {"time": <whole seconds 1-254, 0 closes>} with an optional "device" (a router's name) while opening; no retain, qos, or other field`)
	}
	return nil
}

// configLastChanged: every automation's and script's last_changed and run
// count in a state list (GET /api/states); an off automation started by
// hand changes only its run count. A list that doesn't decode is an error.
func configLastChanged(body json.RawMessage) (map[string]string, error) {
	var states []struct {
		EntityID    string `json:"entity_id"`
		LastChanged string `json:"last_changed"`
		Attributes  struct {
			Current any `json:"current"`
		} `json:"attributes"`
	}
	if err := json.Unmarshal(body, &states); err != nil {
		return nil, err
	}
	changed := map[string]string{}
	for _, st := range states {
		if domain, _ := splitID(st.EntityID); domain == "automation" || domain == "script" {
			changed[st.EntityID] = fmt.Sprintf("%s|%v", st.LastChanged, st.Attributes.Current)
		}
	}
	return changed, nil
}

// recheckJoin reads the state list once more, past the memo, before a plan
// that opens or closes a Zigbee network is sealed: an automation or script
// that was added, removed, reloaded, turned on or off, or started without
// its config read since the census was never classified, so that is a gap.
// A new run of a config the census read is no gap: that config was
// classified whatever its runs.
func (e *tierEngine) recheckJoin() {
	if len(e.joined) == 0 && !e.closing || e.listeners == nil {
		return
	}
	data, err := e.s.readFresh("core", map[string]any{"method": http.MethodGet, "path": "/api/states"}, relaySessionRequestTimeout)
	var core struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	if err == nil {
		err = json.Unmarshal(data, &core)
	}
	if err == nil {
		err = stateListError(core.Status, core.Body, nil)
	}
	var now map[string]string
	if err == nil {
		now, err = configLastChanged(core.Body)
	}
	if err != nil {
		e.readFailed("", viaListenerScan, "automations before sealing")
		return
	}
	for _, id := range slices.Sorted(maps.Keys(now)) {
		was, known := e.listeners.changed[id]
		changed, _, _ := strings.Cut(was, "|")
		nowChanged, _, _ := strings.Cut(now[id], "|")
		if !known || changed != nowChanged || was != now[id] && e.configs[id] == nil {
			e.gap(reasonListener, id, viaListenerScan, "changed since the census")
			return
		}
	}
	if len(now) != len(e.listeners.changed) {
		e.gap(reasonListener, "", viaListenerScan, "an automation or script was removed since the census")
	}
}

// joinEvents: what opening a network, and a device that joins, fires on
// the event bus; a listener added to them before sealing is a gap
// (recheckListeners).
var joinEvents = map[string][]string{
	"zha":         {"device_registry_updated", "entity_registry_updated", "state_changed", "zha_event"},
	"zigbee2mqtt": {"device_registry_updated", "entity_registry_updated", "state_changed"},
	"matter":      {"device_registry_updated", "entity_registry_updated", "state_changed"},
	"zwave_js":    {"device_registry_updated", "entity_registry_updated", "state_changed"},
}

// joinListeners classifies every automation and script in the home as a
// consumer of a join, whatever its triggers: a device that joins can set
// off triggers in more ways than a census of them can bound (an id it takes
// over, an unavailable entity it brings back, a template, a device or area
// trigger), so one that reaches a typed action (an unlock, an opening, a
// disarm) makes opening the network typed (decision A, 2026-12-02). Automations come from the census (each enabled or running
// one); scripts from the state list, each read within the consumer budget.
// An unreadable census, or one over the read budget, is typed. Only a
// typed result counts: a lower one leaves the call's tier as it was, and a
// step that would stop HA NOVA's own App makes it typed, not refused (it is
// no step of this call). Known limits: a listener outside automations and
// scripts is not seen; a script is read as stored, so an edit not yet
// reloaded is read as the new version; a running automation is read with
// its default variables.
func (e *tierEngine) joinListeners(stack string) {
	first := len(e.joined) == 0
	for _, t := range joinEvents[stack] {
		if !slices.Contains(e.joined, t) {
			e.joined = append(e.joined, t)
		}
	}
	if !first { // a script that opens the network is one of them
		return
	}
	e.typedOnly(func() {
		table := e.listenerTable()
		if table == nil {
			return
		}
		for _, id := range slices.Sorted(maps.Keys(table.changed)) {
			domain, _ := splitID(id)
			if domain == "automation" {
				if _, read := e.configs[id]; read {
					e.consumer(id, cmp.Or(map[string]string{"matter": "matter join", "zwave_js": "z-wave join"}[stack], "zigbee join"), "", 1, nil)
				}
				continue
			}
			if _, cached := e.configs[id]; !cached {
				if e.reads++; e.reads > tierMaxConsumers {
					e.gap(reasonLimitCut, "", "", fmt.Sprintf("more than %d consumer configs", tierMaxConsumers))
					return
				}
			}
			if cfg, ok := e.runConfig(id, "script", "consumer"); ok {
				e.walk(cfg["sequence"], id+"/sequence", 1)
			}
		}
	})
}

// closeTopics: every topic a Zigbee2MQTT close publishes or makes the
// bridge publish: the request itself, the bridge's answer, its info
// (permit_join false, which the permit-join entities follow), and the info
// line it logs on bridge/logging (Zigbee2MQTT lib/extension/bridge.ts,
// lib/zigbee.ts). Nothing else under zigbee2mqtt/bridge/ (state, devices,
// event, groups) changes on a close.
var closeTopics = []string{zigbeePermitTopic, "zigbee2mqtt/bridge/response/permit_join", "zigbee2mqtt/bridge/info", "zigbee2mqtt/bridge/logging"}

// closeListeners classifies what closing a Zigbee2MQTT network sets off
// (Captain's decision A, 2026-12-03), with the precision any entity change
// gets: the bridge's permit-join entities change state, so their consumers
// are scanned as an ordinary call's targets are (scanConsumers: what
// search/related lists, matched on its triggers); and the close publishes
// closeTopics, so every read automation or running script with an MQTT
// trigger, also in a wait, that can match one of them is classified as a
// consumer. A state_changed or every-event trigger that names no
// permit-join entity, a template trigger, and a wait on events or on a
// computed id are inspected as for a light change: not at all, beyond what
// search/related lists (2026-12-06, after a real home's close was typed
// through such listeners while a light change there was ordinary). Only a
// typed result counts (typedOnly), so a close asks only when one of them
// reaches an unlock, an opening, or a disarm. A wait that names a
// permit-join entity counts too (a run waiting for the window to close),
// and so does an MQTT wait, whether or not its automation runs, since a run
// that starts before sealing is no gap (recheckJoin). A registry or census that can't be read, or a running
// script it can't read, is typed, and the census is rechecked before
// sealing. The census reads every enabled automation's config once
// (batched; tierMaxAutomations), and nothing else in the home; ZHA's close
// changes no entity and publishes nothing, so it reads nothing. Known
// limit: an MQTT entity of the user's own on a bridge topic is classified
// only through the permit-join entities' consumers.
func (e *tierEngine) closeListeners(stack string) {
	if stack != "zigbee2mqtt" {
		return
	}
	e.closing = true
	e.typedOnly(func() {
		rows, err := e.fullRegistry()
		if err != nil {
			e.readFailed("", "", "registry")
			return
		}
		var permits []string
		for _, row := range rows {
			if uid := string(row.UniqueID); row.Platform == "mqtt" && strings.HasPrefix(uid, "bridge_") && strings.HasSuffix(uid, "_zigbee2mqtt") && strings.Contains(uid, "_permit_join") {
				permits = append(permits, row.EntityID)
				e.scanConsumers(row.EntityID, 0, stateDelta{})
			}
		}
		table := e.listenerTable()
		if table == nil {
			return
		}
		if table.unreadRun {
			e.gap(reasonListener, "", viaListenerScan, "a running script couldn't be read")
		}
		for _, id := range slices.Sorted(maps.Keys(table.changed)) {
			cfg := e.configs[id]
			if cfg == nil || !closeConsumer(cfg, permits) {
				continue
			}
			if domain, _ := splitID(id); domain == "script" { // a running one may wait on it
				if cfg, ok := e.runConfig(id, "script", "consumer"); ok {
					e.walk(cfg["sequence"], id+"/sequence", 1)
				}
				continue
			}
			e.consumer(id, "zigbee close", "", 1, nil)
		}
	})
}

// closeConsumer: cfg's own triggers, or a wait_for_trigger anywhere in it,
// hold an enabled MQTT trigger whose topic filter matches one of
// closeTopics (a templated or unreadable topic can match anything), or a
// wait_template or wait_for_trigger names a permit-join entity: a run
// waiting for the window to close goes on when it closes, which
// search/related doesn't list.
func closeConsumer(cfg map[string]any, permits []string) bool {
	names := func(v any) bool {
		text, _ := json.Marshal(v)
		return slices.ContainsFunc(permits, func(id string) bool { return strings.Contains(strings.ToLower(string(text)), id) })
	}
	onClose := func(triggers []map[string]any) bool {
		return slices.ContainsFunc(triggers, func(trigger map[string]any) bool {
			if firstPresent(trigger, "trigger", "platform") != "mqtt" {
				return false
			}
			filter, ok := trigger["topic"].(string)
			return !ok || isTemplated(filter) || slices.ContainsFunc(closeTopics, func(topic string) bool { return topicMatches(filter, topic) })
		})
	}
	var waits func(node any) bool
	waits = func(node any) bool {
		switch n := node.(type) {
		case []any:
			return slices.ContainsFunc(n, waits)
		case map[string]any:
			if onClose(flattenTriggers(n["wait_for_trigger"])) || n["wait_template"] != nil && names(n["wait_template"]) || names(flattenTriggers(n["wait_for_trigger"])) {
				return true
			}
			for _, v := range n {
				if waits(v) {
					return true
				}
			}
		}
		return false
	}
	return onClose(flattenTriggers(firstPresent(cfg, "triggers", "trigger"))) || waits(cfg)
}

// topicMatches: an MQTT topic filter matches topic (+ one level, # the
// rest, its parent included).
func topicMatches(filter, topic string) bool {
	want, levels := strings.Split(filter, "/"), strings.Split(topic, "/")
	for i, level := range want {
		switch {
		case level == "#":
			return true
		case i >= len(levels) || level != "+" && level != levels[i]:
			return false
		}
	}
	return len(want) == len(levels)
}

// typedOnly runs check and keeps what it found only when that is typed: a
// lower class leaves the call's tier as it was, and a step that would stop
// HA NOVA's own App makes it typed, not refused (it is no step of this call).
func (e *tierEngine) typedOnly(check func()) {
	level, reasons, own := e.level, len(e.reasons), e.ownApp
	defer func() {
		stops := e.ownApp
		e.ownApp = own
		if e.level < tierTyped {
			for _, r := range e.reasons[reasons:] {
				delete(e.seen, r.Code+"|"+r.EntityID+"|"+r.Via+"|"+r.Detail)
			}
			e.level, e.reasons = level, e.reasons[:reasons]
		}
		if stops != own {
			e.raise(tierTyped, *stops)
		}
		if e.level > tierTyped && level <= tierTyped {
			e.level = tierTyped
		}
	}()
	check()
}
