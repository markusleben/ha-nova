# Add and remove Zigbee, Z-Wave, and Matter devices from chat (#972)

Status: active

Date: 2026-11-30. Issue #972. Parent: `2026-11-30-capability-roadmap-spec.md` (phases 1 and 2). Builds on `2026-11-30-adopt-device-with-name-spec.md` (name in one step) and `2026-11-30-ids-from-device-name-spec.md` (ids that follow the name). KISS and safety review: gpt-6.2-sol (high); its findings are folded in. Owner: skills (`integration-setup` → Add a Device, a new reference `integration-setup/pairing.md`, `organize` for removal, `fallback` and `mqtt` texts), the tier rules (`cli/tier_rules.go`, `cli/plan_raw_tier.go`), the raw allowlist (`cli/relay_raw_allow.go`), confirmation lines (`cli/confirm_strings.*.json`), secret handling (`cli/relay_raw_redact.go`, `cli/plan_store.go`). Relay source: nothing. App: its gate learns the stricter call rules and the new WS types (one App bump in each train that lands a phase, see below).

## Problem

"Add my new bulb" is the moment a non-technical household needs help most: which menu, which button on the device, how long to wait, why nothing happens. Today HA NOVA reads the radio networks (`zha/devices`, `zwave_js/network_status`, `matter/node_diagnostics`, Zigbee2MQTT bridge topics) and then sends the user to Settings > Connectivity, on purpose since #986.

What Home Assistant offers (read on `dev`, 2026-11-30), and which route each takes here:

| Stack | Write | Shape | Route here |
|---|---|---|---|
| ZHA | open for joining | service `zha.permit` `{duration: 0–254, ieee?}` (a plain call; the WS `zha/devices/permit` is a subscription and stays unused) | `ha_call` / `ha-nova call` |
| ZHA | one device by install code | `zha.permit` with `source_ieee` + `install_code`, or `qr_code` | the same, the code a secret |
| Zigbee2MQTT | open, close | `mqtt.publish` to `zigbee2mqtt/bridge/request/permit_join` with `{"time": 0–254}` | `ha_call` (the `mqtt` skill owns `mqtt.publish`) |
| Zigbee2MQTT | remove | `mqtt.publish` to `…/bridge/request/device/remove` | `ha_call` |
| Matter | add one device already on the network | WS `matter/commission` `{code, network_only}` | `ha_plan` kind raw |
| Z-Wave JS | add one device by SmartStart | WS `zwave_js/parse_qr_code_string` then `zwave_js/provision_smart_start_node` `{entry_id, qr_provisioning_information}` | `ha_plan` kind raw |
| Z-Wave JS | remove one failed device | WS `zwave_js/remove_failed_node` | `ha_plan` kind raw |
| ZHA, Matter | remove | the device delete (`config/device_registry/remove`) | as today (typed) |

Facts that shape the design:

