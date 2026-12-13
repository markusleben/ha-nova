package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Where the lines of a raw plan (plan_raw_say.go) read their names: one
// read per list and plan, never an id alone when a name can be read.

// rawNamer reads names for the lines, each list once per plan.
type rawNamer struct {
	wwwPlanned int64 // bytes of the www deletes planned so far, whose copies the Relay will keep (mediaRoom)
	s          *relaySession
	e          *tierEngine
	lists      map[string]map[string]string // list request → id → name
	prefs      map[string]any               // energy/get_prefs (rawItemTier)
	prefsOK    bool
	prefsRead  bool
	snapshots  map[string]any      // the snapshot store's list, by file (snapshotListed)
	deleting   map[string]any      // the listed entries of the copies the plan deletes
	removing   map[string]any      // device id → the devices and entities deleting it removes (deviceEntities)
	scenes     map[string]any      // scene id → the live config a save replaces, or "absent" (sceneKept)
	dropped    map[string][]string // scene id → the members its save removes after a copy (sceneKept)
	listed     []string            // the names the last targets call listed

	classedOnly  bool              // accessWhy's second pass: covers without a class don't count
	coverClasses map[string]string // one raw item's cover classes, read once for both passes (capableOnce)
	registryMemo *rawRegistries    // one raw item's registries, read once for both passes (registries)

	helpers     map[string]any          // "<type without /update>/<id>" → the live item a guarded update replaces (helperKept)
	helperDrops map[string][]helperDrop // the same key → what its update removes after a copy (helperKept)
	files       map[string]any          // a changed file's clean path → its content's hash, or "absent" (fileKept)
	renames     map[string]any          // a rename's "<registry>/<id>" → what it changes and its registry id, live (namesLive)
	flows       map[string]any          // a flow step's item index → the fields it leaves out whose stored value it may lose (keepFlowLeftOut)

	calendars       map[string]any // `<entity> "<uid>" "<recurrence_id>"` → the event an update is tiered on, or "unreadable" (calendarLive)
	calendarUpdates []string       // "<entity> <uid>" of each calendar update so far (calendarShortens)

	missed bool // a read a namer without a session could not make (relayTyped); it counted as failed
}

func newRawNamer(s *relaySession, e *tierEngine) *rawNamer {
	return &rawNamer{s: s, e: e, lists: map[string]map[string]string{}}
}

// rawRead sends one read the raw guard allows (names, energy prefs, a
// helper's list item), fresh.
func rawRead(s *relaySession, endpoint string, payload map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err == nil && (checkRawRelayRequest(endpoint, body) != nil || !rawRelayRead(endpoint, body)) {
		err = fmt.Errorf("%s is not a raw read", body)
	}
	if err != nil {
		return nil, err
	}
	return s.sendWithin(endpoint, body, relaySessionRequestTimeout)
}

// read is rawRead on the namer's session. A namer without one (relayTyped's
// first pass) sends nothing and records the miss; the read counts as failed.
func (n *rawNamer) read(endpoint string, payload map[string]any) (json.RawMessage, error) {
	if n.s == nil {
		n.missed = true
		return nil, errors.New("no relay session")
	}
	return rawRead(n.s, endpoint, payload)
}

// names: id → name of one list read; an item's id is the first of idKeys
// it has, its name the first non-empty of nameKeys.
func (n *rawNamer) names(request map[string]any, idKeys, nameKeys []string) map[string]string {
	key, _ := json.Marshal(request)
	if m, ok := n.lists[string(key)]; ok {
		return m
	}
	m := map[string]string{}
	n.lists[string(key)] = m
	data, err := n.read("ws", request)
	var rows []map[string]any
	if err != nil || json.Unmarshal(data, &rows) != nil {
		// A list inside an object: person/list {storage, config},
		// assist_pipeline/pipeline/list {pipelines}, backup/info {backups}.
		var wrapped map[string]json.RawMessage
		if err != nil || json.Unmarshal(data, &wrapped) != nil {
			return m
		}
		for _, list := range wrapped {
			var more []map[string]any
			if json.Unmarshal(list, &more) == nil {
				rows = append(rows, more...)
			}
		}
	}
	for _, row := range rows {
		for _, idKey := range idKeys {
			id, _ := row[idKey].(string)
			if id == "" {
				continue
			}
			for _, nameKey := range nameKeys {
				if name, _ := row[nameKey].(string); name != "" && m[id] == "" {
					m[id] = name
				}
			}
			break
		}
	}
	return m
}

func (n *rawNamer) named(request map[string]any, id any, idKeys, nameKeys []string) string {
	text, _ := id.(string)
	if name := n.names(request, idKeys, nameKeys)[text]; name != "" {
		return sayText(name, true)
	}
	return sayText(text, true)
}

func (n *rawNamer) entity(id any) string {
	text, _ := id.(string)
	if st, err := n.e.state(text); err == nil && st != nil {
		if name := st.str("friendly_name"); sayText(name, false) != "" {
			return sayText(name, true)
		}
	}
	return sayText(text, true)
}

