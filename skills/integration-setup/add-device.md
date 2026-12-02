# Add a Device: Adopt, Name, Room, Ids

Canonical path: `../integration-setup/add-device.md`. Read from `SKILL.md` → Add a Device and from `pairing.md`. One device per request.

## Inbox Device

An integration's inbox device is a Repairs issue: `ha-nova:health` → Fix a Repair. Homematic(IP) Local's `devices_delayed|…` issue takes the name in one plan: `"steps":[{"step_id":"set_name","body":{"device_name":"<name>"}}]` beside the repair start's `body`; one confirmation. Another integration's inbox: the same way, at the tier the CLI decides. Once the issue is gone and the device shows the name: the Ids Offer.

## Discovered Device

1. Candidates: `config_entries/flow/progress` flows whose `context.source` is a discovery (`discovery`, `zeroconf`, `dhcp`, `bluetooth`, `ssdp`, `usb`, `homekit`, `mqtt`) and whose title (`context.title_placeholders`) matches the device the user means, even when only one is there. Several: list them by title and ask; never guess.
2. Continue its `flow_id`; never start a second `{"handler": …}` flow (it aborts or asks again for what the discovery knew).
3. Every step: `SKILL.md` → Iterate live steps, one preview per form, naming the device and the name it gets; a GET runs a step too.
4. After `create_entry`, find the device in `config/device_registry/list`: rows whose singular `config_entry_id` is the new `entry_id`; the legacy `config_entries` array only when that field is absent (`../ha-nova/membership-resolution.md` → Device rows). Exactly one: Name and Room. None or several: list them and ask which gets the name, or skip.
5. Verify: the entry is `loaded` (`config_entries/get`) and the device row shows the name.

## Name and Room

One `{"type":"config/device_registry/update","device_id":"<id>","name_by_user":"<name>","area_id":"<area_id>"}` item with only what the user asked for: name, room, or both (area from `config/area_registry/list`; two fit: ask) through `ha-nova plan raw --file <requests.json>`, then `ha-nova apply` per `next_step`. A name and room the user already gave are used, never asked again. The CLI decides the ask: often none; a room whose automations reach a lock or door asks the person. Promise no second ask the CLI didn't show. Verify from the device's registry row.

## Ids Offer

Once, after a verified adoption or device rename: `ha-nova relay ws` with `{"type":"config/entity_registry/get_automatic_entity_ids","entity_ids":[<the device's entity ids>]}` (entity registry rows with its `device_id`). A row is an id whose answer is a new id: not `null`, not the current id. Rows: offer once with their count ("Its 4 entities still have ids like `climate.hmip_psm_…`. Rename them to match Bathroom heater?"). No rows, `unknown_command`, or a refused read: no offer. Yes: `../ha-nova/safe-refactoring.md` → Rename Scheme steps 3 to 8 with these rows (no second read, at most 19 per pass). Never rename ids without that yes.
