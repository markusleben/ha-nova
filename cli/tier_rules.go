package main

import (
	"strings"
	"unicode"
)

// Static classification tables of the tier engine (typed-verbs spec §2.2
// step 2). Each row mirrors a prose rule; the prose stays authoritative for
// the routes that do not use the CLI.

type tierLevel int

const (
	tierOrdinary tierLevel = iota
	tierPreview
	tierTyped
	tierRefused
)

func (l tierLevel) String() string {
	return [...]string{"ordinary", "preview", "typed", "refused"}[l]
}

// Reason codes and coverage notes. Every value is pinned to
// indirect-actuation.md or the typed-verbs spec by
// TestTierReasonCodesAreDocumented; the engine emits only these constants.
const (
	reasonAccessLock           = "ACCESS_LOCK"
	reasonAccessAlarm          = "ACCESS_ALARM"
	reasonAccessCover          = "ACCESS_COVER"
	reasonCoverClassUnknown    = "COVER_CLASS_UNKNOWN"
	reasonDisruptive           = "DISRUPTIVE"
	reasonDestructiveButton    = "DESTRUCTIVE_BUTTON"
	reasonDeviceRemoval        = "DEVICE_REMOVAL"
	reasonOwnedService         = "OWNED_SERVICE"
	reasonOwnedMember          = "OWNED_MEMBER"
	reasonOwnedTypedMember     = "OWNED_TYPED_MEMBER"
	reasonHassio               = "HASSIO_NOT_SUPPORTED"
	reasonSelector             = "UNSUPPORTED_SELECTOR"
	reasonCodeRequired         = "CODE_REQUIRED"
	reasonFeature              = "UNSUPPORTED_FEATURE"
	reasonExpanded             = "EXPANDED_TARGET"
	reasonBatch                = "EXPLICIT_BATCH"
	reasonStoredMembers        = "STORED_MEMBERS"
	reasonNoRegistryRow        = "NO_REGISTRY_ROW"
	reasonTemplateAction       = "TEMPLATE_ACTION_UNREAD"
	reasonUserButton           = "USER_AUTHORED_BUTTON"
	reasonUnregisteredActuator = "UNREGISTERED_ACTUATOR"
	reasonUnreadCommand        = "UNREAD_COMMAND"
	reasonTemplatedAction      = "TEMPLATED_ACTION"
	reasonUnresolvedTarget     = "UNRESOLVED_TARGET"
	reasonStoredSelector       = "STORED_SELECTOR"
	reasonBlueprint            = "BLUEPRINT_UNRESOLVED"
	reasonConfirmWatch         = "CONFIRMATION_WATCH" // a draft that could read a phone confirmation's buttons
	reasonYAMLNoID             = "YAML_NO_ID"
	reasonUnreadConfig         = "UNREAD_CONFIG"
	reasonSceneAccess          = "INTEGRATION_SCENE_ACCESS"
	reasonSceneUnread          = "INTEGRATION_SCENE_UNREAD"
	reasonReload               = "RELOAD_UNENUMERATED"
	reasonListener             = "UNENUMERABLE_LISTENER"
	reasonDeviceAccess         = "DEVICE_ACCESS"
	reasonDeviceAccessSibling  = "DEVICE_ACCESS_SIBLING"
	reasonSwitchAsX            = "SWITCH_AS_X_ACCESS"
	reasonResponseOnly         = "RESPONSE_ONLY_SERVICE"
	reasonTargetRequired       = "TARGET_REQUIRED"
	reasonServiceNotFound      = "SERVICE_NOT_FOUND"
	reasonServiceListUnread    = "SERVICE_LIST_UNREAD"
	reasonConfigWrite          = "CONFIG_WRITE"
	reasonConfigRevert         = "CONFIG_REVERT"
	reasonConfigRestore        = "CONFIG_RESTORE"
	reasonConfigDelete         = "CONFIG_DELETE"
	reasonAreaAssign           = "AREA_ASSIGN"
	reasonManager              = "CONSUMER_MANAGER_PRESENT"
	reasonScanFailed           = "SCAN_FAILED"
	reasonLimitCut             = "LIMIT_CUT"
	reasonIntegrationSvc       = "INTEGRATION_SERVICE"
	reasonZigbeeJoin           = "ZIGBEE_JOIN"
	reasonUserService          = "USER_AUTHORED_SERVICE"
	reasonHelperCalls          = "HELPER_CALLS_UNREAD"
	noteTemplates              = "TEMPLATES_NOT_CHECKABLE"
	noteNoManager              = "NO_LOCAL_CONSUMER_MANAGER" // informational: none installed locally
	noteSkippedTargets         = "EXPANDED_TARGET_WITHOUT_STATE"
	noteFilteredTargets        = "EXPANDED_TARGET_FILTERED"
	noteUnexplainedListener    = "UNEXPLAINED_LISTENER" // a logbook-listened event has a listener no automation explains
)

