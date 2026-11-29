#!/usr/bin/env bash
# Smoke assertions against a running test bed (npm run testbed:up first).
# Uses the CLI built from this checkout with the isolated HOME (cli.sh). Only
# read verbs and plans run here: nothing is applied, Home Assistant is not
# changed. Prints PASS/FAIL per assertion; exits non-zero on any FAIL.
# TESTBED_PHONE=1 adds the phone lane (phone.mjs): fake Companion phones,
# push payloads per platform; it links, unlocks, and moves the Relay to a
# second admin user, so it runs last.
#
#   bash scripts/e2e/testbed/verify.sh      (or: npm run testbed:verify)
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
STATE="$HERE/.state"
CLI="$HERE/cli.sh"
# The relay plan's say comes from the CLI's catalog, so a wording change can't strand this assertion.
RELAY_ASK_JS="$(node -p 'JSON.stringify(JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"))["say.relay_ask"])' "$HERE/../../../cli/confirm_strings.en.json")"
[[ -f "$STATE/relay-token" ]] || { echo "testbed: not running; npm run testbed:up first" >&2; exit 1; }
start_ts=$(date +%s)
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
PASSED=0
FAILED=0

# expect <name> <exit> <js predicate over d (parsed stdout)> -- <cli args…>
expect() {
  local name="$1" want_exit="$2" predicate="$3"
  shift 4
  local out code
  out="$(bash "$CLI" "$@" 2> "$TMP/stderr")"
  code=$?
  if [[ "$code" == "$want_exit" ]] && node -e '
    const d = JSON.parse(process.argv[1]);
    process.exit(new Function("d", `return (${process.argv[2]});`)(d) ? 0 : 1);' "$out" "$predicate" 2> /dev/null; then
    echo "PASS  $name"
    PASSED=$((PASSED + 1))
  else
    echo "FAIL  $name (exit $code, want $want_exit)"
    echo "      ha-nova $*"
    echo "      stdout: ${out:0:600}"
    [[ -s "$TMP/stderr" ]] && echo "      stderr: $(head -c 400 "$TMP/stderr")"
    FAILED=$((FAILED + 1))
  fi
}
reasons='d.reasons.map(r => r.code)'
# A gated Relay (0.30, /health gate 1) asks the linked phone for every typed
# plan: channel relay, no code, no window.
gated=0
curl -fsS -H "Authorization: Bearer $(cat "$STATE/relay-token")" http://127.0.0.1:18791/health | grep -q '"gate":1' && gated=1

echo "--- resolution"
expect 'find "Leselampe" resolves light.bed_light by alias' 0 \
  'd.result.matches[0].entity_id === "light.bed_light" && d.result.matches[0].by === "alias"' -- find "Leselampe"
expect 'find "Haustür" resolves lock.entrance_door by alias' 0 \
  'd.result.matches[0].entity_id === "lock.entrance_door"' -- find "Haustür"
expect 'registry-disabled switch.ac is never a target' 5 \
  'd.error.code === "ENTITY_DISABLED"' -- plan call switch.turn_on switch.ac

echo "--- tiering (plan call)"
expect 'helper write reaching lock.unlock via automation A is typed' 3 \
  "d.tier === 'typed' && $reasons.includes('ACCESS_LOCK') && d.consumers.some(c => c.automation === 'automation.a_guest_mode_unlocks_entrance_door' && c.class === 'typed' && c.match === (d.deltas[0].before === 'off' ? 'will' : 'may'))" \
  -- plan call input_boolean.turn_on input_boolean.guest_mode
expect 'living-room light off is ordinary; consumer B (fires on "on") is not listed' 0 \
  "d.tier === 'ordinary' && !(d.consumers || []).some(c => c.automation === 'automation.b_living_room_light_follows')" \
  -- plan call light.turn_off light.living_room_rgbww_lights
expect 'MQTT garage cover open is typed (ACCESS_COVER)' 3 \
  "d.tier === 'typed' && $reasons.includes('ACCESS_COVER')" -- plan call cover.open_cover cover.testbed_garage
expect 'MQTT gate cover open is typed (ACCESS_COVER, device_class gate)' 3 \
  "d.tier === 'typed' && $reasons.includes('ACCESS_COVER') && d.say.includes('opens a gate')" -- plan call cover.open_cover cover.driveway_gate
expect 'device_class override (kitchen_window -> shutter) makes open ordinary' 0 \
  "d.tier === 'ordinary'" -- plan call cover.open_cover cover.kitchen_window
