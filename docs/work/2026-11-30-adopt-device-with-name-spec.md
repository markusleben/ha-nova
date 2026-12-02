# Adopt a device with its name in one step

Status: active

Date: 2026-11-30. Issue MAR-329 (user feedback item 3). Target: 0.39 candidate. Owner: skills (`integration-setup`, `health`, `ha-nova/SKILL.md` routing). No CLI and no Relay change for the recommended scope.

## Problem

"Add the new thermostat from the inbox as Bad Heizung" or "add the plug it found and call it Garage light" should be one sentence, one preview, and one yes.

- Homematic(IP) Local's inbox already works that way since 0.37 (#1325, #1329): the `devices_delayed|…` repair with its `set_name` form declared in `steps` is one plan and a chat preview (the reviewed row in `cli/flow_steps.go`). But no skill says that an integration's inbox device is a repair issue, so an agent that hears "inbox" looks among integrations or discoveries first.
- Discovered devices go through integration-setup's add flow, which starts a new flow by `handler`. Home Assistant already has a flow open for the discovery (`config_entries/flow/progress`, `context.source` such as `zeroconf`, `dhcp`, `bluetooth`, `ssdp`, `usb`). A second start usually aborts (`already_in_progress`) or asks again for what the discovery knew. The name the user gave is applied nowhere.

## User flow

1. The user names the device and the name it should get.
2. The agent finds the candidate: first Repairs issues that announce a device (an issue the reviewed table lists, today `homematicip_local` with `devices_delayed|`), then discovered flows in `config_entries/flow/progress` whose `context.source` is a discovery source. One match: go on. Several: list them by title (the issue's translation, or the flow's `title_placeholders`) and ask which; never guess. One device per request, as integration-setup already limits one flow per operation.
3. One preview: "Add <device> and name it Bad Heizung." One plan, one confirmation (for a discovery, see the limits below).
4. Apply per `next_step`, then verify: the device exists under the name (its device registry row shows it) and its entry is `loaded`.
5. Offer the entity ids that follow the new name (see `2026-11-30-ids-from-device-name-spec.md`), never on its own.

## Writes and their confirmation

| Write | Plan | Confirmation |
|---|---|---|
| Inbox device, reviewed dialog (Homematic(IP) Local) | `plan raw`: the repair start with `steps: [set_name]` | chat preview (0.37 row), unchanged |
| Inbox device of an integration without a row | the same shape | typed (window, phone, or code where allowed). D3: "Nur geprüfte Dialoge …": only a dialog whose code was read and listed in `cli/flow_steps.go` drops to a preview |
| Discovery whose current step is a documented empty confirm form | `plan raw`: POST `/api/config/config_entries/flow/<flow_id>` with `{}` | preview: config flow steps are previewed today |
| Any other discovery | the existing live-step rules: each form previewed from its live schema, or handed to the discovered card in Home Assistant (left open, never cancelled) | preview per form, as today |
| The name after a discovery | one `config/device_registry/update` item with `device_id` and `name_by_user` calm when the CLI's checks allow it (`calmNames`: the write is the only reason, the target reads live, no access family, the way back fits); otherwise the preview the CLI asks for |

The typed floor is unchanged: a lock or garage door added this way is still operated only through typed asks. Credential, OAuth, external, and progress steps still finish in the Home Assistant UI, and a discovery that answers with another form follows the existing live-step rules (that form gets its own preview).

Discovery details:

- The current step comes from `config_entries/flow/progress` (`step_id`). A POST with `{}` runs the step, so it is not an inspection: the shortcut applies only to step ids the skill lists as empty confirm forms (Home Assistant's shared discovery confirm, and integrations whose confirm form was read). Every other step goes through the existing live-schema preflight (`live-schema-preflight.md`), where a GET also counts as running the step.
- After `create_entry`, read the device registry for devices whose singular `config_entry_id` is the new `entry_id`; the legacy `config_entries` array only when that field is absent (`skills/ha-nova/membership-resolution.md` → Device rows). Exactly one: rename it with the name the user gave. None or several: list them and ask which one gets the name, or skip.
- Ignoring a discovery stays as today (`config_entries/ignore_flow`).

## CLI, skill, and Relay split

- **Skills (pure Markdown):** integration-setup → Add a Device gets an inbox line (an integration's inbox device is a repair issue: `ha-nova:health` Repairs, the one-plan shape with `steps`) and a discovery line (continue the discovered flow by its `flow_id`, never a second start; then the one rename). The routing table in `ha-nova/SKILL.md` names "inbox". Word and route budgets are ratchets: trim, never raise.
- **CLI:** nothing for the recommended scope (D1 A). D1 B would let `steps` sit on the first POST to an existing flow (`rawFlowSteps` accepts only starts today), and would need the live form checked before each declared step as 0.37 does for repairs.
- **Relay:** nothing. It forwards the same flow paths it forwards today.

## Tests and lane checks

- Skill contracts (`tests/skills/`): an inbox request plans the repair start with `steps`; a discovered device continues its `flow_id` and never starts `{"handler": …}`; the `{}` shortcut only for listed confirm steps; the name lands through one device rename after `create_entry`, and the agent promises no second ask unless the CLI answers that the rename runs without one.
- Agent-driven bed run (heavy slot, `TESTBED_REPAIR=1`, the fake repair from #1325): "add the device from the inbox as Bad Heizung" → one `plan raw`, one `apply --wait`, one confirmation, device named.
- Agent-driven bed run with a fake discovery flow added to the bed's fake integration: "add the device it found and call it Garage light" → one preview, the entry added, the device renamed without a second ask.
- The rc agent lane (`agent-repair`) gets the inbox request as a row, so a skill change that sends the agent elsewhere fails the lane.

## Decisions (Markus, 30.11.2026: all option A)

In his words: "Ja, alle Empfehlungen übernehmen."

- **D1 Discoveries in 0.39.** A) A discovery whose current step is a listed empty confirm form is one preview, and the name usually follows without a second ask. Every other discovery previews each form as today (recommended: no CLI change, covers the usual discovery). B) Also make a multi-form discovery one confirmation (`steps` on the first POST of an existing flow plus a live-form check per step: a CLI change). C) Inbox routing only; discoveries later. **Decided: A** (Markus, 30.11.2026).

## Known limits

- An inbox of another integration stays typed until its dialog is read and listed.
- Zigbee, Z-Wave, and Matter pairing stay in Home Assistant (unchanged).
- A discovery with an unlisted or multi-form step gets one preview per form, as today.
- Several inbox devices are adopted one after another, one confirmation each.