- The coordinator closes a Zigbee window on its own when `duration` / `time` runs out; nothing on HA NOVA's side has to stay alive. The CLI always sends an explicit whole number (`zha.permit` defaults to 60 when `duration` is missing).
- A raw plan sends one WS message and never a `collect_events` envelope (`cli/plan_raw.go`), and the subscription commands (`zwave_js/add_node`, `zwave_js/remove_node`) report the device that joined or left only as events on that subscription. So classic Z-Wave inclusion and controller-wide exclusion don't fit the existing contract (see Stays out). SmartStart provisioning is a plain request: the entry stays on the controller until the device joins or is unprovisioned; it is not a timed window.
- `matter/commission` forwards `network_only` as given; the default is `true`, but HA NOVA must enforce it, not rely on it. A brand-new Matter device that needs Bluetooth goes through the Home Assistant phone app.
- All of these are admin commands. Below "Manage everything" a chat-app person never reaches them (`cli/mcp_serve_levels.go`), unchanged.
- Today `ha-nova call zha.permit` already plans as a preview (`classifyTargetless`: an integration's own service never stays ordinary), and `mqtt.publish` is typed (`tier_rules.go`). `zha.remove` planned as a preview too, although it deletes a device; release/0.38 raises it and its sibling removals to typed.

## What the user can ask

- "Add my new Zigbee bulb" / "pair the motion sensor I just bought" / "add the Matter plug, the code is 3497-011-2332" / "add this Z-Wave switch, here is the QR text".
- "Add the bulb and call it Flur Licht, in the hallway."
- "Is the network still open?" / "Close it."
- "Remove the old door sensor" / "remove the dead Z-Wave switch".
- "Why won't my sensor pair?"

## Beginner flow (Zigbee)

1. **Which network.** The agent reads which stacks exist: a loaded `zha`, `zwave_js`, or `matter` entry, or retained `zigbee2mqtt/bridge/info`. One fitting stack: go on. Several: ask in the user's words ("Is it Zigbee, Z-Wave, or Matter? It says on the box or in the manual"), never guess. None: say which integration the device needs and offer `integration-setup`.
2. **Ready first.** "Unpack it and put it close to the hub, within a few metres. Tell me when you're ready." The window opens only after that, so its time goes to pairing, not to the manual.
3. **Baseline.** Right before opening, one read of the device registry rows of that stack's config entry (Zigbee2MQTT: its MQTT devices). The watch compares against it.
4. **One preview.** "I'll open your Zigbee network for 2 minutes so the bulb can join. It closes on its own by 14:32." One yes (tier per D1). "Through the kitchen plug" adds `ieee` / `device`; the existing confirmation line names the router.
5. **Pairing mode.** "Now put the bulb in pairing mode. For most bulbs: switch it off and on five times. Sensors usually have a small button to hold for 5 seconds." The agent names the device's own steps when it knows the model, otherwise the common ones and "the manual calls it pairing or reset".
6. **Watch.** Every 10–15 s, a read of the same registry rows (`ha_read` with a jq filter), compared with the baseline. The agent speaks at most every 30 s ("Still waiting, 1:20 left"). A new row is reported when it is the only new one ("Found a new bulb. Setting it up…"); two or more new rows are listed and the user picks. An empty or failed read proves nothing: the agent never says "joined" or "closed" from it.
7. **Close early.** When the number of devices the user wanted has joined, the agent closes the window (`duration: 0`, `time: 0`). An outcome-unknown open or close is never retried or extended; the agent reads and says "it closes by itself by 14:32 at the latest".
8. **Name and room.** A name and room the user already gave are used without asking again. One `config/device_registry/update` with `name_by_user` and `area_id`, at the tier the CLI decides: calm when `calmNames` allows it, otherwise its own preview; a place carry that reaches an access consumer stays typed. Then the ids offer, once.
9. **Nothing joined.** After the closing time the agent says so and offers the usual causes in order (too far, not in pairing mode, still paired elsewhere: reset it, battery) and one more try. A second failure names Settings > Connectivity, as today.

**Matter:** steps 1, 3, 4, 6, and 8, with a code instead of a window. "Open the app that already controls the device, choose to share it or turn on pairing mode, and tell me the code it shows." A device that needs Bluetooth: "This one needs the Home Assistant phone app once, close to the device: Settings > Devices > Add device. I'll name it afterwards."

**Z-Wave SmartStart:** the user scans the QR code on the device or box with the phone camera and pastes the text. One preview. The CLI parses and provisions in one plan item; the agent sees neither the parsed object nor the DSK. "Now power the device on; it joins by itself within a few minutes." Steps 6 and 8 follow; a pending entry the user no longer wants is unprovisioned without a question.

## Writes and their confirmation

| Write | Tier |
|---|---|
| Open a Zigbee network: `zha.permit` with an explicit `duration` 1–254 and nothing but `ieee` | **D1** (recommended: preview; that is what the engine plans today) |
| Zigbee2MQTT `permit_join` with `{"time": 1–254}` (optional `device`) | **D5** (recommended: the D1 tier under the strict shape below; otherwise typed as today) |
| Close: `zha.permit` with exactly `{duration: 0}`; Zigbee2MQTT `{"time": 0}` under the strict shape | ordinary (it only stops joining); typed only when a consumer of what the close changes or publishes reaches a typed action, inspected as a light change is (What a join can trigger, decision A) |
| Add one known device: ZHA install code or QR, Matter `commission` (network only), Z-Wave SmartStart provisioning | preview: it admits exactly the one device the user holds the code for |
| Unprovision a pending SmartStart entry | ordinary |
| Name and room after the join | as the adoption spec (calm or preview; typed where the place carry reaches an access consumer) |
| Remove: the device delete, Zigbee2MQTT `device/remove`, `zwave_js/remove_failed_node` (one named failed device), and `zha.remove` | **typed**; a device with or under a lock, alarm panel, or access cover refused by the same live guard as the device delete; an unreadable target sends nothing |

Rules the CLI and the gate enforce, not the skill:

- **What a join can trigger.** Opening and a join fire events (`device_registry_updated`, `zha_event`, the Zigbee2MQTT bridge topics), and a device that joins can take an id automations name, bring an unavailable entity back, or feed a template. No census of triggers bounds all of that, so every automation (enabled or running) and every script in the home counts as a consumer, whatever its trigger: one whose actions reach a typed action (an unlock, an opening, a disarm) makes opening typed, and a census that can't be read, or runs over the read budget, makes it typed (Captain's decision A, 2026-12-02, after the 0.39 landing review found the per-trigger check leaking). Homes without such an automation or script keep the preview. Closing (`duration: 0`, `time: 0`) only takes a risk away: it is ordinary, and typed only when what the close itself sets off reaches a typed action, checked as precisely as a light change: the consumers of the Zigbee2MQTT bridge's permit-join entities as `search/related` lists them (the same scan an entity change gets), and automations or scripts with an MQTT trigger, also in a wait, that can match a topic the close publishes (`bridge/request/permit_join`, `bridge/response/permit_join`, `bridge/info`, `bridge/logging`), and automations or scripts with a wait that names a permit-join entity (a run waiting for the window to close). A `state_changed` or every-event trigger that names no permit-join entity, a template trigger, and a wait on a computed id count as they count for a light change; a watchdog on `bridge/state` doesn't count. A catch-all listener does receive the permit-join switch's change; like for any entity change, the check doesn't inspect it (2026-12-06, after a real home's close was typed through such listeners while a light change there was ordinary). A running script the census can't read, or a change to automations or scripts before the plan is sealed, makes the close typed. Known limit: an MQTT entity of the user's own on a bridge topic is seen only through the permit-join entities. A ZHA close changes no entity and publishes nothing. So "close it" doesn't ask in a home whose unlock automations a close doesn't set off, and doesn't drift on the open window's own state (Captain's decision A, 2026-12-03, after a typed close failed with `PLAN_DRIFT` at a real home). A newly joined lock or garage door is operated only through typed asks, also through a switch on the same device, exactly as one added in the Home Assistant UI.
- **Zigbee2MQTT strict shape (D5 A).** The literal topic `zigbee2mqtt/bridge/request/permit_join`; the CLI builds the one canonical payload itself (no template, `retain` false, no other service field); duplicate or unknown keys, a 1.x `value` payload, or a number outside 0–254 are refused before sending; an automation with an MQTT trigger on that topic counts as a consumer. Any other topic or bridge request keeps the `mqtt.publish` rule (typed). An older App's gate keeps rating it typed, which is safe.
- **Matter.** `network_only` is absent or literally `true`; `false` or any other field is refused at plan, `ha-nova relay`, and the gate. `commission_on_network` with a caller-given address is not allowlisted.
- **SmartStart.** Only `entry_id` and `qr_provisioning_information` are sent; `device_name` and `area_id` are refused (they make a placeholder device whose identifier holds the DSK and skip the place check). An S2-only QR is refused, as Home Assistant does.
- **Bounds.** `duration` / `time` a whole number 0–254. Controller reset, NVM and network backup restore, channel change, Thread dataset writes, `zwave_js/add_node`, `zwave_js/remove_node`, and `zwave_js/grant_security_classes` / `validate_dsk_and_enter_pin` are refused on every route.