// Engine limits (spec §2.2 "Caching and limits"); any cut is LIMIT_CUT.
const (
	tierMaxActed       = 64
	tierMaxNodes       = 200
	tierMaxDepth       = 8
	tierMaxConsumers   = 100
	tierMaxAutomations = 2000
	tierMaxExplicit    = 10
)

// ponytail: baseline not yet measured on a live Home Assistant (spec PR2 E2E
// is the blocking check). 0 fails closed: any call_service listener forces the
// full scan, and a core listener nobody can enumerate reads as typed.
const callServiceListenerBaseline = 0

// Owning-skill deferrals (service-call/SKILL.md → Owning-Skill Deferrals).
var ownedServices = map[string]string{
	"mqtt.publish": "ha-nova:mqtt", "logger.set_level": "ha-nova:diagnose",
	"update.install": "ha-nova:updates", "update.skip": "ha-nova:updates", "update.clear_skipped": "ha-nova:updates",
	"recorder.purge": "ha-nova:maintenance", "recorder.purge_entities": "ha-nova:maintenance",
	"todo.add_item": "ha-nova:todo", "todo.update_item": "ha-nova:todo", "todo.remove_item": "ha-nova:todo", "todo.remove_completed_items": "ha-nova:todo",
	"backup.create": "ha-nova:backup", "backup.create_automatic": "ha-nova:backup",
	"conversation.process": "ha-nova:assist",
}

var ownedDomains = map[string]string{
	"camera": "ha-nova:camera", "media_player": "ha-nova:media", "tts": "ha-nova:media",
	"notify": "ha-nova:notify", "persistent_notification": "ha-nova:notify", "calendar": "ha-nova:calendar",
}

// Read-only response services: call adds --response for them implicitly and
// tiers them like any call (a matching call_service listener raises them).
var readOnlyResponseServices = map[string]bool{"calendar.get_events": true, "todo.get_items": true, "weather.get_forecasts": true}

func ownerSkill(service string) string {
	if readOnlyResponseServices[service] {
		return ""
	}
	if owner := ownedServices[service]; owner != "" {
		return owner
	}
	domain, _ := splitID(service)
	return ownedDomains[domain]
}

// serviceCallHassio: the only App/host-control services `ha-nova call` runs
// (with --skill ha-nova:service-call); every other hassio.* stays refused.
var serviceCallHassio = map[string]bool{
	"addon_start": true, "addon_stop": true, "addon_restart": true,
	"host_reboot": true, "host_shutdown": true,
}

// hassioOwner names where a hassio.* call goes; `ha-nova call` runs only the
// serviceCallHassio five (with --skill ha-nova:service-call).
func hassioOwner(name string) string {
	switch name {
	case "restore_full", "restore_partial":
		return "ha-nova:backup"
	case "addon_update":
		return "ha-nova:updates"
	case "addon_start", "addon_stop", "addon_restart", "host_reboot", "host_shutdown":
		return "ha-nova:service-call"
	}
	return "ha-nova:fallback"
}

