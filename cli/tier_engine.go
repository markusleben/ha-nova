package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Deterministic tiering (typed-verbs spec §2.2, indirect-actuation.md).
// Every read failure, unread user-authored item, or limit cut inside the
// traversal is typed (I4); the engine never defaults down.

type tierReason struct {
	Code     string `json:"code"`
	EntityID string `json:"entity_id,omitempty"`
	Via      string `json:"via,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Skill    string `json:"skill,omitempty"`
}

type tierMember struct {
	EntityID string         `json:"entity_id,omitempty"`
	Action   string         `json:"action"`
	Via      string         `json:"via"`
	Class    string         `json:"class"`
	data     map[string]any // what the member sets (verification probes)
}

type tierConsumer struct {
	Automation string `json:"automation"`
	Match      string `json:"match"`
	Class      string `json:"class"`
}

type tierCoverage struct {
	Complete bool     `json:"complete"`
	Notes    []string `json:"notes,omitempty"`
	// Skipped: what an area, device, or group target reached but left out,
	// each under its note code (detail: hidden, entity_category, other_area).
	Skipped []tierReason `json:"skipped,omitempty"`
}

type entityState struct {
	State      string         `json:"state"`
	Attributes map[string]any `json:"attributes"`
	raw        json.RawMessage
}

func (st *entityState) attr(key string) any {
	if st == nil {
		return nil
	}
	return st.Attributes[key]
}

func (st *entityState) str(key string) string  { s, _ := st.attr(key).(string); return s }
func (st *entityState) num(key string) float64 { n, _ := st.attr(key).(float64); return n }

// registryEntry is one compact registry row: platform, device, the entity's
// own area, and whether it is hidden or has an entity category.
type registryEntry struct {
	pl, di, ai          string
	lb                  []string
	hidden, categorized bool
}

type tierEngine struct {
	s            *relaySession
	reg          map[string]registryEntry
	states       map[string]*entityState // nil value: entity absent (HTTP 404)
	configs      map[string]map[string]any
	basis        map[string]string    // config key → sha256 of the normalized config
	census       map[string][2]string // automation → its basis key and digest, read by the listener scan (enters basis only once used)
	level        tierLevel
	scopes       []*tierLevel
	reasons      []tierReason
	seen         map[string]bool
	levels       map[string]tierLevel // reason key → the highest level it was raised at (decisive)
	members      []tierMember
	consumers    []tierConsumer
	notes        []string
	skipped      []tierReason
	complete     bool
	visited      map[string]bool
	done         map[string]tierLevel // finished visit/consumer → the class it reached
	acted        []string
	nodes        int
	reads        int // consumer config reads
	events       map[string]int
	listeners    *listenerTable
	full         []fullRegistryRow
	regFailed    bool                           // the compact registry could not be read
	regErr       error                          // why (readCause names it in a refusal)
	devices      *deviceGraph                   // device registry links; nil until read
	places       map[string]map[string]placeRow // "device"/"area" registry by id; a nil map: unreadable (tier_places.go)
	groups       []string                       // expanded direct group targets: consumer-scanned, never frozen
	fullRead     bool
	routes       map[string][]string    // extra ways an entity is reached: "" direct, else a deduplicated visit's via
	firedOn      map[string][]fired     // consumer automation → each scanned entity its triggers matched, with that verdict
	runs         map[string][]string    // automation → the vias that run it explicitly (automation.trigger)
	gated        []string               // via prefixes that run only after a condition, wait, or stop step
	draft        bool                   // a config draft: it runs later, so plan-time state proves nothing
	services     map[string]serviceSpec // /api/services by "domain.service"; nil when unreadable
	servicesRead bool
	servicesErr  error           // why the list could not be read (SERVICE_LIST_UNREAD's detail)
	ownApp       *tierReason     // the first step that would stop the App HA NOVA runs in (latchOwnApp)
	ahead        map[string]bool // what readAhead warmed: entities, and "consumer " + automation
	aheadActed   int             // entities readAhead warmed (≤ tierMaxActed)
	aheadConfigs int             // consumer configs readAhead warmed (≤ tierMaxConsumers)
	lost         []string        // "entity|via|what" of each read the budget cut, but the listener scan's config reads (sealPlan)
	reloading    bool            // configReloadTier walks a reload's configs: a reload inside them is a cycle, typed
	calls        callSet         // the service calls the cascade makes (tier_callset.go)
	callAdded    map[int]bool    // call_service listeners already consumers, by their place in the listener table
	helperCause  tierReason      // why a thermostat or hygrostat left calls unknown (helperUnbounded)
	loudWhy      string          // the check the last quiet call failed, "" when it passed (tier_helper_options.go)
	manifests    map[string]bool // integration → built in; nil until read
	markTyped    bool            // a raw item is typed only by its skill's mark, which the Relay neither sees nor needs (gateChannel)
	censusMoot   bool            // a call's own target is typed: the listener census can only raise it (callTargetTyped)
	bounding     bool            // this check settles bounded targets (settleBounds); off: an unresolved target stays a gap
	bounds       []tierReason    // unresolved targets rated by every candidate instead (boundCandidates)
	late         bool            // a step may run after the plan's own call: a delay, a wait, a reload, a for: trigger, a timer
	joined       []string        // the join events joinListeners classified, rechecked before sealing
	closing      bool            // closeListeners ran: its census is rechecked before sealing

	stateList func() (map[string]json.RawMessage, error) // a config check's states, one read for all (useStateList); nil: one read each
	warming   sync.WaitGroup                             // warm reads still running (tier_warm.go)
}

func newTierEngine(s *relaySession) *tierEngine {
	s.readUntilDeadline()
	return &tierEngine{s: s, reg: map[string]registryEntry{}, places: map[string]map[string]placeRow{}, states: map[string]*entityState{}, configs: map[string]map[string]any{},
		basis: map[string]string{}, census: map[string][2]string{}, seen: map[string]bool{}, visited: map[string]bool{}, done: map[string]tierLevel{}, complete: true,
		routes: map[string][]string{}, firedOn: map[string][]fired{}, runs: map[string][]string{}, ahead: map[string]bool{}}
}

// raise records a reason and lifts the run (and every open consumer scope).
func (e *tierEngine) raise(level tierLevel, r tierReason) {
	if level > e.level {
		e.level = level
	}
	for _, scope := range e.scopes {
		if level > *scope {
			*scope = level
		}
	}
	if r.Code == "" {
		return
	}
	key := r.key()
	if e.levels == nil {
		e.levels = map[string]tierLevel{}
	}
	if !e.seen[key] {
		e.seen[key] = true
		e.reasons = append(e.reasons, r)
		e.levels[key] = level
	}
	e.levels[key] = max(e.levels[key], level)
}

func (r tierReason) key() string { return r.Code + "|" + r.EntityID + "|" + r.Via + "|" + r.Detail }

// decisive: the reasons raised at the run's level or above, the ones that
// set its tier (shortReasons lists them first).
func (e *tierEngine) decisive() map[string]bool {
	out := map[string]bool{}
	for _, r := range e.reasons {
		if e.levels[r.key()] >= e.level {
			out[r.key()] = true
		}
	}
	return out
}

// lift carries an already-classified subtree's class into the run and every
// open scope, without repeating its reasons.
func (e *tierEngine) lift(level tierLevel) { e.raise(level, tierReason{}) }

// prefetchStates warms the session memo with independent state reads; the
// session caps them at 8 in flight, and the sequential pass then reads the
// memo in a fixed order (results and errors alike), so output stays stable;
// a warm read that got no answer leaves none: the pass reads it again.
func (e *tierEngine) prefetchStates(ids []string) {
	var reads []func()
	for _, id := range ids {
		if _, known := e.states[id]; !known && entityIDPattern.MatchString(id) {
			reads = append(reads, func() { e.warmState(id) })
		}
	}
	if len(reads) > relaySessionMaxConcurrent && e.stateList == nil { // more than one round of single reads: from now on one read serves every state
		e.useStateList()
	}
	if e.stateList != nil && len(reads) > 0 {
		reads = []func(){func() { e.warmState("") }} // one list serves them all, sent once
	}
	prefetch(reads)
}

func prefetch(reads []func()) {
	var wg sync.WaitGroup
	for _, read := range reads {
		wg.Add(1)
		go func() { defer wg.Done(); read() }()
	}
	wg.Wait()
}

func (e *tierEngine) note(code string) {
	if !slices.Contains(e.notes, code) {
		e.notes = append(e.notes, code)
	}
}

// gap is an unresolved item: typed and coverage incomplete (I4).
func (e *tierEngine) gap(code, entityID, via, detail string) {
	e.complete = false
	e.raise(tierTyped, tierReason{Code: code, EntityID: entityID, Via: via, Detail: detail})
}

// loadRegistry reads the compact registry; on failure every entity reads
// as unregistered (never ordinary) and the run is typed.
func (e *tierEngine) loadRegistry() {
	var compact struct {
		Entities []struct {
			EI, PL, DI, AI string
			LB             []string
			HB, EC         any // present only when set
		} `json:"entities"`
	}
	if err := e.s.wsDecode(map[string]any{"type": "config/entity_registry/list_for_display"}, &compact, "the compact entity registry"); err != nil {
		e.readFailed("", "", "registry")
		e.regFailed, e.regErr = true, err
		return
	}
	for _, row := range compact.Entities {
		e.reg[row.EI] = registryEntry{pl: row.PL, di: row.DI, ai: row.AI, lb: row.LB, hidden: row.HB != nil && row.HB != false, categorized: row.EC != nil}
		if row.PL == "template" {
			e.note(noteTemplates)
		}
	}
}

func (e *tierEngine) state(id string) (*entityState, error) {
	if st, ok := e.states[id]; ok {
		return st, nil
	}
	if !entityIDPattern.MatchString(id) {
		return nil, fmt.Errorf("%q is not a literal entity_id", id)
	}
	body, present, err := e.rawState(id)
	if err != nil {
		return nil, err
	}
	var st *entityState
	if present {
		st = &entityState{raw: body}
		if err := json.Unmarshal(body, st); err != nil {
			return nil, fmt.Errorf("cannot parse the state of %s: %w", id, err)
		}
	}
	e.states[id] = st
	return st, nil
}

// cut enforces the node and depth budgets; a cut is never a clean result.
func (e *tierEngine) cut(depth int, id, via string) bool {
	e.nodes++
	switch {
	case depth > tierMaxDepth:
		e.gap(reasonLimitCut, id, via, fmt.Sprintf("deeper than %d", tierMaxDepth))
	case e.nodes > tierMaxNodes:
		e.gap(reasonLimitCut, "", "", fmt.Sprintf("more than %d nodes", tierMaxNodes))
	default:
		return false
	}
	return true
}

// visit classifies one acted entity under one service and data, then
// follows whatever that call forwards to. depth 0 is a direct (frozen) target.
func (e *tierEngine) visit(id, service string, data map[string]any, depth int, via string) {
	payload, _ := json.Marshal(data)
	key := id + " " + service + " " + string(payload)
	if storedVolumeStep(service, depth) || depth > 0 && service == "todo.remove_item" { // never the direct call's class: the level, or the list, has moved by then
		key += " stored"
	}
	if domain, _ := splitID(id); domain == "automation" && isRun(domain, service) {
		e.runs[id] = append(e.runs[id], via)
	}
	if depth == 0 || e.visited[key] {
		e.routes[id] = append(e.routes[id], via)
	}
	if e.visited[key] { // repeat or cycle: classified (or flagged) already
		if level, finished := e.done[key]; finished {
			e.lift(level)
		}
		return
	}
	e.visited[key] = true
	e.called(service)
	backing := e.calledOn(id)
	e.switchOff(id, service, via) // before the cut: the registry alone tells the App's switch
	if e.cut(depth, id, via) {
		return
	}
	class := tierOrdinary
	e.scopes = append(e.scopes, &class)
	e.classify(id, service, data, depth, via)
	for _, other := range backing { // a switch_as_x entity switches its switch: its platform, and what watches it, run too
		e.calledOn(other)
		e.scanConsumers(other, depth+1, stateDelta{})
	}
	e.scopes = e.scopes[:len(e.scopes)-1]
	e.done[key] = class
}

func (e *tierEngine) classify(id, service string, data map[string]any, depth int, via string) {
	st, err := e.state(id)
	if err != nil {
		e.readFailed(id, via, "state")
		return
	}
	domain, _ := splitID(id)
	eff := effectiveService(service, domain)
	level, code := classifyOnEntity(id, eff, data, st)
	if code == reasonOwnedMember && eff == "todo.remove_item" && depth == 0 && e.shoppingItemsListed(id, data) {
		level, code = tierOrdinary, ""
	}
	e.raise(level, tierReason{Code: code, EntityID: id, Via: via})
	entry, registered := e.reg[id]
	switch pl := entry.pl; {
	case !registered && st != nil:
		// Platform unknown (YAML without unique_id): never ordinary; typed
		// for an actuator (spec §2.2 step 1) — a YAML group too: without a
		// platform an entity_id list proves nothing (a template can expose
		// one); its members are still expanded and classified below.
		switch {
		case unregisteredActuatorDomains[domain]: // a YAML template/command_line/rest/mqtt entity: its action is whatever its author wired, unread
			level = tierTyped
			e.gap(reasonUnregisteredActuator, id, via, unregisteredActuatorDetail)
		default:
			level, e.complete = max(level, tierPreview), false
			e.raise(tierPreview, tierReason{Code: reasonNoRegistryRow, EntityID: id, Via: via})
		}
	case pl == "template":
		level = tierTyped
		e.gap(reasonTemplateAction, id, via, "")
	case userCommandPlatforms[pl]: // its command or request lives in configuration.yaml
		level = tierTyped
		e.gap(reasonUnreadCommand, id, via, pl)
	case eff == "button.press" && (pl == "esphome" || pl == "mqtt"):
		level = tierTyped
		e.gap(reasonUserButton, id, via, pl)
	case eff == "update.install" && (pl == "hacs" || pl == "marketplace"):
		level = tierTyped
		e.raise(tierTyped, tierReason{Code: reasonHACSInstall, EntityID: id, Via: via})
	}
	switch serviceDomain, _ := splitID(eff); {
	case !coreDomains[serviceDomain]:
		level = max(level, e.deviceAccess(id, via, eff))
	case eff != "homeassistant.update_entity" && !accessCapable(id, st.str("device_class")):
		level = max(level, e.accessSibling(id, via, eff, data))
	}
	level = e.ownedChecks(id, eff, via, depth, level, st)
	if domain == "switch" && entry.pl != "switch_as_x" {
		level = max(level, e.switchAsX(id, via))
	}
	if depth > 0 {
		e.members = append(e.members, tierMember{EntityID: id, Action: eff, Via: via, Class: level.String(), data: data})
	}
	switch leaves := groupMembers(domain, st); {
	case isRun(domain, service):
		e.expandRun(id, domain, depth)
	case leaves != nil:
		e.prefetchStates(leaves)
		for _, leaf := range leaves {
			e.visit(leaf, service, data, depth+1, id)
		}
	}
	if domain == "timer" {
		e.late = true // what its finish starts runs later
		e.checkEvents("timer.", id)
	}
	if readOnlyResponseServices[eff] { // a read changes no state: nothing reacts to it (issue #1009)
		return
	}
	d := plannedDelta(id, eff, data, st)
	if e.draft {
		d.from = ""
	}
	e.scanConsumers(id, depth, d)
}

// notGroupDomains carry an attributes.entity_id list that is not group
// membership (a scene's targets).
var notGroupDomains = map[string]bool{"scene": true, "script": true, "automation": true}

// groupMembers returns attributes.entity_id of a group-like entity, or nil.
func groupMembers(domain string, st *entityState) []string {
	if notGroupDomains[domain] {
		return nil
	}
	list, isList := st.attr("entity_id").([]any)
	if !isList {
		return nil
	}
	members := []string{}
	for _, m := range list {
		if id, isString := m.(string); isString {
			members = append(members, id)
		}
	}
	return members
}

func (e *tierEngine) expandRun(id, domain string, depth int) {
	if depth == 0 {
		e.raise(tierPreview, tierReason{Code: reasonStoredMembers, EntityID: id})
	}
	switch domain { // a run also fires its own event; its listeners run too
	case "script":
		e.checkEvents("script_started", id)
	case "automation":
		e.checkEvents("automation_triggered", id)
	}
	cfg, ok := e.runConfig(id, domain, "")
	if !ok {
		return
	}
	switch domain {
	case "scene":
		e.sceneMembers(cfg["entities"], id, depth+1)
	case "script":
		e.walk(cfg["sequence"], id+"/sequence", depth+1)
	default:
		e.walk(automationActions(cfg), id+"/actions", depth+1)
	}
}

func automationActions(cfg map[string]any) any {
	if actions, ok := cfg["actions"]; ok {
		return actions
	}
	return cfg["action"]
}

// runConfig reads a config, expanding use_blueprint: an automation's as
// Home Assistant loaded it (what runs; its stored-config view answers one
// read at a time, #1025), a script's or scene's stored one by its real
// config id (never the slug). Every miss is a named gap, except an
// integration scene, whose platform bounds what it can reach (indirect-actuation.md
// → When you cannot see the members).
func (e *tierEngine) runConfig(id, domain, via string) (map[string]any, bool) {
	if cfg, ok := e.configs[id]; ok {
		if d, read := e.census[id]; read {
			if !e.s.decide("census "+d[0], e.s.ctx.Err() == nil) { // the budget ran out: whether the scan reached it first is timing
				e.readFailed(id, via, "config")
				return nil, false
			}
			e.basis[d[0]] = d[1]
		}
		return cfg, cfg != nil
	}
	e.configs[id] = nil
	st, err := e.state(id)
	if err != nil || st == nil {
		e.readFailed(id, via, "state")
		return nil, false
	}
	var notFound *verbFailure
	configID, err := st.str("id"), error(&verbFailure{code: "CONFIG_NOT_FOUND"})
	var raw json.RawMessage
	if domain != "automation" {
		configID, err = resolveConfigID(e.s, id, domain, st.raw)
	}
	if err == nil {
		raw, err = readStoredConfig(e.s, domain, configID)
	}
	if errors.As(err, &notFound) { // an automation, or a YAML/package item: read what Home Assistant loaded
		loaded, ok, loadErr := loadedConfig(e.s, id, domain)
		if loadErr != nil {
			e.readFailed(id, via, "config")
			return nil, false
		}
		if ok {
			key := loadedConfigKey(id)
			if domain == "automation" && configID != "" { // its config id names it: a batch's own verified write still matches (excusedByBatch, batchOrder)
				key = configID
			}
			return e.parseConfig(id, domain, key, loaded, via)
		}
	}
	switch pl := e.reg[id].pl; {
	case err == nil:
	case domain == "scene" && pl != "" && pl != "homeassistant" && errors.As(err, &notFound):
		e.integrationScene(id, pl)
		return nil, false
	case errors.As(err, &notFound) && configID == "":
		e.gap(reasonYAMLNoID, id, via, "")
		return nil, false
	case errors.As(err, &notFound):
		e.gap(reasonUnreadConfig, id, via, configID)
		return nil, false
	default:
		e.readFailed(id, via, "config")
		return nil, false
	}
	return e.parseConfig(id, domain, configID, raw, via)
}

// loadedConfig reads the config Home Assistant has loaded for an automation
// or script by entity_id (WS automation/config, script/config): from
// memory, blueprint substituted, and the only view of a YAML or package
// item. Safe to call concurrently (session reads only).
func loadedConfig(s *relaySession, entityID, domain string) (json.RawMessage, bool, error) {
	if domain != "automation" && domain != "script" {
		return nil, false, nil
	}
	var loaded struct {
		Config json.RawMessage `json:"config"`
	}
	err := s.wsDecode(loadedConfigRequest(entityID, domain), &loaded, "the loaded config of "+entityID)
	switch trimmed := strings.TrimSpace(string(loaded.Config)); {
	case isUpstreamNotFound(err):
		return nil, false, nil
	case err != nil: // permission, transport, decode: a failed read, never "missing"
		return nil, false, err
	case json.Unmarshal(loaded.Config, &map[string]json.RawMessage{}) != nil || trimmed == "null" || trimmed == "{}": // no config Home Assistant runs: unread, never "nothing in it" (MAR-272)
		return nil, false, fmt.Errorf("Home Assistant answered no loaded config for %s", entityID)
	}
	return loaded.Config, true, nil
}

// loadedConfigRequest: the WS read of the config Home Assistant runs for an
// automation or script (one memo key for loadedConfig and readBatched).
func loadedConfigRequest(entityID, domain string) map[string]any {
	return map[string]any{"type": domain + "/config", "entity_id": entityID}
}

// loadedConfigKey names a loaded config without a config id in the plan
// basis; it never collides with a config id.
func loadedConfigKey(entityID string) string { return "loaded:" + entityID }

// withInstanceKeys: a blueprint automation or script as Home Assistant
// runs it (blueprint async_substitute): the substituted blueprint, then
// every key of the instance itself over it (its alias, or its own actions).
// An automation's trigger, condition, and action count under the plural on
// both sides, as its _backward_compat_schema renames them, so one key holds
// what runs. blueprint/substitute is asked with the inputs only.
func withInstanceKeys(domain string, substituted, instance map[string]any) map[string]any {
	canonical := func(m map[string]any, key string) string {
		if _, both := m[key+"s"]; domain == "automation" && !both && (key == "trigger" || key == "condition" || key == "action") {
			return key + "s"
		}
		return key
	}
	merged := map[string]any{}
	for key, value := range substituted {
		merged[canonical(substituted, key)] = value
	}
	for key, value := range instance {
		if key != "use_blueprint" {
			merged[canonical(instance, key)] = value
		}
	}
	return merged
}

// parseConfig decodes a config, substitutes use_blueprint, and records the
// normalized digest in the plan basis.
func (e *tierEngine) parseConfig(id, domain, configID string, raw json.RawMessage, via string) (map[string]any, bool) {
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil || len(cfg) == 0 { // null or {} runs nothing Home Assistant loaded: unread, never "no triggers" (MAR-272)
		e.gap(reasonScanFailed, id, via, "config is not a JSON object")
		return nil, false
	}
	if bp, isBlueprint := cfg["use_blueprint"].(map[string]any); isBlueprint {
		var sub struct {
			Config map[string]any `json:"substituted_config"`
		}
		data, err := e.s.ws(blueprintRequest(domain, bp))
		switch {
		case err != nil && readFailed(err): // no answer in time (the budget): a failed read, never a missing blueprint
			e.readFailed(id, via, "blueprint")
			return nil, false
		case err != nil || json.Unmarshal(data, &sub) != nil || len(sub.Config) == 0:
			e.gap(reasonBlueprint, id, via, fmt.Sprint(bp["path"]))
			return nil, false
		}
		cfg = withInstanceKeys(domain, sub.Config, cfg)
	}
	normalized, _ := json.Marshal(normalizeConfig(cfg))
	sum := sha256.Sum256(normalized)
	if via == viaListenerScan { // how far that scan of every automation got must never make a plan stale
		e.census[id] = [2]string{domain + ":" + configID, hex.EncodeToString(sum[:])}
	} else {
		e.basis[domain+":"+configID] = hex.EncodeToString(sum[:])
	}
	e.configs[id] = cfg
	return cfg, true
}
