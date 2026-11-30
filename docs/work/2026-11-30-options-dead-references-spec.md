# Dead references in integration options

Status: active

Date: 2026-11-30. Issue MAR-331 (user feedback item 7). Target: 0.39 candidate. Owner: skills (`integration-setup` → Options, `review`). No CLI and no Relay change for the recommended scope (D1 A).

## Problem

Adaptive Lighting keeps its lights in its options. A light that was removed or renamed (`light.schreibtischlampe_arbeitszimmer_og`) stays there; its settings dialog opens with `entity_missing` and saves only after the user takes it out. `get --dead-references` reads automations and scripts only, and no generic Home Assistant read shows options (`config_entries/get` carries none). The only way to see them is the integration's own options dialog.

What Adaptive Lighting does (upstream `custom_components/adaptive_lighting/config_flow.py`, read 2026-11-30): `OptionsFlowHandler.async_step_init` without input validates the stored config (no I/O), checks each configured light against `hass.states` and sets `errors.lights = "entity_missing"`, then shows the form `init`: `lights` as an entity selector (domain `light`, multiple) whose `default` is the stored list, every other option with its stored value as `default`, the advanced ones in a required, collapsed `advanced` section. Nothing is saved until a submit returns `create_entry`, which reloads the entry; an abort (DELETE) leaves it untouched.

## User flow

1. **Ask.** "Adaptive Lighting shows an error", "check my Adaptive Lighting lights", or any change to an integration's settings.
2. **Detect.** The agent opens the integration's options dialog as integration-setup → Options does today, and before it plans anything it checks the live form: entity-selector values (`default` or `description.suggested_value`) whose id has no state and no registry row, and any `errors` the form came back with. It checks at most 20 ids with `ha-nova get <id>`; more: it names the field and hands the form to the Home Assistant UI.
3. **Show.** One row per reference: "Adaptive Lighting 'Arbeitszimmer': `light.schreibtischlampe_arbeitszimmer_og` no longer exists." The advice follows the status, as in the automation sweep: **missing** → remove it, or replace it only when `ha-nova find` shows exactly one clear match (same name, or the same area and kind), never a guess; **disabled** → re-enable it or remove it; **not loaded** or **unavailable** → check its integration or device, and remove nothing.
4. **Fix.** Submit the dialog that is already open: every value the live form showed, with only the dead id removed (the existing rule: merge the requested change over the current values, never submit a field the form doesn't show). One chat preview: "Remove the missing light from Adaptive Lighting 'Arbeitszimmer'; its other settings stay as they are." On no, the dialog is deleted unsaved.
5. **Verify.** Reopen the dialog, read the field back, delete that verification flow (the existing Options rule), and say the result.

## Writes and their confirmation

- The fix is the options dialog's submit: a chat preview, as every options dialog is today. No tier change and no `cli/flow_steps.go` row: that table lowers only repair and subentry dialogs, and D3 ("Nur geprüfte Dialoge …") stays as it is. Listener and access checks still raise the tier; the typed floor is unchanged.
- No `steps` shortcut: a declared options step is checked for its form type and step id, not for changed defaults or fields, so a plan built from an earlier read could overwrite a value that changed meanwhile. The submit of the open dialog uses the live form instead.
- Opening the dialog to look is what integration-setup → Options already does for a requested change; nothing new runs unattended.

## CLI, skill, and Relay split

- **Skills (pure Markdown):** integration-setup → Options adds the live-form check (step 2), the status advice (step 3), and the fix (step 4). The review skill routes "an integration shows entity_missing" there. Budgets are ratchets: trim, never raise.
- **CLI:** nothing for D1 A.
- **Relay:** nothing.
- **Chat apps:** works at Manage everything, the level that may open options dialogs.

## Tests and lane checks

- Skill contracts (`tests/skills/`): the options preview names each dead id with its status; a missing id is suggested for removal, a not-loaded or unavailable one is not; the submit carries every shown value minus the dead id; verification reopens and deletes the flow; no `steps` on an options start for this fix.
- Bed: a fake integration with an options dialog shaped like Adaptive Lighting's (a light list with `entity_missing` on open, a required section), and one light removed. Agent-driven run: "my lighting integration shows an error" → the finding → "remove it" → one chat preview → read back clean, every other option unchanged.
- Lane check (this escaped to a user's home): the rc agent lane gets the dead-options row.

## Decisions (Markus, 30.11.2026: all option A)

In his words: "Ja, alle Empfehlungen übernehmen."

- **D1 How it is found.** A) Whenever the agent opens an integration's settings, by request or for a change (recommended for 0.39: skills only, nothing runs unattended). B) Also in `get --dead-references`, for a reviewed list of integrations (Adaptive Lighting first). That needs more than a table row: a custom integration can't be told from another one under the same domain before its dialog runs, and the App's check lets a sweep open options dialogs only for the built-in helpers it verifies (`gateProbe`), so it needs its own identity check and an App change. C) Every integration's options (not recommended: opening an unknown dialog runs that integration's code during a read the user never asked for). **Decided: A** (Markus, 30.11.2026).
- **D2 The suggested fix for a missing id.** A) Remove it; replace it only with one clear match (recommended). B) Always ask what should replace it. **Decided: A** (Markus, 30.11.2026).

## Known limits

- With D1 A the reference is found when the user or a change opens the dialog, not by "check my whole home".
- Only entity-selector fields are checked; ids inside templates or free text in options aren't.
- Opening Adaptive Lighting's dialog writes one error line per missing light to Home Assistant's log (its own code).