## Secrets

Matter codes, ZHA install codes and their QR payloads, Z-Wave QR strings and DSKs are secrets: whoever holds one can add or take over that device.

- **Plan file.** The value sits in its own field, blanked after apply and when the plan expires (removed at the next CLI start, not only at the next save). The plan's public hash covers a keyed MAC of the value, never the value itself, so a short code can't be guessed from the hash; the private binding still checks the exact bytes at apply.
- **Texts.** Every preview, confirmation line (window, phone, chat code), activity row, change-log entry, snapshot, and summary says "the code you gave", never digits; `sayText` never receives one.
- **Responses and errors.** `redactSecrets` hides these fields and derived identifiers in every response; for these commands the CLI replaces Home Assistant's error text with a fixed localized one (an error can echo the input); a request that carries the hidden marker back is refused.
- **The gate** logs type and tier only.
- **What stays outside HA NOVA's reach:** a code the user types in chat is seen by the chat app and its model. The skill prefers a temporary code from the app that already controls the device, says this once, and offers the Home Assistant UI to anyone who would rather not type it. Bed runs and agent runs use synthetic codes only.

## CLI, skill, App, and Relay split

- **Skills:** `integration-setup` → Add a Device routes radio devices to `pairing.md` (the flows above, device-mode hints, troubleshooting order); `organize` → device delete gains the Zigbee2MQTT and failed-node rows; `fallback` and `mqtt` drop "not in HA NOVA yet" for what ships; `ha-nova/SKILL.md` routes "pair / add a Zigbee, Z-Wave, Matter device". `pairing.md` is registered in the word-budget contract and counted on its route; budgets are ratchets.
- **CLI:** the close rule for `zha.permit` (`zha.remove` and sibling removals are typed since release/0.38), the Zigbee2MQTT strict shape (D5), the Matter and Z-Wave types on the raw allowlist with tier rows (`TestPlanRawTierCoversEveryAllowlistedRequest`), the listener check for join events, secret fields, keyed hash, fixed errors, confirmation lines in every `confirm_strings.*.json`. No new verb, no new MCP tool.
- **App:** both phases need the gate. Phase 1 makes calls stricter (a join-triggered typed consumer raising `zha.permit` and the Zigbee2MQTT open), and an older gate would keep them at preview for a request sent to it directly. So phase 1 ships in a train with the App bump, raises `min_relay_version` to that App, and the skill offers pairing only on it ("update the NOVA App first" otherwise). Phase 2's Matter and Z-Wave types are unknown to an older gate, which refuses them (fails closed).
- **Relay:** nothing.

