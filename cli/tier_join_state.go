package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// What a joining device can add or change (joinListeners): an entity id no
// state holds, a group that lists one at any depth, and a template entity
// whose template names one, picks entities at runtime, or can't be read.
// Triggers and waits on these count as consumers, so an automation behind
// them that reaches a typed action makes the call typed.

// joinState is read from the census's state list.
type joinState struct {
	present, changes map[string]bool
	deps             map[string][]string // a group's members, a template entity's ids
	changed          map[string]string   // automation and script ids: last_changed at the census (recheckJoin)
}

func (j joinState) joins(id string) bool { return id == "" || !j.present[id] || j.changes[id] }

func newJoinState(body json.RawMessage) joinState {
	var states []struct {
		EntityID    string `json:"entity_id"`
		LastChanged string `json:"last_changed"`
		Attributes  struct {
			EntityID any `json:"entity_id"`
		} `json:"attributes"`
	}
	_ = json.Unmarshal(body, &states) // censusRows read the same list
	j := joinState{present: map[string]bool{}, changes: map[string]bool{}, deps: map[string][]string{}, changed: map[string]string{}}
	for _, st := range states {
		j.present[st.EntityID] = true
		if domain, _ := splitID(st.EntityID); domain == "automation" || domain == "script" {
			j.changed[st.EntityID] = st.LastChanged
		}
		for _, member := range stringList(st.Attributes.EntityID) {
			j.deps[st.EntityID] = append(j.deps[st.EntityID], strings.ToLower(member))
		}
	}
	j.settle()
	return j
}

// settle marks every entity whose dependencies a join reaches.
func (j joinState) settle() {
	for grew := true; grew; {
		grew = false
		for id, deps := range j.deps {
			if !j.changes[id] && slices.ContainsFunc(deps, j.joins) {
				j.changes[id], grew = true, true
			}
		}
	}
}

// dynamicTemplate: a template that picks entities at runtime: a whole
// domain, a list filter, an area, device, label, or integration's
// entities, or a state read whose id is no literal.
var dynamicTemplate = regexp.MustCompile(`states\s*[|\[]|states\.[a-z_]+\s*([^.a-z_\s]|$)|expand\(|_entities\(|\|\s*(states|is_state|is_state_attr|state_attr|has_value|expand)\b|['"](states|is_state|is_state_attr|state_attr|has_value)['"]|\{%-?\s*(from|import|include)\b`)

// stateCall: a state read; literalArg: its argument when that is exactly
// one quoted entity id.
var (
	stateCall  = regexp.MustCompile(`\b(states|is_state|state_attr|is_state_attr|has_value|state_translated)\(\s*`)
	literalArg = regexp.MustCompile(`^(?:'([^'"]*)'|"([^'"]*)")\s*[,)]`)
)

// literalReads: every state read in text names one literal entity id; a
// computed one ('binary_sensor.' ~ name) may read any entity.
func literalReads(text string) bool {
	for _, at := range stateCall.FindAllStringIndex(text, -1) {
		m := literalArg.FindStringSubmatch(text[at[1]:])
		if m == nil || !entityIDPattern.MatchString(m[1]+m[2]) {
			return false
		}
	}
	return true
}

// notEntity: a dotted token that is a template variable, not an entity id.
func notEntity(token string) bool {
	domain, _ := splitID(token)
	return slices.Contains([]string{"this", "trigger", "value", "wait", "repeat", "context", "variables"}, domain)
}

// templateRefs: the entity ids a template's text names, and whether it
// picks entities at runtime.
func templateRefs(text string) ([]string, bool) {
	text = strings.ToLower(text)
	ids := slices.DeleteFunc(entityToken.FindAllString(strings.ReplaceAll(text, "states.", ""), -1), notEntity)
	slices.Sort(ids)
	return slices.Compact(ids), dynamicTemplate.MatchString(text) || !literalReads(text)
}

// derivedSources: helpers whose state follows other entities they don't
// list in their state; one a trigger reaches counts as changed by a join.
var derivedSources = map[string]bool{"bayesian": true, "derivative": true, "filter": true, "history_stats": true, "integration": true, "min_max": true, "statistics": true, "threshold": true, "trend": true, "universal": true, "utility_meter": true, "mold_indicator": true, "compensation": true}

// templateChanges reads the templates of the template entities ids reach
// through groups and other templates: a UI helper's options (an options
// flow started and aborted), else the YAML Home Assistant runs. One whose
// template can't be read, or picks entities at runtime, is changed by a
// join; so is one that names an id a join can add or change.
func (e *tierEngine) templateChanges(j joinState, ids []string) {
	var sources map[string]struct {
		Domain string `json:"domain"`
	}
	rows, regErr := e.fullRegistry()
	if err := e.s.wsDecode(map[string]any{"type": "entity/source"}, &sources, "the entity sources"); err != nil || regErr != nil || len(sources) == 0 {
		for _, id := range ids {
			j.changes[id] = j.present[id] // which are templates is unknown
		}
		return
	}
	rowOf := map[string]fullRegistryRow{}
	for _, row := range rows {
		rowOf[row.EntityID] = row
	}
	var proj *yamlProjection
	read := func(id string) ([]string, bool) {
		row, entry := rowOf[id], rowOf[id].ConfigEntryID
		if entry != "" {
			if e.reads++; e.reads > tierMaxConsumers {
				return nil, false
			}
			var texts []string
			data, err := e.s.read(helperOptionsEndpoint, map[string]any{"entry_id": entry})
			if err != nil || json.Unmarshal(data, &texts) != nil {
				return nil, false
			}
			refs, dynamic := templateRefs(strings.Join(texts, "\n"))
			return refs, !dynamic
		}
		if proj == nil {
			proj = &yamlProjection{}
			if data, err := e.s.read(yamlHelpersEndpoint, map[string]any{}); err != nil || json.Unmarshal(data, proj) != nil {
				proj.Failure = yamlUnread
			}
		}
		domain, _ := splitID(id)
		t, found := proj.Templates[domain+":"+string(row.UniqueID)]
		return t.IDs, proj.Failure == "" && row.UniqueID != "" && found && t.Count == 1 && !t.Dynamic
	}
	seen := map[string]bool{}
	for len(ids) > 0 {
		id := ids[0]
		if ids = ids[1:]; seen[id] || j.joins(id) {
			continue
		}
		seen[id] = true
		switch source := sources[id].Domain; {
		case source == "template":
			refs, ok := read(id)
			j.changes[id] = !ok
			j.deps[id] = append(j.deps[id], refs...)
		case derivedSources[source]: // its inputs aren't read here
			j.changes[id] = true
		}
		ids = append(ids, j.deps[id]...)
	}
	j.settle()
}