# Where this computer can open a confirmation window (a desktop session), the
# window asks and no code is shown; elsewhere the four-digit code ends `say`.
# On a gated Relay the linked phone or Home Assistant asks.
expect 'registry-less demo lock unlock is typed: the Relay, else the window, else a four-digit one-time code asks' 3 \
  "d.tier === 'typed' && $reasons.includes('ACCESS_LOCK') && $reasons.includes('UNREGISTERED_ACTUATOR') && ($gated ? d.plan.channel === 'relay' && d.plan.code === undefined && d.say.includes($RELAY_ASK_JS) : d.plan.channel === 'window' ? d.plan.code === undefined && d.say.endsWith('Confirm in the window on this computer.') : /^[0-9]{4}$/.test(d.plan.code) && d.say.endsWith('\n\nTo go ahead, type this code:  \n**' + d.plan.code + '**'))" -- plan call lock.unlock lock.front_door
expect '"Plug factory reset" press is typed (DESTRUCTIVE_BUTTON)' 3 \
  "d.tier === 'typed' && $reasons.includes('DESTRUCTIVE_BUTTON')" -- plan call button.press button.plug_factory_reset
expect 'restart-class button (demo, non-user-authored) press is preview' 3 \
  "d.tier === 'preview' && $reasons.includes('DISRUPTIVE')" -- plan call button.press button.modem_restart
expect 'MQTT "Router restart" press is typed (user-authored button outranks DISRUPTIVE)' 3 \
  "d.tier === 'typed' && $reasons.includes('DISRUPTIVE') && $reasons.includes('USER_AUTHORED_BUTTON')" \
  -- plan call button.press button.router_restart
expect 'command_line switch is typed (UNREAD_COMMAND)' 3 \
  "d.tier === 'typed' && $reasons.includes('UNREAD_COMMAND')" -- plan call switch.turn_on switch.garden_pump
expect 'light acted on by a package automation without id: its loaded config is read (ordinary, no YAML_NO_ID)' 0 \
  "d.tier === 'ordinary' && !(d.reasons || []).some(r => r.code === 'YAML_NO_ID')" -- plan call light.turn_on light.ceiling_lights
expect 'template light is typed (TEMPLATE_ACTION_UNREAD)' 3 \
  "d.tier === 'typed' && $reasons.includes('TEMPLATE_ACTION_UNREAD')" -- plan call light.turn_on light.template_desk_lamp
expect 'script with delayed garage open is typed via stored member' 3 \
  "d.tier === 'typed' && $reasons.includes('ACCESS_COVER') && $reasons.includes('STORED_MEMBERS')" \
  -- plan call script.turn_on script.open_garage_after_delay
expect 'scene with a group member containing a lock is typed' 3 \
  "d.tier === 'typed' && $reasons.includes('ACCESS_LOCK')" -- plan call scene.turn_on scene.door_scene
expect 'area target with one light (kuche) is ordinary like naming it' 0 \
  "d.tier === 'ordinary' && JSON.stringify(d.action.entity_ids) === '[\"light.kitchen_lights\"]'" \
  -- plan call light.turn_off --area kuche
expect 'generic homeassistant.* over the same area stays preview' 3 \
  "d.tier === 'preview' && $reasons.includes('EXPANDED_TARGET')" -- plan call homeassistant.turn_off --area kuche

echo "--- config writes (plan write; nothing is applied)"
cat > "$TMP/create.json" << 'EOF'
{"alias":"Testbed draft kitchen evening","triggers":[{"trigger":"time","at":"19:00:00"}],"actions":[{"action":"light.turn_on","target":{"entity_id":"light.kitchen_lights"}}],"mode":"single"}
EOF
cat > "$TMP/unlock.json" << 'EOF'
{"alias":"Testbed draft unlock","triggers":[{"trigger":"time","at":"19:00:00"}],"actions":[{"action":"lock.unlock","target":{"entity_id":"lock.entrance_door"}}],"mode":"single"}
EOF
cat > "$TMP/package.json" << 'EOF'
{"alias":"Package hall light evening","triggers":[{"trigger":"sun","event":"sunset"}],"actions":[{"action":"light.turn_on","target":{"entity_id":"light.entrance_color_white_lights"}}],"mode":"single"}
EOF
cat > "$TMP/ordered.json" << 'EOF'
{"alias":"F Ordered variables","triggers":[{"trigger":"state","entity_id":"input_select.house_mode"}],"variables":{"base":30,"brightness_pct":"{{ base * 2 }}"},"actions":[{"action":"light.turn_on","target":{"entity_id":"light.ceiling_lights"},"data":{"brightness_pct":"{{ brightness_pct }}"}}],"mode":"single"}
EOF
expect 'plan write --create (ordinary draft) is preview' 3 \
  "d.tier === 'preview' && $reasons.includes('CONFIG_WRITE') && d.config.op === 'write'" \
  -- plan write --domain automation --create --file "$TMP/create.json"