## Tests and lane checks

- **Go:** each write at its tier on `ha-nova call`/`plan raw`, `ha-nova relay`, and `gateVerdict`; refused outside its shape (`duration` 255 or missing, `network_only: false`, SmartStart with `device_name`, Zigbee2MQTT duplicate keys, template, `retain`, 1.x payload, other base topic); close ordinary; `zha.remove` and every removal typed and refused for a protected or unreadable target; any enabled or running automation or any script with a typed action raises the open to typed (decision A); the close is typed only through what it sets off (bridge permit-join entities, MQTT triggers on bridge topics); an unreadable listener check is typed; secret fields redacted in success and error responses, refused when echoed, absent from the public hash, blanked after apply and after expiry.
- **Skill contracts:** ready first, baseline before the window; one pairing preview counted apart from naming and the ids offer; no stack guessed; a unique new row before naming, a list when there are two; never "closed" or "joined" from an empty read; Matter's phone-app hand-off; synthetic codes.
- **Bed scenarios on GitHub Actions** (`testbed-ha-stable.yml`): a fake `zha` integration in the bed that answers `zha.permit` and adds a device a few seconds after a window opens, and a small Zigbee2MQTT responder on the bed's broker. Must pass: open → join → close early → name and room; open → nothing joins → no device and "closed by" stated; a device that joins before the first watch read is still found; a fake that adds a lock: its unlock stays typed; removal held by the gate until the fake phone taps. Phase 2 adds fake `matter` and `zwave_js` integrations: a code commissioned and its digits found in no log, output, activity row, or gate log (success and error); SmartStart provisioned and joined; an older gate refused.
- **Agent-driven bed run** (local, heavy slot): "add my new Zigbee bulb and call it Flur Licht in the hallway" → one pairing preview, the device joined, named, in its room, the ids offered once. It becomes a row of the rc agent lane.
- **Real radios** stay a maintainer row on his own hardware (one Zigbee device on his stack, one Matter device shared from a phone app), handed over, never automated. The fakes prove HA NOVA's side only.

