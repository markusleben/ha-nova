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
// request, each in one strict shape. Opening is a preview, closing ordinary;
// an automation a join can set off that reaches a typed action makes either
// typed (joinListeners). Install codes stay in the Home Assistant UI.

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

// entityToken: an entity id inside a trigger's JSON, lowercased as Home
// Assistant lowercases them.
var entityToken = regexp.MustCompile(`[a-z_][a-z0-9_]*\.[a-z0-9_]+`)

// registryToken: an entity registry id (a UI trigger names an entity by
// it); joinListeners maps it to the entity id.
var registryToken = regexp.MustCompile(`\b[0-9a-f]{32}\b`)

// joinTokens: the entity ids a trigger other than an event or MQTT one
// names anywhere in its fields (state, numeric_state, a device trigger's
// entity_id, a target, a zone's person), and "" for any entity when it is
// a template trigger or holds a template. Unknown shapes are read the same
// way, so a token that is no id only widens the count.
func joinTokens(trigger map[string]any) []string {
	kind := firstPresent(trigger, "trigger", "platform")
	if kind == "event" || kind == "mqtt" {
		return nil
	}
	fields := maps.Clone(trigger)
	delete(fields, "trigger")
	delete(fields, "platform")
	delete(fields, "id")
	raw, _ := json.Marshal(rendered(fields))
	text := strings.ToLower(string(raw))
	ids := append(slices.DeleteFunc(entityToken.FindAllString(text, -1), notEntity), registryToken.FindAllString(text, -1)...)
	if kind == "template" || strings.Contains(text, "{{") || strings.Contains(text, "{%") {
		ids = append(ids, "")
	}
	return ids
}

// recheckJoin reads the state list once more, past the memo, before a plan
// that opens or closes a network is sealed: an automation or script that
// was reloaded, added, or removed since the census may hold triggers it
// never read, so that is a gap.
func (e *tierEngine) recheckJoin() {
	if len(e.joined) == 0 || e.listeners == nil {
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
	if err != nil {
		e.readFailed("", viaListenerScan, "automations before sealing")
		return
	}
	now := newJoinState(core.Body).changed
	if !maps.Equal(now, e.listeners.joinState.changed) {
		e.gap(reasonListener, "", viaListenerScan, "an automation or script changed since the census")
	}
}

// joinEvents: what opening or closing a network, and a device that joins,
// fires on the event bus for automations. ZHA adds zha_event (a new device's
// first commands); Zigbee2MQTT publishes on its own topics and on the MQTT
// discovery prefix instead.
var joinEvents = map[string][]string{
	"zha":         {"device_registry_updated", "entity_registry_updated", "state_changed", "zha_event"},
	"zigbee2mqtt": {"device_registry_updated", "entity_registry_updated", "state_changed"},
}

// joinListeners classifies every automation a join can set off as a
// consumer: each enabled automation's event trigger on joinEvents, every
// other trigger that names an id a new entity can take or change
// (joinState) or holds a template; and for
// Zigbee2MQTT every MQTT trigger (the discovery prefix is configurable, so
// no topic is ruled out) and the consumers of the bridge's own entities
// (its permit-join switch). A running wait on them is a gap. Home
// Assistant's own listeners on these events outnumber any automation, so
// the live count isn't compared, only rechecked before sealing (known
// limit: a listener outside automations and the consumer managers is not
// seen); an unreadable census or registry is typed.
func (e *tierEngine) joinListeners(stack string) {
	table := e.listenerTable()
	if table == nil {
		return
	}
	e.joined = joinEvents[stack]
	entityOf := map[string]string{} // registry id → entity id; a device id or one gone names no new entity
	rows, err := e.fullRegistry()
	for _, row := range rows {
		entityOf[row.ID] = row.EntityID
	}
	resolve := func(id string) (string, bool) {
		if len(id) != 32 || !registryToken.MatchString(id) {
			return id, true
		}
		if err != nil {
			return "", true // unread: any entity
		}
		entity, found := entityOf[id]
		return entity, found
	}
	var hits []listenerHit
	for _, hit := range table.joins {
		if entity, found := resolve(hit.entity); found {
			hits = append(hits, listenerHit{automation: hit.automation, entity: entity})
		}
	}
	waits := map[string]bool{}
	for id := range table.joinWaits {
		if entity, found := resolve(id); found {
			waits[entity] = true
		}
	}
	var reached []string
	for _, hit := range hits {
		reached = append(reached, hit.entity)
	}
	for id := range waits {
		reached = append(reached, id)
	}
	slices.Sort(reached)
	e.templateChanges(table.joinState, slices.Compact(reached))
	var waiting []string
	for id := range waits {
		if table.joinState.joins(id) {
			waiting = append(waiting, cmp.Or(id, "a template"))
		}
	}
	if len(waiting) > 0 {
		slices.Sort(waiting)
		e.gap(reasonListener, "", viaListenerScan, "a running wait listens to an entity a new device can add or change: "+strings.Join(waiting, ", "))
	}
	for _, hit := range hits {
		if table.joinState.joins(hit.entity) {
			e.consumer(hit.automation, "state:"+cmp.Or(hit.entity, "template"), "", 1, nil)
		}
	}
	for _, t := range joinEvents[stack] {
		if table.waits[t] || table.waits[""] {
			e.gap(reasonListener, "", viaListenerScan, t+": a running wait_for_trigger listens")
		}
		for _, hit := range table.hits[t] {
			e.consumer(hit.automation, "event:"+t, "", 1, nil)
		}
	}
	if stack != "zigbee2mqtt" {
		return
	}
	if table.waits[mqttWait] {
		e.gap(reasonListener, "", viaListenerScan, "a running wait_for_trigger listens to MQTT")
	}
	for _, hit := range table.mqtt {
		e.consumer(hit.automation, "mqtt:"+hit.topic, "", 1, nil)
	}
	for _, id := range e.registryIDs(func(row fullRegistryRow) bool { // Zigbee2MQTT's bridge entities: bridge_<coordinator>_<name>_zigbee2mqtt
		unique := string(row.UniqueID)
		return row.Platform == "mqtt" && strings.HasPrefix(unique, "bridge_") && strings.HasSuffix(unique, "_zigbee2mqtt")
	}) {
		e.scanConsumers(id, 0, stateDelta{})
	}
}