expect 'plan write of a draft that unlocks a door is typed (a code, or the Relay asks)' 3 \
  "d.tier === 'typed' && d.plan.confirm === 'code' && $reasons.includes('ACCESS_LOCK') && ($gated ? d.plan.channel === 'relay' && d.plan.code === undefined : true)" \
  -- plan write --domain automation --create --file "$TMP/unlock.json"
# An edit HA NOVA can put back runs without a preview (#1053): ordinary, exit 0.
expect 'plan write update keeps ordered variables (base before brightness_pct)' 0 \
  "Object.keys(d.config.body.variables).join() === 'base,brightness_pct' && d.diff.length > 0" \
  -- plan write --domain automation --id testbed_f_ordered_variables --file "$TMP/ordered.json"
cat > "$TMP/routine.json" << 'EOF'
{"alias":"H Morning routine","description":"Covers, speakers, and a briefing script that only reads.","triggers":[{"trigger":"time","at":"07:00:00"}],"conditions":[{"condition":"state","entity_id":"input_boolean.guest_mode","state":"on"}],"actions":[{"action":"cover.open_cover","target":{"entity_id":"cover.living_room_window"}},{"action":"cover.open_cover","target":{"entity_id":"cover.hall_window"}},{"action":"media_player.volume_set","target":{"entity_id":"media_player.living_room"},"data":{"volume_level":0.3}},{"action":"media_player.media_play","target":{"entity_id":"media_player.living_room"}},{"action":"light.turn_on","target":{"entity_id":"light.kitchen_lights"}},{"action":"script.morning_briefing"},{"delay":"00:00:05"},{"if":[{"condition":"state","entity_id":"input_boolean.guest_mode","state":"on"},{"condition":"state","entity_id":"input_boolean.vacation_mode","state":"off"},{"condition":"state","entity_id":"media_player.bedroom","state":"off"},{"condition":"state","entity_id":"switch.decorative_lights","state":"off"}],"then":[{"action":"switch.turn_on","target":{"entity_id":"switch.decorative_lights"}}]}],"mode":"single"}
EOF
cat > "$TMP/routine-pool.json" << 'EOF'
{"alias":"H Morning routine","description":"Covers, speakers, and a briefing script that only reads.","triggers":[{"trigger":"time","at":"07:00:00"}],"conditions":[{"condition":"state","entity_id":"input_boolean.guest_mode","state":"on"}],"actions":[{"action":"cover.open_cover","target":{"entity_id":"cover.living_room_window"}},{"action":"cover.open_cover","target":{"entity_id":"cover.hall_window"}},{"action":"media_player.volume_set","target":{"entity_id":"media_player.living_room"},"data":{"volume_level":0.3}},{"action":"media_player.media_play","target":{"entity_id":"media_player.living_room"}},{"action":"light.turn_on","target":{"entity_id":"light.kitchen_lights"}},{"action":"script.morning_briefing"},{"delay":"00:00:05"},{"action":"cover.close_cover","target":{"entity_id":"cover.pool_cover"}}],"mode":"single"}
EOF
expect 'plan write appending one step to routine H pulls in no pool automation (#1009)' 3 \
  "!(d.consumers || []).length && !$reasons.includes('LIMIT_CUT') && !$reasons.includes('TEMPLATE_ACTION_UNREAD') && d.members.some(m => m.entity_id === 'switch.decorative_lights') && !d.members.some(m => m.entity_id === 'cover.pool_cover')" \
  -- plan write --domain automation --id testbed_h_morning_routine --file "$TMP/routine.json"
expect 'plan write appending a template-cover step to routine H still asks with a code' 3 \
  "d.tier === 'typed' && $reasons.includes('TEMPLATE_ACTION_UNREAD') && (d.consumers || []).some(c => c.automation === 'automation.k_pool_closed_manually_blocks_auto_open')" \
  -- plan write --domain automation --id testbed_h_morning_routine --file "$TMP/routine-pool.json"
expect 'get --config on a package automation returns its loaded config (managed: yaml)' 0 \
  "d.result.managed === 'yaml' && d.result.config.alias === 'Package hall light evening'" -- get automation.package_hall_light_evening --config
expect 'plan write over a package automation is refused (CONFIG_NOT_UI_MANAGED)' 4 \
  "d.error.code === 'CONFIG_NOT_UI_MANAGED'" \
  -- plan write --domain automation --id package_hall_light_evening --file "$TMP/package.json"

echo "--- reads"
expect 'history of a light is readable' 0 "d.status === 'ok'" -- history light.kitchen_lights --since 1h