// Integration services that remove, exclude, or unpair a device or node
// (a HomeKit reset removes the accessory from Apple Home first): a delete, typed like every other one (raw */remove, plan delete). Z-Wave and
// Matter removals are WS commands the raw allowlist refuses; Zigbee2MQTT's
// is an mqtt.publish.
var deviceRemovalServices = map[string]bool{
	"zha.remove": true, "xiaomi_aqara.remove_device": true, "guardian.unpair_sensor": true, "homekit.unpair": true,
	"homekit.reset_accessory": true, "insteon.delete_all_link": true, "deconz.remove_orphaned_entries": true, "unifi.remove_clients": true,
}

var disruptiveServices = map[string]bool{
	"siren.turn_on": true, "siren.toggle": true,
	"alarm_control_panel.alarm_trigger": true,
}

// Implementations live in files the engine cannot read (rules 2 and 3).
var unreadCommandDomains = map[string]bool{
	"python_script": true, "shell_command": true, "rest_command": true, "pyscript": true, "netdaemon": true,
}

// Platforms whose entity behaviour is a user-written command or request.
var userCommandPlatforms = map[string]bool{"command_line": true, "rest": true, "telnet": true, "tcp": true, "serial": true}

// Event types an open logbook stream also listens to: an unexplained
// surplus there is a listener that doesn't act, a note (maintainer decision
// A, 2026-11-18, docs/work/2026-11-18-0.33-spec.md §1.2).
var frontendListenedEvents = map[string]bool{"call_service": true, "automation_triggered": true, "script_started": true}

// Home Assistant's own entity and core service domains. A service of any
// other domain belongs to an integration: on an access entity it is typed,
// targetless it is at least preview (its effect set is not enumerable).
var coreDomains = map[string]bool{}

func init() {
	for _, d := range strings.Fields(`alarm_control_panel automation backup binary_sensor button calendar camera
		climate conversation counter cover date datetime device_tracker event fan group homeassistant humidifier
		image input_boolean input_button input_datetime input_number input_select input_text lawn_mower light lock
		logbook logger media_player notify number persistent_notification person recorder remote scene schedule
		script select sensor siren switch system_log text time timer todo tts update vacuum valve water_heater
		weather zone`) {
		coreDomains[d] = true
	}
}

// Alarm feature bits. This is the rule's source since the service-call skill
// moved to `ha-nova call` (formerly its Alarm Panels And Locks section).
var alarmFeatureBits = map[string]int{
	"alarm_arm_home": 1, "alarm_arm_away": 2, "alarm_arm_night": 4, "alarm_trigger": 8,
	"alarm_arm_custom_bypass": 16, "alarm_arm_vacation": 32,
}

// Cover feature bits a service needs, all of them, as Home Assistant
// registers it (cover/__init__.py: toggle needs OPEN|CLOSE). Only what can
// open is refused: close and stop never are, and an unread or zero mask
// keeps the tier (spec 2026-11-06 item 3).
var coverFeatureBits = map[string]int{
	"open_cover": 1, "set_cover_position": 4, "toggle": 1 | 2,
	"open_cover_tilt": 16, "set_cover_tilt_position": 128, "toggle_cover_tilt": 16 | 32,
}

// Actuator domains YAML platforms (template, command_line, rest, mqtt) can
// define without a unique_id: with no registry row the platform — and so
// what acting on it runs — cannot be read.
var unregisteredActuatorDomains = map[string]bool{
	"button": true, "switch": true, "light": true, "fan": true, "cover": true, "lock": true, "select": true,
	"number": true, "vacuum": true, "valve": true, "siren": true, "alarm_control_panel": true, "humidifier": true,
	"climate": true, "water_heater": true, "lawn_mower": true, "text": true, "media_player": true,
	"update": true, // a template update's install: runs any script
}