## Decisions (Markus, 30.11.2026: all option A)

In his words: "Ja, alle Empfehlungen übernehmen."

- **D1 Tier for opening a Zigbee network.** A) Preview: one yes, explicit duration, closed early once the device joined, raised to typed by a join-triggered typed consumer, since 2026-12-02 by any enabled or running automation or any script with a typed action (Captain's decision A; recommended: comfort first; the window admits only devices in pairing mode within radio range for a bounded time; it is what the engine already plans for `zha.permit`). B) Preview, but typed while the network holds a lock, alarm panel, or access cover (a device joining an open Zigbee network receives the network key in a way a nearby listener can capture). C) Typed always (the 2026-11-04 wording in #972). **Decided: A** (Markus, 30.11.2026).
- **D2 Default window.** A) 120 s, up to 254 on request (recommended, with "ready first"). B) 254 s. **Decided: A** (Markus, 30.11.2026).
- **D3 Z-Wave.** A) SmartStart only; classic inclusion and exclusion stay in the Home Assistant UI (recommended: their security questions and results arrive only on a live subscription that a single confirmed request can't bind). B) Also classic inclusion, after a design that binds the S2 questions to the confirmed request and never grants more than the device requested. **Decided: A** (Markus, 30.11.2026).
- **D4 Matter.** A) Codes for devices already on the network, new Bluetooth devices through the phone app (recommended). B) Wait for a Bluetooth route. **Decided: A** (Markus, 30.11.2026).
- **D5 Zigbee2MQTT tier.** A) The D1 tier under the strict shape and listener check above (recommended: the same comfort as ZHA). B) Keep typed (`mqtt.publish`), which works but asks for a code or a phone tap every time. **Decided: A** (Markus, 30.11.2026).

## Stays out

- Classic Z-Wave inclusion, controller-wide exclusion, and S2 PIN entry (D3): the Home Assistant UI.
- Controller reset, network backup and NVM restore, channel change, Zigbee network settings, Thread dataset changes, coordinator firmware: the Home Assistant UI only (one mistake strands every device).
- Zigbee groups and bindings, Z-Wave configuration parameters and associations, re-interviewing: later, own specs.
- Bluetooth commissioning of new Matter devices: the phone app. Matter `commission_on_network` by address.
- An "always open" network: refused.

## Known limits

- Fakes prove HA NOVA's side only; a radio's quirks show on real hardware (the maintainer's row).
- Zigbee2MQTT on a non-default base topic stays generic and typed.
- A code typed in chat is visible to the chat app and its model; HA NOVA keeps it out of its own files, texts, and logs.
- "Found" means a new registry row; a stack that creates the row late shows the device late.