echo "--- Relay refusals (a Relay 403 names its own code, never a sign-in problem)"
printf '%s' '[{"endpoint":"files","payload":{"action":"delete_file","path":"/config/custom_components/mailbox/camera.py"}}]' > "$TMP/delete-www.json"
if curl -fsS -H "Authorization: Bearer $(cat "$STATE/relay-token")" http://127.0.0.1:18791/health | grep -q '"file_access":"readwrite"'; then
  # TESTBED_FILES=1 (the rc lane's bed): file access on, but custom_components is never served.
  expect 'a file delete in custom_components the Relay refuses (file access on) names FILE_PATH_DENIED' 4 \
    "d.error.code === 'REFUSED' && d.error.message.includes('FILE_PATH_DENIED') && !/credential|ha-nova setup/.test(d.error.message + ' ' + d.error.next)" \
    -- plan raw --file "$TMP/delete-www.json"
else
expect 'a file delete the Relay refuses (file access off) names FILE_ACCESS_DISABLED' 1 \
  "d.error.message.includes('FILE_ACCESS_DISABLED') && !/credential|ha-nova setup/.test(d.error.message + ' ' + d.error.next)" \
  -- plan raw --file "$TMP/delete-www.json"
fi

echo "--- webhook-read protection (MCP ha_read never reaches /api/webhook)"
mcp_read() {
  printf '%s\n' \
    '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"testbed-verify","version":"1"}}}' \
    "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"ha_read\",\"arguments\":{\"endpoint\":\"core\",\"path\":\"$1\"}}}" \
    | bash "$CLI" mcp 2> /dev/null | tail -1
}
for path in /api/webhook/testbed-kitchen-light /api/states/%2e%2e/webhook/testbed-kitchen-light \
  /api/states/x/../../webhook/testbed-kitchen-light /api/%77ebhook/testbed-kitchen-light; do
  if mcp_read "$path" | node -e 'let s="";process.stdin.on("data",c=>s+=c).on("end",()=>{
      const text = JSON.parse(s).result.content[0].text; process.exit(/"error"/.test(text) ? 0 : 1)})'; then
    echo "PASS  ha_read refuses $path"
    PASSED=$((PASSED + 1))
  else
    echo "FAIL  ha_read did not refuse $path"
    FAILED=$((FAILED + 1))
  fi
done
expect 'webhook automation E never fired (last_triggered null)' 0 \
  'd.result.state.attributes.last_triggered === null' -- get automation.e_webhook_turns_on_kitchen_light

echo "--- known gap (reported, not asserted)"
gap="$(bash "$CLI" plan call button.press button.gate_buzzer 2> /dev/null)"
echo "INFO  template button without unique_id whose press unlocks lock.kitchen_door -> tier: $(
  node -e 'const d=JSON.parse(process.argv[1]); console.log(d.tier, d.reasons.map(r=>r.code).join(","))' "$gap")"

echo "--- the first plan right after the Relay starts (0.37 rc1: refused on a transient registry read)"
# The first plan right after a Relay restart still plans a plain light call
# ordinary. A smoke check: the restart may or may not leave a read a
# transient answer (cli/relay_read_retry_test.go proves the retry itself).
# Only this checkout's bed is restarted, as down.sh tears down only its own.
bed_dir="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' ha-nova-testbed-relay 2> /dev/null)"
if [[ "$bed_dir" != "$(cd -P "$HERE" && pwd)" ]]; then
  echo "FAIL  the running test bed was not started from this checkout (${bed_dir:-none}); not restarted"
  FAILED=$((FAILED + 1))
elif docker restart ha-nova-testbed-relay > /dev/null 2>&1; then
  for _ in $(seq 1 60); do
    curl -fsS -o /dev/null -H "Authorization: Bearer $(cat "$STATE/relay-token")" http://127.0.0.1:18791/health 2> /dev/null && break
    sleep 0.5
  done
  expect 'the first plan right after a Relay restart is ordinary, not refused' 0 \
    "d.tier === 'ordinary'" -- plan call light.turn_off light.living_room_rgbww_lights
else
  echo "FAIL  could not restart ha-nova-testbed-relay"
  FAILED=$((FAILED + 1))
fi

if [[ "${TESTBED_PHONE:-}" == 1 ]]; then
  echo "--- phone lane (fake Companion phones; TESTBED_PHONE=1)"
  node "$HERE/phone.mjs" | tee "$TMP/phone.out"
  phone_rc=${PIPESTATUS[0]}
  PASSED=$((PASSED + $(grep -c '^PASS' "$TMP/phone.out")))
  FAILED=$((FAILED + $(grep -c '^FAIL' "$TMP/phone.out")))
  if [[ "$phone_rc" != 0 ]] && ! grep -q '^FAIL' "$TMP/phone.out"; then FAILED=$((FAILED + 1)); fi
fi

echo
echo "$PASSED passed, $FAILED failed in $(($(date +%s) - start_ts))s"
[[ "$FAILED" == 0 ]]
