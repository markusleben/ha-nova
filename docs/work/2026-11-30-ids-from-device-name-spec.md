# Entity ids that follow the device name

Status: active

Date: 2026-11-30. Issue MAR-330 (user feedback item 6). Target: 0.39 candidate. Owner: skills (`ha-nova/safe-refactoring.md` → Rename Scheme, `integration-setup`, `health`, `organize`) and one CLI read allowlist entry. No Relay change.

## Problem

After an inbox adoption the device is called "Bad Heizung", but its entities keep ids made from the serial: `climate.hmip_psm_000a1b2c3d4e5f`, `sensor.hmip_psm_000a1b2c3d4e5f_temperature`. Their shown names follow the device; their ids don't. Today the user has to ask for a Rename Scheme pass and state the scheme themselves. Home Assistant's own device rename asks "rename the entity ids too?"; HA NOVA doesn't.

## User flow

1. Right after a verified adoption (`2026-11-30-adopt-device-with-name-spec.md`) or a device rename, the agent reads `config/entity_registry/get_automatic_entity_ids` with the device's entity ids: Home Assistant's own rule for the id it would create from the current device and entity names (in Home Assistant since mid-2025; the optional `overrides` aren't needed, because the name is already saved). An answer of `null`, or the current id, is no row.
2. Rows found: the agent offers once, with the count from that read: "Its 4 entities still have ids like `climate.hmip_psm_…`. Rename them to match Bad Heizung?" No rows, or a Home Assistant without the command: no offer. The same works on request ("give the Bad Heizung entities proper ids"); on Home Assistant without the command that request takes the existing Rename Scheme path.
3. On yes, the rows from step 1 (no second read) go through Rename Scheme steps 3 to 8, at most 19 per pass, more as further passes, each with its own confirmation: ids that exist and chains are left out with the reason, consumers come from `get --references` (a freshly added device usually has none), then one Report table (entity name, id before → after, consumers by name).
4. One raw plan (the snapshot first, then one `config/entity_registry/update` with `new_entity_id` per row), one confirmation, apply, verify each row from its registry row, offer the re-points, and the way back from the pass's own snapshot.
5. When the MCP Apps rename table (F3, `mcp-apps.md`) ships, it shows the same rows. Nothing here waits for it.

## Writes and their confirmation

- The id pass: at the tier the CLI decides for a Rename Scheme plan. With its snapshot item that is a chat preview; a consumer that reaches a lock, door, gate, garage, or alarm, or more acted-on entities than the check can read, raises it to typed. Never split to get a lighter tier. The typed floor is unchanged.
- The read writes nothing.
- Re-pointing automations, scripts, and dashboards keeps its own confirmation (Rename Scheme step 7).

## CLI, skill, and Relay split

- **CLI:** add `config/entity_registry/get_automatic_entity_ids` to the raw WS reads (`rawWSAllowed` in `cli/relay_raw_allow.go`) and to `readOnlyWSTypes` (`cli/relay_session.go`), so `relay ws` and `ha_read` can send it. Request: exactly `{"type", "entity_ids": [<ids>]}`, no `overrides`; answer: an object of id → new id or `null`. In chat apps it stays where `ha_read` is: Manage everything only (`chatToolLevel`), the level that may rename. An older App's check that doesn't know the type refuses it (`gateRecognized`); the agent then makes no offer, and a request takes the Rename Scheme path.
- **Skills:** Rename Scheme step 2 says: "ids that follow the names" come from that read, not from an inferred convention. On Home Assistant without the command (`unknown_command`) there is no offer. integration-setup and health offer the pass once after a verified adoption; organize routes "proper ids for this device" to it.
- **Relay:** nothing.

## Tests and lane checks

- Go: the type is accepted as a read with exactly `entity_ids` and refused with any other key; it is in `readOnlyWSTypes` and the read-only check; an older App's refusal ends in no offer.
- Skill contracts: the read comes before the offer, and no rows means no offer; never an automatic rename; the rows come from that one read; one raw plan with the snapshot first; no row for `null` or an unchanged id.
- Agent-driven bed run, continuing the adoption run: offer → yes → one plan, one confirmation, every id verified from its registry row.
- The rc agent lane gets the offer as a row after its inbox row.

## Decisions (Markus, 30.11.2026: all option A)

In his words: "Ja, alle Empfehlungen übernehmen."

- **D1 When to offer.** A) Once, right after an adoption or a device rename, only when an id differs (recommended; like Home Assistant's own question). B) Only when the user asks. **Decided: A** (Markus, 30.11.2026).
- **D2 How many rows.** A) Every entity of the device whose id differs (recommended; a device rarely has more than 19, more go in further passes). B) Only the main entity, the rest on request. **Decided: A** (Markus, 30.11.2026).

## Known limits

- A pass holds at most 19 renames (Rename Scheme).
- Between the rename and the re-points, automations and dashboards that name an old id don't work; the preview names them (Rename Scheme).