func (n *rawNamer) device(id any) string {
	return n.named(map[string]any{"type": "config/device_registry/list"}, id, []string{"id"}, []string{"name_by_user", "name"})
}

// deviceDelete: a device delete's everyday line, named with what deleting
// it takes along (deviceEntities read it before the plan was sealed), and
// its id as the detail.
func (n *rawNamer) deviceDelete(lang string, id any) everydayLine {
	text, _ := id.(string)
	removes, _ := n.removing[text].(map[string]any)
	devices, _ := removes["devices"].([]string)
	entities, _ := removes["entities"].([]string)
	goal := actionGoal{verb: "device_delete", frame: "device", names: []string{n.device(id)}, args: map[string]string{"entities": confirmT(lang, "unit.entities", "count", len(entities))}}
	if children := len(devices) - 1; children > 0 {
		goal.verb, goal.args["children"] = "device_delete_children", confirmT(lang, "unit.child_devices", "count", children)
	}
	return everydayLine{goal: goal, detail: confirmT(lang, "detail.device", "id", sayDetail(lang, text, detailLimit, true))}
}

// deviceEntities records what deleting the device takes with it: its child
// devices and the entities of their own integration on them (Home Assistant
// keeps another integration's entity, unlinked: not counted, but in the
// basis with the rest, so any entity attached since the preview is drift).
// A registry that can't be read refuses the plan (computeRawPlan), so no
// line counts it.
func (n *rawNamer) deviceEntities(id any) {
	device, _ := id.(string)
	var devices []struct {
		ID               string `json:"id"`
		ConfigEntryID    string `json:"config_entry_id"`
		ConfigSubentryID string `json:"config_subentry_id"`
		ParentDeviceID   string `json:"parent_device_id"`
	}
	var entities []struct {
		EntityID         string `json:"entity_id"`
		DeviceID         string `json:"device_id"`
		ConfigEntryID    string `json:"config_entry_id"`
		ConfigSubentryID string `json:"config_subentry_id"`
	}
	data, err := n.read("ws", map[string]any{"type": "config/device_registry/list"})
	if err == nil {
		err = json.Unmarshal(data, &devices)
	}
	if err == nil {
		data, err = n.read("ws", map[string]any{"type": "config/entity_registry/list"})
	}
	if err == nil {
		err = json.Unmarshal(data, &entities)
	}
	if err == nil && (devices == nil || entities == nil) { // a real empty registry is []
		err = errors.New("a registry came back empty")
	}
	if n.removing == nil {
		n.removing = map[string]any{}
	}
	if err != nil {
		n.removing[device] = "unreadable"
		return
	}
	gone := map[string][2]string{}
	for _, row := range devices {
		if device != "" && (row.ID == device || row.ParentDeviceID == device) {
			gone[row.ID] = [2]string{row.ConfigEntryID, row.ConfigSubentryID}
		}
	}
	var goneEntities, unlinked []string
	for _, row := range entities {
		owner, ok := gone[row.DeviceID]
		switch {
		case !ok:
		case [2]string{row.ConfigEntryID, row.ConfigSubentryID} == owner:
			goneEntities = append(goneEntities, row.EntityID)
		default:
			unlinked = append(unlinked, row.EntityID)
		}
	}
	slices.Sort(goneEntities)
	slices.Sort(unlinked)
	n.removing[device] = map[string]any{"devices": slices.Sorted(maps.Keys(gone)), "entities": goneEntities, "unlinked": unlinked}
}

func (n *rawNamer) area(id any) string {
	return n.named(map[string]any{"type": "config/area_registry/list"}, id, []string{"area_id"}, []string{"name"})
}

func (n *rawNamer) entry(id any) string {
	return n.named(map[string]any{"type": "config_entries/get"}, id, []string{"entry_id"}, []string{"title", "domain"})
}

// calendarEvent names the event a delete removes, read from the calendar's
// window (calendarWindow), and which occurrences.
func (n *rawNamer) calendarEvent(lang string, payload map[string]any) string {
	uid, _ := payload["uid"].(string)
	entity, _ := payload["entity_id"].(string)
	recurrence, _ := payload["recurrence_id"].(string)
	var core struct {
		Body []struct {
			UID     string `json:"uid"`
			Summary string `json:"summary"`
			Start   struct {
				Date     string `json:"date"`
				DateTime string `json:"dateTime"`
			} `json:"start"`
		} `json:"body"`
	}
	name := confirmT(lang, "raw.event.id", "uid", sayText(uid, true)) // never found: its id is all there is
	if !entityIDPattern.MatchString(entity) {
		return name
	}
	if data, err := n.read("core", calendarWindow(entity)); err == nil && json.Unmarshal(data, &core) == nil {
		matches := 0
		for _, event := range core.Body {
			if event.UID != uid || sayText(event.Summary, false) == "" {
				continue
			}
			if matches++; matches == 1 {
				name = confirmT(lang, "raw.event.named", "summary", sayText(event.Summary, true))
				if when := plainDate(lang, firstNonEmpty(event.Start.DateTime, event.Start.Date)); when != "" {
					name = confirmT(lang, "raw.event.dated", "summary", sayText(event.Summary, true), "date", when)
				}
			}
		}
		if matches > 1 && recurrence == "" {
			name = confirmT(lang, "raw.event.repeats", "event", name)
		}
	}
	when := plainDate(lang, recurrence)
	switch future := payload["recurrence_range"] == "THISANDFUTURE"; {
	case recurrence == "":
		return name
	case future && when != "":
		return confirmT(lang, "raw.event.from_date", "event", name, "date", when)
	case future:
		return confirmT(lang, "raw.event.from_one", "event", name)
	case when != "":
		return confirmT(lang, "raw.event.only_date", "event", name, "date", when)
	}
	return confirmT(lang, "raw.event.only_one", "event", name)
}