const unregisteredActuatorDetail = "defined in YAML without a unique_id, so what it runs can't be read; adding a unique_id helps for MQTT/KNX-style entities — template and command-line ones still need the code"

// Cover classes known NOT to grant access; every other class — garage,
// gate, door, a custom one, or none — is access-capable (fail closed, Q3).
var nonAccessCoverClasses = map[string]bool{
	"awning": true, "blind": true, "curtain": true, "damper": true, "shade": true, "shutter": true, "window": true,
}

// accessCapable: a lock, an alarm panel, or a cover that is (or may be) an
// access cover.
func accessCapable(entityID, deviceClass string) bool {
	domain, _ := splitID(entityID)
	return domain == "lock" || domain == "alarm_control_panel" || (domain == "cover" && !nonAccessCoverClasses[deviceClass])
}

// accessReason names why an access-capable entity is typed.
func accessReason(entityID, deviceClass string) string {
	switch domain, _ := splitID(entityID); {
	case domain == "lock":
		return reasonAccessLock
	case domain == "alarm_control_panel":
		return reasonAccessAlarm
	case deviceClass == "":
		return reasonCoverClassUnknown
	}
	return reasonAccessCover
}

// Consumer managers detected per run: config-entry domains and App slugs.
var managerEntryDomains = map[string]bool{"nodered": true, "pyscript": true}
var managerAppSlugs = []string{"nodered", "appdaemon"}

// classifyAction is the direct-action table for one effective service on
// one entity state (nil = unknown target, which fails closed for covers).
func classifyAction(service string, data map[string]any, st *entityState) (tierLevel, string) {
	domain, name := splitID(service)
	switch {
	case service == "lock.unlock" || service == "lock.open":
		return tierTyped, reasonAccessLock
	case service == "alarm_control_panel.alarm_disarm":
		return tierTyped, reasonAccessAlarm
	case domain == "cover" && coverCanOpen(name, data):
		if dc := st.str("device_class"); !nonAccessCoverClasses[dc] {
			return tierTyped, accessReason("cover.x", dc)
		}
	case service == "homeassistant.restart" || service == "homeassistant.stop": // reloads every config file, or takes HA down with no way back from here
		return tierTyped, reasonReload
	case disruptiveServices[service]:
		return tierPreview, reasonDisruptive
	case unreadCommandDomains[domain]:
		return tierTyped, reasonUnreadCommand
	case name == "reload" || (domain == "homeassistant" && strings.HasPrefix(name, "reload_")):
		return tierTyped, reasonReload // no reload is provably side-effect-free in v1
	case domain == "esphome":
		return tierTyped, reasonUserService
	case deviceRemovalServices[service]:
		return tierTyped, reasonDeviceRemoval
	case service == "mqtt.publish" || service == "conversation.process" || service == "recorder.purge" || service == "recorder.purge_entities" || domain == "hassio": // each moves a device or irreversibly deletes
		return tierTyped, reasonOwnedTypedMember
	case ownerSkill(service) != "" && !ownedOrdinary(service, data, st):
		return tierPreview, reasonOwnedMember
	}
	return tierOrdinary, ""
}

// Button presses by what they do. Destructive words (a factory reset wipes
// the device's configuration) need a typed code; disruptive ones interrupt
// like homeassistant.restart (preview). Words match whole tokens of the
// entity_id and friendly name, so "preset" never reads as "reset".
// ponytail: name heuristic; an unnamed restart button with no device_class
// stays ordinary — add integration-specific translation_keys if one surfaces.
var (
	destructiveButtonWords = []string{"factory", "wipe", "erase", "unpair"}
	disruptiveButtonWords  = []string{"restart", "reboot", "shutdown", "poweroff", "reset"}
	disruptiveButtonPairs  = [][2]string{{"shut", "down"}, {"power", "off"}}
)

// buttonPressTier returns the tier a press demands beyond ordinary, if any.
func buttonPressTier(entityID string, st *entityState) (tierLevel, string, bool) {
	tokens := strings.FieldsFunc(strings.ToLower(entityID+" "+st.str("friendly_name")), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	has := func(word string) bool {
		for _, token := range tokens {
			if token == word {
				return true
			}
		}
		return false
	}
	for _, word := range destructiveButtonWords {
		if has(word) {
			return tierTyped, reasonDestructiveButton, true
		}
	}
	if dc := st.str("device_class"); dc == "restart" || dc == "update" {
		return tierPreview, reasonDisruptive, true
	}
	for _, word := range disruptiveButtonWords {
		if has(word) {
			return tierPreview, reasonDisruptive, true
		}
	}
	for i := 0; i+1 < len(tokens); i++ {
		for _, pair := range disruptiveButtonPairs {
			if tokens[i] == pair[0] && tokens[i+1] == pair[1] {
				return tierPreview, reasonDisruptive, true
			}
		}
	}
	return 0, "", false
}

// classifyOnEntity inverts the table for access-capable targets (classify
// by target domain first): only calls that provably grant nothing stay
// below typed — every other service, integration services included, is typed.
func classifyOnEntity(entityID, service string, data map[string]any, st *entityState) (tierLevel, string) {
	dc := st.str("device_class")
	if service == "button.press" {
		if level, reason, ok := buttonPressTier(entityID, st); ok {
			return level, reason
		}
	}
	if !accessCapable(entityID, dc) {
		return classifyAction(service, data, st)
	}
	domain, name := splitID(service)
	if service == "lock.lock" || service == "cover.close_cover" || service == "homeassistant.update_entity" ||
		service == "alarm_control_panel.alarm_trigger" || (domain == "alarm_control_panel" && strings.HasPrefix(name, "alarm_arm_")) {
		return classifyAction(service, data, st)
	}
	return tierTyped, accessReason(entityID, dc)
}

// classifyTargetless: a call without entities; an integration's own service
// cannot be enumerated, so it never stays ordinary.
func classifyTargetless(service string, data map[string]any) (tierLevel, string) {
	level, code := classifyAction(service, data, nil)
	if domain, _ := splitID(service); level == tierOrdinary && !coreDomains[domain] {
		return tierPreview, reasonIntegrationSvc
	}
	return level, code
}

// coverCanOpen: open_cover, toggle, and set_cover_position above 0 — a
// missing or templated position fails closed (indirect-actuation.md).
func coverCanOpen(name string, data map[string]any) bool {
	switch name {
	case "open_cover", "toggle":
		return true
	case "set_cover_position":
		pos, isNumber := data["position"].(float64)
		return !isNumber || pos > 0
	}
	return false
}

// directRefusal: code-bearing locks and alarms hand off to the HA UI;
// unsupported feature bits are refused (service-call/SKILL.md), before any
// ask: a code for what the device can't do is wasted (HANO-18).
func directRefusal(service string, st *entityState) string {
	domain, name := splitID(service)
	features := int(st.num("supported_features"))
	switch domain {
	case "lock":
		if st.str("code_format") != "" {
			return reasonCodeRequired
		}
		if name == "open" && features&1 == 0 {
			return reasonFeature
		}
	case "alarm_control_panel":
		if bit := alarmFeatureBits[name]; bit != 0 && features&bit == 0 {
			return reasonFeature
		}
		armCode := strings.HasPrefix(name, "alarm_arm_") && st.attr("code_arm_required") == true
		if armCode || ((name == "alarm_disarm" || name == "alarm_trigger") && st.str("code_format") != "") {
			return reasonCodeRequired
		}
	case "cover":
		if bits := coverFeatureBits[name]; bits != 0 && features != 0 && features&bits != bits {
			return reasonFeature
		}
	}
	return ""
}

// effectiveService maps the generic homeassistant.turn_on|turn_off|toggle
// onto the entity's own domain; covers take open_cover/close_cover.
func effectiveService(service, entityDomain string) string {
	domain, name := splitID(service)
	if domain != "homeassistant" || entityDomain == "" || (name != "turn_on" && name != "turn_off" && name != "toggle") {
		return service
	}
	if entityDomain == "cover" {
		switch name {
		case "turn_on":
			name = "open_cover"
		case "turn_off":
			name = "close_cover"
		}
	}
	return entityDomain + "." + name
}

// isRun reports whether the call STARTS stored members of the target.
func isRun(entityDomain, service string) bool {
	domain, name := splitID(service)
	switch entityDomain {
	case "scene":
		return (domain == "scene" && name == "turn_on") || (domain == "homeassistant" && (name == "turn_on" || name == "toggle"))
	case "script":
		return (domain == "script" || domain == "homeassistant") && (name == "turn_on" || name == "toggle")
	case "automation":
		return service == "automation.trigger"
	}
	return false
}

var scriptEntityServices = map[string]bool{"turn_on": true, "turn_off": true, "toggle": true, "reload": true}

// sceneMemberService turns a stored scene state into the equivalent service,
// so the target STATE decides (unlocked/open/disarmed grant access).
//
// The returned data carries the stored attributes (current_position as the
// service field position) and the stored state under sceneStateKey, so
// verification can probe exactly what the scene promised.
func sceneMemberService(entityID string, value any) (string, map[string]any) {
	domain, _ := splitID(entityID)
	raw, data := value, map[string]any{}
	if m, isMap := value.(map[string]any); isMap {
		raw = m["state"]
		for key, v := range m {
			switch key {
			case "state":
			case "current_position":
				data["position"] = v
			default:
				data[key] = v
			}
		}
	}
	state, _ := raw.(string)
	if on, isBool := raw.(bool); isBool { // an unquoted YAML on/off, as Home Assistant reads it (_convert_states)
		state = map[bool]string{true: "on", false: "off"}[on]
	}
	if state != "" {
		data[sceneStateKey] = state
	}
	switch domain {
	case "lock":
		if state == "locked" || state == "locking" {
			return "lock.lock", data
		}
		return "lock.unlock", data
	case "alarm_control_panel":
		switch {
		case state == "disarmed":
			return "alarm_control_panel.alarm_disarm", data
		case state == "triggered":
			return "alarm_control_panel.alarm_trigger", data
		case strings.HasPrefix(state, "armed_"):
			return "alarm_control_panel.alarm_arm_" + strings.TrimPrefix(state, "armed_"), data
		}
		return "alarm_control_panel.alarm_disarm", data // unknown target state fails closed
	case "cover":
		if pos, present := data["position"]; state == "closed" && (!present || pos == float64(0)) { // Home Assistant coerces "50" to 50
			return "cover.close_cover", data
		}
		return "cover.set_cover_position", data
	}
	if state == "off" {
		return domain + ".turn_off", data
	}
	return domain + ".turn_on", data
}

// deviceActionService maps a device-form step (domain + type) to its service.
func deviceActionService(domain, actionType string) string {
	switch {
	case domain == "cover" && actionType == "open":
		return "cover.open_cover"
	case domain == "cover" && actionType == "close":
		return "cover.close_cover"
	case domain == "cover" && actionType == "set_position":
		return "cover.set_cover_position"
	case domain == "alarm_control_panel":
		return domain + ".alarm_" + actionType
	}
	return domain + "." + actionType
}

// sceneStateKey carries a scene member's stored state through the member
// data; it is never sent (scene members are never payloads).
const sceneStateKey = "__scene_state"

func splitID(id string) (string, string) {
	domain, rest, _ := strings.Cut(id, ".")
	return domain, rest
}

func isTemplated(s string) bool {
	return strings.Contains(s, "{{") || strings.Contains(s, "{%") || strings.Contains(s, "{#")
}