// plainDate: a calendar date or time as people write it (en "2 November
// 2026, 14:00", de „2. November 2026, 14:00 Uhr“); "" when it can't be read.
func plainDate(lang, text string) string {
	day := func(t time.Time) string {
		return confirmT(lang, "raw.date", "day", t.Day(), "month", sayMonth(lang, t.Month()), "year", t.Format("2006"))
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "20060102T150405Z", "20060102T150405"} {
		if t, err := time.Parse(layout, text); err == nil {
			return confirmT(lang, "raw.date_time", "date", day(t), "time", t.Format("15:04"))
		}
	}
	for _, layout := range []string{"2006-01-02", "20060102"} {
		if t, err := time.Parse(layout, text); err == nil {
			return day(t)
		}
	}
	return ""
}

func sayMonth(lang string, month time.Month) string {
	switch month {
	case time.January:
		return confirmT(lang, "raw.month.january")
	case time.February:
		return confirmT(lang, "raw.month.february")
	case time.March:
		return confirmT(lang, "raw.month.march")
	case time.April:
		return confirmT(lang, "raw.month.april")
	case time.May:
		return confirmT(lang, "raw.month.may")
	case time.June:
		return confirmT(lang, "raw.month.june")
	case time.July:
		return confirmT(lang, "raw.month.july")
	case time.August:
		return confirmT(lang, "raw.month.august")
	case time.September:
		return confirmT(lang, "raw.month.september")
	case time.October:
		return confirmT(lang, "raw.month.october")
	case time.November:
		return confirmT(lang, "raw.month.november")
	}
	return confirmT(lang, "raw.month.december")
}

// scene: a scene config's name, read through its own config.
func (n *rawNamer) scene(id string) string {
	data, err := n.read("core", map[string]any{"method": http.MethodGet, "path": "/api/config/scene/config/" + id})
	var core struct {
		Body struct {
			Name string `json:"name"`
		} `json:"body"`
	}
	if err == nil && json.Unmarshal(data, &core) == nil && sayText(core.Body.Name, false) != "" {
		return sayText(core.Body.Name, true)
	}
	return sayText(id, true)
}

// rawTargetLists: where a target id's name is read.
var rawTargetLists = map[string]struct {
	request    string
	ids, names []string
}{
	"user_id":      {"config/auth/list", []string{"id"}, []string{"name"}},
	"pipeline_id":  {"assist_pipeline/pipeline/list", []string{"id"}, []string{"name"}},
	"backup_id":    {"backup/info", []string{"backup_id"}, []string{"name"}},
	"repository":   {"hacs/repositories/list", []string{"id"}, []string{"full_name", "name"}},
	"resource_id":  {"lovelace/resources", []string{"id"}, []string{"url"}},
	"dashboard_id": {"lovelace/dashboards/list", []string{"id", "url_path"}, []string{"title"}},
}

// targets: the named things a request acts on (never an area it sets),
// as the line's list; listed keeps them for the phone title (rawNames).
func (n *rawNamer) targets(lang string, payload map[string]any) string {
	var names []string
	for _, key := range []string{"entity_id", "entity_ids", "device_id", "statistic_id", "statistic_ids", "pipeline_id", "user_id",
		"backup_id", "repository", "resource_id", "dashboard_id", "url", "path", "name", "summary", "media_content_id"} {
		values, isList := payload[key].([]any)
		if !isList {
			values = []any{payload[key]}
		}
		for _, value := range values {
			text, _ := value.(string)
			switch {
			case text == "":
			case key == "entity_id" || key == "entity_ids":
				names = append(names, n.entity(text))
			case key == "device_id":
				names = append(names, n.device(text))
			case rawTargetLists[key].request != "":
				list := rawTargetLists[key]
				if wsType, _ := payload["type"].(string); key == "repository" && strings.HasPrefix(wsType, "marketplace/") {
					list.request = "marketplace/repositories/list"
				}
				names = append(names, n.named(map[string]any{"type": list.request}, text, list.ids, list.names))
			default:
				names = append(names, sayText(text, true))
			}
		}
	}
	if version, _ := payload["version"].(string); version != "" {
		names = append(names, confirmT(lang, "raw.target.version", "version", sayText(version, true)))
	}
	n.listed = names
	if len(names) == 0 {
		return ""
	}
	return " " + sayAll(lang, names) // a step names all it acts on
}
