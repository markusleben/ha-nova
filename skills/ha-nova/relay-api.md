# HA NOVA Relay API Contract

Single source of truth for Relay calls used by HA NOVA skills.

## Auth & Transport

Transport, auth headers, and the base URL are handled internally by the `ha-nova relay` CLI wrapper — the relay token lives in the OS credential store. Never set, request, export, or ask the user for `RELAY_AUTH_TOKEN` or `RELAY_BASE_URL`. If a relay call fails, run `ha-nova relay health`; if that fails, have the user run `ha-nova setup`.

Underlying HTTP contract (reference only, not for direct use): `Authorization: Bearer <relay token>` and `Content-Type: application/json` against the relay base URL.

## Bounded Event Collection (envelope)

Window mode (`on_limit`) and binary responses are supported by every relay at or above the skills' enforced floor — `min_relay_version` in `version.json`, currently **Relay 0.13.41**. The CLI checks that floor on every relay call and prints a relay-outdated warning when the installed relay is older; surface that warning and offer the update instead of version-gating manually. Do not infer individual endpoint support from the floor: unsupported legacy behavior still fails through its documented Relay error or timeout path.


Some WS commands answer with events instead of a single response. Wrap them:

```json
{
  "message": { "type": "system_health/info" },
  "collect_events": { "until_type": "finish", "max_events": 100, "timeout_ms": 10000 }
}
```

The events come back as `.data.events`.

`on_limit` controls what happens when `max_events` or `timeout_ms` is hit first:
- omit it (or `"error"`): the call fails — use this when a finish event is expected.
- `"on_limit": "return"`: window mode — the relay returns what it saw and sets `.data.truncated: true`. Use this to sniff a stream that never finishes (for example `mqtt/subscribe`).

`max_events` and `timeout_ms` are hard caps, not tuning suggestions: valid ranges are 1–100 events and 1–10000 ms; anything above is rejected with `VALIDATION_ERROR`.

Subscription commands are permitted **only inside this envelope** (the relay unsubscribes and bounds the window). A bare subscription without the envelope is rejected with `UNSUPPORTED_WS_TYPE`. The same bare-call ban and envelope exemption apply to `render_template` — skills keep using `POST /api/template` for rendering.

## Binary Responses

`/core` returns binary upstream bodies (camera frames, downloads) base64-encoded with a marker:

```json
{ "ok": true, "data": { "status": 200, "body": "<base64>", "body_encoding": "base64", "content_type": "image/jpeg" } }
```

Write the raw bytes with `ha-nova relay core --method GET --path <path> --out-binary <file>` — it decodes the marker for you and refuses a body that is not marked binary (use `--out` for those). Binary bodies have a smaller ceiling (8 MiB) than text/JSON responses. JSON and text keep their existing shape.

## Endpoints

- `GET /health`
- `POST /ws`
- `POST /core`
- `POST /files` — opt-in filesystem ops (`list_dir` / `read_file` / `write_file` / `delete_file`; in `/config/www` also `restore_file` / `list_deleted`, `../yaml-config/www-media.md`), default off; CLI: `ha-nova relay files` (flows owned by `../yaml-config/SKILL.md` and, for `/config/esphome/`, `../esphome/SKILL.md`)
- `POST /backups` — config-snapshot blob store (`save` / `load` / `list` / `delete` / `prune`); CLI: `ha-nova relay backups` (flows owned by `../ha-nova/config-snapshots.md`)

Relay-enforced limits: request bodies up to 1 MiB (413 above); text/JSON `/core` responses and individual upstream WS frames up to 256 MiB — a `collect_events` response aggregates up to 100 events with no additional aggregate cap; binary responses up to 8 MiB; `/files` reads up to 1 MiB and writes up to 768 KiB; a `/config/www` delete keeps a copy of at most 25 MiB, 100 MiB in total, for 30 days.

## Relay CLI Wrapper

For agent-dispatched flows, use the CLI wrapper instead of raw curl:

1. Write request JSON with the client's native file-writing tool.
   - POSIX heredocs are examples only; on Windows/PowerShell use the native file-writing equivalent while preserving the same JSON and jq file contents.
   - Write JSON and jq files as UTF-8. One leading UTF-8 BOM is accepted. UTF-16 and invalid/ambiguous UTF-8 are rejected before configuration lookup, authentication, or a Relay request.
   - Windows PowerShell 5.1 has inconsistent defaults: BOM-less `Get-Content` uses the active legacy code page, bare `Set-Content` uses that code page for a new file, and `Out-File`/`>` write UTF-16LE. A wrong read followed by a UTF-8 write produces valid but already-corrupted UTF-8 that no CLI can detect. For mutation JSON, do not use those default encoding boundaries.
   - On Windows PowerShell 5.1, prefer `ha-nova relay ... --out <result-file>` over shell redirection. Read and write mutation JSON with explicit strict UTF-8:

     ```powershell
     $strictUtf8 = New-Object -TypeName System.Text.UTF8Encoding -ArgumentList $false, $true
     $bytes = [System.IO.File]::ReadAllBytes((Join-Path $PWD "result.json"))
     $offset = 0
     if ($bytes.Length -ge 3 -and $bytes[0] -eq 0xEF -and $bytes[1] -eq 0xBB -and $bytes[2] -eq 0xBF) {
         $offset = 3
     }
     if ($bytes.Length -ge ($offset + 3) -and $bytes[$offset] -eq 0xEF -and $bytes[$offset + 1] -eq 0xBB -and $bytes[$offset + 2] -eq 0xBF) {
         throw "More than one leading UTF-8 BOM is unsupported"
     }
     $text = $strictUtf8.GetString($bytes, $offset, $bytes.Length - $offset)
     $document = $text | ConvertFrom-Json
     # Apply the intended in-memory change here.
     $json = $document | ConvertTo-Json -Depth 100
     $utf8NoBom = New-Object -TypeName System.Text.UTF8Encoding -ArgumentList $false
     [System.IO.File]::WriteAllText((Join-Path $PWD "payload.json"), $json, $utf8NoBom)
     ```

     `ReadAllText` is not strict enough here because .NET may honor a UTF-16/32
     BOM instead of the supplied UTF-8 decoder. `--out` always writes BOM-less
     UTF-8. PowerShell 7 defaults to BOM-less UTF-8, but the explicit file-based
     contract remains preferred for cross-platform mutation work.
   - Write the final request body directly. Do not create placeholder payload templates such as `REPLACE_ENTITY_ID` and patch them later with `perl -0pi`, `sed -i`, or similar in-place rewrite commands.
2. Use file-based relay flags as the default contract:
   - `ha-nova relay ws --data-file <payload-file>`
   - `ha-nova relay core --method <METHOD> --path <PATH> --body-file <payload-file>`
   - `ha-nova relay ... --out <result-file>`
   - `ha-nova relay ... --jq-file <filter-file>` for non-trivial filters
   - `ha-nova relay ... --jq .field` only for short selectors without shell-special characters
3. Use client-private scratch storage outside the project workspace for payload/result files. Do not allocate scratch directories or files from visible shell commands just to hold relay JSON. Scratch files are internal execution artifacts; do not create them under the repo working tree and do not present them as user-facing edits. If command text is visible to the user, set the tool working directory to the scratch directory outside the command text, then run relay commands with local filenames (`payload.json`, `result.json`, `filter.jq`) instead of absolute scratch paths.

`ha-nova relay jq` is a small single-input JSON filter, not full GNU jq CLI compatibility. Supported flags are `-r`, `-e`, `-c` (accepted as compact-output compatibility; JSON output is already compact), `--file <input-file>`, and `--jq-file <filter-file>`. Do not pass other GNU jq flags. Do not use jq `input`/`inputs`, `input_filename`, or multi-file programs; compare two saved JSON files with the client's native JSON parser instead.

Examples:

```text
ha-nova relay ws --data-file <payload-file> --jq-file <filter-file>
ha-nova relay core --method GET --path /api/config/automation/config/<id> --out <result-file>
ha-nova call light.turn_on light.main_light --set brightness=128
```

The wrapper handles auth (OS credential store), headers, timeouts, and base URL internally.
Inline JSON (`-d`/`--data` for ws, `-d`/`--body` for core; ws has no `--body` flag) is acceptable only for tiny, unambiguously read-only diagnostics when quoting is already known-good; it is never the canonical cross-platform path. Mutations, complex bodies, reusable payloads, and cross-platform examples use `--data-file` (ws) / `--body-file` (core).
Relay API examples are not write authorization. Any live write still needs the owning skill's active-preview confirmation flow before execution.

## Standard Envelope

- Success: `{ "ok": true, "data": ... }`
- Error: `{ "ok": false, "error": { "code": "...", "message": "..." } }`

Parsing varies by endpoint:
- `/ws` responses: upstream payload is in `.data` directly; the exact shape depends on the WS message type
- `/core` responses: upstream payload is in `.data.body` (with `.data.status` for HTTP status)
- Example: `--jq '.data.version'` on a ws `get_config` result; `--jq '.data.body.state'` on a core `GET /api/states/<entity_id>` result

## ID Types & Resolution

HA uses different identifiers depending on the API. Skills MUST use the correct type.

| ID Type | Example | Used By |
|---------|---------|---------|
| `entity_id` | `automation.main_lights` | Entity registry, states, `search/related`, service calls |
| `unique_id` (config key) | `1766434159701` (UI) or `motion_main` (YAML) | REST config API, `trace/list`, `trace/get` |

**The entity_id slug and the unique_id are NOT the same** for UI-created items. HA generates a numeric `unique_id` for items created through the UI. YAML-defined items typically use the slug as both.

### Standard Resolution: entity_id → unique_id

When you have an entity_id and need the config key for REST or trace APIs:

If the exact automation/script `entity_id` is known, use `config/entity_registry/get` directly. Do not call `config/entity_registry/list` just to find one known entity. Use `config/entity_registry/list_for_display` only for search or disambiguation by name.

Create `<payload-file>` with:

```json
{"type":"config/entity_registry/get","entity_id":"automation.{slug}"}
```

Then run:

```text
ha-nova relay ws --data-file <payload-file> --out <registry-file>
ha-nova relay jq -r --file <registry-file> '.data.unique_id'
```

The jq filter quoting above is a POSIX example. On Windows/PowerShell pass the same filter with native argument quoting.

Use the resolved `unique_id` with:
- Config reads: `GET /api/config/automation/config/{unique_id}`
- Config writes/deletes: `POST|DELETE /api/config/automation/config/{unique_id}` — reference only: skills write automations and scripts through `ha-nova plan write|delete|revert` + `ha-nova apply`, never a raw request
- Trace list: `trace/list` with `"item_id":"{unique_id}"`
- Trace get: `trace/get` with `"item_id":"{unique_id}"`

**Do NOT use the entity_id slug** as the authoritative id for existing-item config reads, writes, deletes, or traces.

## Post-Write Verification (automation/script)

For create/update verification:
1. read back config via `GET /api/config/{domain}/config/{unique_id}`
2. no reload: wait until WS `{domain}/config` returns it
3. query entity registry and match `unique_id` to the actual `entity_id`
4. read `/api/states/{entity_id}` to confirm runtime presence

If the actual `entity_id` differs from expectation, surface the real slug and offer a rename/refactor follow-up instead of silently assuming the requested slug won.

## /ws Contract

Request examples:
- `{ "type": "ping" }`
- `{ "type": "config/entity_registry/list_for_display" }` (compact entity listing; preferred over `get_states`)
- `{ "type": "get_states" }` (full state dump; avoid for listings — use only for single-entity state when needed)

Expected success body:
- `ok=true`
- Compact entity registry (`config/entity_registry/list_for_display`): `data.entities[]` with abbreviated keys — measured against a 4209-entity instance: `ei`=entity_id, `en`=name, `ai`=area_id, `di`=device_id, `pl`=platform, `ec`=entity_category, `lb`=labels, `ic`=icon, `hb`=hidden_by, `hn`=has_entity_name (before HA 2026.11 only; the shown name is the state's `friendly_name`), `dp`=display_precision, `tk`=translation_key. No `config_entry_id` — ownership questions need the full registry list
- Full entity registry (`config/entity_registry/list`): `data[]`
- Area registry (`config/area_registry/list`): `data[]` with canonical `area_id`; do not expect a generic `id`
- Recorder statistics (`recorder/statistics_during_period`): `data.<statistic_id>[]`
- `search/related` for `item_type:"area"`: `data` is a keyed object such as `automation[]`, `script[]`, `entity[]`, `device[]`
- `search/related` for `item_type:"entity"`: `data` is the same kind of keyed object (`automation[]`, `script[]`, `scene[]`, `device[]`, ...); a target with no linked items yields an EMPTY object `{}` — the keys themselves are absent, which is not an error
- `get_states`: `data` is an array of full state objects (thousands of entries — avoid for discovery)

Parsing rule:
- Compact entity registry: `.data.entities[]` — filter with jq `select(.ei | startswith("automation."))`.
- Full entity registry: `(.data // [])[]`.
- `search/related` area projection:
  - automation shortlist -> `(.data.automation // [])[]`
  - script shortlist -> `(.data.script // [])[]`
  - entity shortlist -> `(.data.entity // [])[]`
  - `.data.entity` is only a fallback seed when automation/script arrays are absent
- `search/related` consumer scan (`item_type:"entity"`): use `../ha-nova/search-related-consumers.jq`; if unavailable (flat-copy installs), recreate exactly:
  ```jq
  if .ok and (.data | type == "object") then ((.data.automation // []) + (.data.script // []) + (.data.scene // [])) else error("search/related failed: \(.error.message // "unexpected response shape")") end
  ```
  It errors loudly on `ok=false` or a non-object `data`, so an empty result is distinguishable from a wrong read path. A hand-written filter that misses the documented path returns empty and is indistinguishable from "no consumers" — never improvise beyond this exact recreate. Scans that also need further families (`group[]`, dashboards via their own scan, ...) project those keys the same way under the same `ok`/object guard.
- `get_states`: treat as `(.data // [])[]`, filter only object entries with string `entity_id`.

## /core Contract

Request envelope:

```json
{
  "method": "GET|POST|DELETE",
  "path": "/api/...",
  "body": {}
}
```

Response envelope:

```json
{
  "ok": true,
  "data": {
    "status": 200,
    "body": {}
  }
}
```

Parsing rule:
- Success flag: `.ok`
- Upstream status: `.data.status`
- Upstream payload: `.data.body`
- Preferred config-body jq file: `../ha-nova/config-body-filter.jq`

### Write-Probing Asymmetry (WS vs /core)

The two transports react in OPPOSITE ways to an empty or partial write body:

- `relay ws`: commands WITH required fields validate fail-closed — an empty body returns a validation error naming them, and nothing changes. But a parameterless command IS already complete: sending its bare `type` EXECUTES it (`backup/generate_with_automatic_settings` immediately starts a backup). The transport is not protection.
- `relay core` HTTP POST: many endpoints have NO schema check. A missing identifier is read as "create a new object" — `POST` with `{}` can silently create an empty object instead of returning an error (observed: an empty Alarmo area plus its entity from `POST /api/alarmo/area {}`).

Therefore: NEVER send an empty or partial body to a `/core` POST path to discover its schema, and never send a bare WS `type` you have not verified to be read-only. Schema discovery for unfamiliar write endpoints belongs in `ha-nova:fallback` (web search first); empty-body probing is limited to WS commands already documented as read-only — the write schema still comes from web search or documentation.

## Frequent HA API Paths

Automation config:
- `GET /api/config/automation/config/{id}`
- `POST /api/config/automation/config/{id}`
- `DELETE /api/config/automation/config/{id}`

Script config:
- `GET /api/config/script/config/{id}`
- `POST /api/config/script/config/{id}`
- `DELETE /api/config/script/config/{id}`

State/config helpers:
- `GET /api/states`
- `GET /api/states/{entity_id}`
- reloads: `ha-nova call automation.reload` / `ha-nova call script.reload` (typed; raw service POSTs are refused)

Dashboard / Lovelace WS (`create`, `config/save`, `delete` run only through `ha-nova plan`; raw, they are refused):
- `lovelace/dashboards/list`
- `lovelace/dashboards/update` (only as a `ha-nova plan raw` item, then `ha-nova apply`)
- `lovelace/config`
- `lovelace/resources`
- `lovelace/resources/create`, `lovelace/resources/update`, `lovelace/resources/delete` (only as `ha-nova plan raw` items, then `ha-nova apply`: each is code that runs in every signed-in browser, or its removal)

Recorder statistics WS:
- `recorder/statistics_during_period`

## Helper CRUD (via /ws)

Supported types: `input_boolean`, `input_number`, `input_text`, `input_select`,
`input_datetime`, `input_button`, `counter`, `timer`, `schedule`

```
List:   {"type": "{type}/list"}
Create: {"type": "{type}/create", "name": "...", ...type-specific}
Update: {"type": "{type}/update", "{type}_id": "...", ...fields}
Delete: {"type": "{type}/delete", "{type}_id": "..."}
```

Important: `{type}_id` is the internal `id` from the list response, NOT the entity_id.

CLI examples:
```text
ha-nova relay ws --data-file <payload-file>
ha-nova relay ws --data-file <payload-file> --out <result-file>
```

Create, update, and delete go only as a `ha-nova plan raw --file <requests.json>` item `{"endpoint":"ws","payload":<the write>}`, then `ha-nova apply`.

No domain reload needed — storage-based helpers take effect immediately.

See `../ha-nova/helper-schemas.md` for type-specific fields and constraints.

## Config-Entry Helpers

Supported helper domains:

- `utility_meter`
- `derivative`
- `integration`
- `min_max`
- `threshold`
- `tod`
- `statistics`
- `group`
- `history_stats`
- `template`
- `generic_thermostat`
- `switch_as_x`
- `trend`
- `random`
- `filter`
- `generic_hygrostat`

`group` is menu-driven; the live-proven end-to-end subtype is `sensor`, and other subtypes must stay anchored to the live step schema instead of guessed fields.

Canonical identity: `entry_id`

List/read source:

```json
{"type":"config_entries/get"}
{"type":"config/entity_registry/list"}
```

Current editable options readback:

```json
{"method":"POST","path":"/api/config/config_entries/options/flow","body":{"handler":"<entry_id>","show_advanced_options":false}}
```

Create flow:

```json
{"method":"POST","path":"/api/config/config_entries/flow","body":{"handler":"min_max"}}
{"method":"POST","path":"/api/config/config_entries/flow/{flow_id}","body":{"name":"..."}}
```

Use separate payload files for those two calls:

- flow start payload = handler-start body only
- capture `flow_id` from the flow-start response before calling `/flow/{flow_id}`
- flow submit payload = step form fields only

Update flow:

```json
{"method":"POST","path":"/api/config/config_entries/options/flow","body":{"handler":"<entry_id>","show_advanced_options":false}}
{"method":"POST","path":"/api/config/config_entries/options/flow/{flow_id}","body":{"field":"value"}}
```

Use the live current options step as the update merge base:

- read current field values from `description.suggested_value`
- a value shown as hidden is a secret: never submit it; leave the field out where the step can go without it (the preview says it may clear that value), else hand the form to the Home Assistant UI
- if a requested field is exposed but lacks `description.suggested_value`, fail loud instead of guessing the current value
- carry forward unchanged required fields
- do not submit read-only fields
- if the entry exposes no options flow on the running HA version, fail loud as unsupported update

Delete, only as a `ha-nova plan raw --file <requests.json>` item (`"endpoint":"core"`), then `ha-nova apply`:

```json
{"method":"DELETE","path":"/api/config/config_entries/entry/{entry_id}"}
```

Verification rules:

- create/delete success is decided at the config-entry layer first
- create success = `verification.passed` in the terminal submit's output: the CLI confirmed the terminal flow result's `entry_id` (built-in, `loaded`) in the after-read and, when it supports options, read them back; anything else is an unverified create, never re-run
- update success = the same `entry_id` still exists in `config_entries/get` and a reopened options flow shows the requested changed editable fields in `description.suggested_value`
- if a requested changed field is exposed in the verification step but lacks `description.suggested_value`, fail loud as unverifiable update on this HA version
- use `config_entries/get` as the source of truth for identity/existence
- resolve linked entities from `config/entity_registry/list` by matching `config_entry_id`
- linked entity appearance/disappearance is secondary evidence only

Observed locally on a real HA instance on 2026-03-19:

- the original 9 domains completed real create/update/delete loops through relay `/core` (2026-03-19); `template` completed a live create/options-flow/delete loop on 2026-07-09
- raw WS `config_entries/flow` did not succeed in this session
- field-level update verification required reopening the options flow

See `../ha-nova/helper-flow-schemas.md` for the observed field sets and domain-specific notes.

## Integration Config Flows

`ha-nova:integration-setup` uses the generic config-flow surface:

```json
{"method":"GET","path":"/api/config/config_entries/flow_handlers"}
{"type":"manifest/list"}
{"type":"config_entries/flow/progress"}
{"type":"config_entries/get"}
{"method":"POST","path":"/api/config/config_entries/flow","body":{"handler":"hue"}}
{"method":"GET","path":"/api/config/config_entries/flow/{flow_id}"}
{"method":"POST","path":"/api/config/config_entries/flow/{flow_id}","body":{"step_field":"value"}}
{"method":"DELETE","path":"/api/config/config_entries/flow/{flow_id}"}
```

Rules:

- available handler domains come from `flow_handlers`; join them to `manifest/list` by `domain` for display-name resolution and never guess between matches
- pending reauthentication comes from `config_entries/flow/progress` with `context.source == "reauth"` and a matching `context.entry_id`; never create a replacement reauth flow
- each response's `type`, `data_schema`, `menu_options`, `flow_id`, and `step_id` define the next action
- form submit bodies contain only fields exposed by the current live step
- `config_entries/flow/progress` omits flows whose `context.source` is `user`; a relay-started add flow cannot rely on appearing as an in-progress UI card
- a credential-requiring, external/OAuth, or progress step from a relay-started add flow is canceled and restarted in the HA UI; the Relay also does not provide the frontend-origin header used to construct OAuth redirects
- pre-existing reauth flows are preserved and continue through their matching Home Assistant UI card when one of those UI-only steps is reached
- add verification uses terminal `result.entry_id`, or a constrained before/after `config_entries/get` diff when it is absent
- successful reauth uses terminal abort reason `reauth_successful`, the same surviving `entry_id`, and absence of the completed pending flow
- credential recovery with no pending reauth flow (`ha-nova:integration-setup` → Credential Recovery) uses `ha-nova call homeassistant.reload_config_entry --set entry_id=<entry_id>` (typed) as its only trigger, then re-reads `config_entries/flow/progress` with a settle re-read

## Domain Payload Rules

Automation fields: `alias`, `triggers`, `conditions`, `actions`, `mode`
Script fields: `alias`, `sequence`, `mode`, `description`, `fields`, `variables`

Method: create/update = `POST`, delete = `DELETE`

## Service Calls

List all available services (read):
```json
{"method":"GET","path":"/api/services"}
```

Call a service through the typed verbs, never a raw request: `ha-nova call <domain.service> [<entity_id>…] [--set k=v]… [--data-file <file>]` — it computes the tier, freezes the targets, sends exactly one `POST /api/services/{domain}/{service}` (`cli/relay_write.go`), and verifies. An owned service (`mqtt.publish`, `notify.*`, …) adds `--skill <its owning skill>`; a response service adds `--response` (the data is in the result). A raw `POST /api/services/*` is refused (`cli/relay_raw_guard.go`, exit 4 — a safety rule, never a setup or connection problem): it would skip the tier.

Supported target fields: `entity_id` (string or array), `area_id`, `device_id` — passed as arguments, `--area`, `--device`, never in the body.

## Runtime Events And Webhooks

Firing an event and calling a webhook are refused on the raw routes (`cli/relay_raw_guard.go`): both start whatever automation listens, with no tier. There is no verb for them in v1. To run an automation on purpose, call it: `ha-nova call automation.trigger <automation.x>` — it is tiered by what the automation does. Anything that genuinely needs a raw event or webhook is a Home Assistant-UI task.

- `/api/events/{event_type}`, `/api/webhook/*` (any method), and WS `fire_event` / `webhook/*` are all refused.
- A webhook ID is an authentication secret; `webhook/list` is refused too, so it never reaches the model.

## Calendar Event Writes

`ha-nova:calendar` creates events with `ha-nova call calendar.create_event calendar.example --skill ha-nova:calendar --set summary=Event --set start_date_time=… --set end_date_time=…`, and updates and deletes them only as a `ha-nova plan raw --file <requests.json>` item `{"endpoint":"ws","payload":<the update or delete>}`, then `ha-nova apply`:

```json
{"type":"calendar/event/update","entity_id":"calendar.example","uid":"<uid>","event":{"summary":"Event","dtstart":"2026-07-15T14:00:00+02:00","dtend":"2026-07-15T15:00:00+02:00"}}
{"type":"calendar/event/delete","entity_id":"calendar.example","uid":"<uid>"}
```

Rules:

- read the calendar entity state first; feature bits are create `1`, delete `2`, update `4`
- REST event reads return `uid` and optional `recurrence_id`; update/delete require exact identity
- update's `event` merges into the stored event: `summary`, `dtstart`, `dtend` are required; an omitted `description`, `location`, or `rrule` keeps its value, an empty string clears `description`/`location`, and an update cannot remove recurrence (`rrule` `""` is rejected)
- recurring instances add `recurrence_id` and `recurrence_range`: `""` for one occurrence, `THISANDFUTURE` for that occurrence and later ones
- Home Assistant's local calendar mishandles a this-and-future time or rule change: a new `dtend` is ignored, a new `COUNT` counts from the series start, a later start on a `COUNT` rule drops occurrences, and a weekday move keeps the old `BYDAY`; so `THISANDFUTURE` changes only `summary`/`description`/`location`
- the create service has no recurrence field; recurring creates go through WS `calendar/event/create` with an RFC 5545 `rrule` in the `event` object

## Registry Queries (via /ws)

List areas:
```json
{"type":"config/area_registry/list"}
```

List devices:
```json
{"type":"config/device_registry/list"}
```

List entity registry (includes area/device assignment):
```json
{"type":"config/entity_registry/list"}
```

## Device Trigger Queries (via /ws)

List the triggers a device advertises (type/subtype rows; the advertised action set for input devices):
```json
{"type":"device_automation/trigger/list","device_id":"{device_id}"}
```

Extra fields a trigger supports:
```json
{"type":"device_automation/trigger/capabilities","trigger":{"platform":"device","domain":"mqtt","device_id":"{device_id}","type":"action","subtype":"single"}}
```

Purpose-specific triggers and conditions (HA 2026.7+) a target can use (names such as `light.turned_on`, `light.is_on`):
```json
{"type":"get_triggers_for_target","target":{"area_id":["{area_id}"]}}
```
The same with `"type":"get_conditions_for_target"`. Before 2026.7 Home Assistant answers `unknown_command`.

For event-entity devices, the advertised set is the `event.*` entity's `event_types` attribute — read `/api/states/{entity_id}`. An empty trigger list is a valid answer (the integration advertises nothing), not an error. Advertised metadata is not proof an action fires — see `../ha-nova/input-capability-preflight.md`.

## Trace Queries (via /ws)

**`item_id` must be the `unique_id` (config key), NOT the entity_id slug.** See [ID Types & Resolution](#id-types--resolution).

List traces for an automation:
```json
{"type":"trace/list","domain":"automation","item_id":"{unique_id}"}
```

Get detailed trace:
```json
{"type":"trace/get","domain":"automation","item_id":"{unique_id}","run_id":"{run_id}"}
```

Trace response includes: `trace.trigger`, `trace.condition`, `trace.action` nodes with `result`, `timestamp`, and `changed_variables`.

`run_id` must come from a `trace/list` item. Do not pass a list index as `run_id`. If no traces are returned, explain that Home Assistant keeps only recent traces and YAML automations/scripts need an `id` to expose traces.

## Error Handling

Relay errors and upstream HA errors arrive differently. Agents must distinguish them.

If the CLI says a request was already sent or its outcome is unknown, verify the target state and do not retry automatically.

A `refused raw …` error (exit 4) is a safety rule, not a setup or connection problem: nothing was sent; follow its message (`ha-nova call`, `plan`, or the Home Assistant UI), never `ha-nova setup`. Raw writes are deny-by-default: only the writes and WebSocket types the skills use are sent; any other write or WS type (read or write) is refused.

### Relay Errors (HTTP-level)

These are top-level HTTP errors produced by the relay itself. The response has `ok: false` and an HTTP status >= 400.

- `400 / INVALID_UTF8`: request body bytes are not valid UTF-8
- `400 / INVALID_JSON`: request body is not valid JSON
- `400 / VALIDATION_ERROR`: missing required fields (e.g. ws `type`, core `method`/`path`)
- `400 / CORE_PATH_INVALID`: core API path failed validation
- `401 / UNAUTHORIZED`: relay auth token missing or invalid
- `401 / PAIRING_REQUIRED`: the NOVA App no longer accepts this computer's old shared access; pass on the CLI's message (the user runs the named command in their own terminal)
- `404 / NOT_FOUND`: unknown relay route
- `500 / INTERNAL_ERROR`: unexpected relay server error
- `502 / UPSTREAM_WS_CONNECT_ERROR`: the Relay could not establish the HA WebSocket connection; inspect the post-call health reason
- `502 / UPSTREAM_WS_AUTH_REJECTED`: HA rejected the upstream WebSocket credential; App installs should refresh Supervisor access, standalone installs should repair `HA_LLAT`
- `502 / UPSTREAM_WS_ERROR`: relay could not reach HA websocket
- `502 / UPSTREAM_WS_TIMEOUT`: WS request to HA timed out
- `502 / UPSTREAM_WS_COMMAND_ERROR`: HA answered the WS command with a structured error; the message contains HA's own error code and text (e.g. `HA rejected 'x': unknown_command: ...`). The connection stays healthy — treat this as a command problem, not a connectivity problem. Legacy relays below the enforced floor report these as generic `UPSTREAM_WS_ERROR`.
- `502 / UPSTREAM_HTTP_ERROR`: core HTTP request to HA failed
- `502 / UPSTREAM_HTTP_TIMEOUT`: core HTTP request to HA timed out

Check: HTTP status >= 400, or envelope `.ok == false`.

### Upstream HA Errors (inside success envelope)

When the relay successfully proxies to HA but HA itself returns an error, the response is `{ok: true, data: {status: <HA status>, body: ...}}`. Common upstream status codes:

- `409`: target state changed during write (conflict)
- `422`: HA rejected payload semantics (unprocessable entity)
- `404`: HA resource not found at the requested API path
- `405`: HA does not support the HTTP method for that path
- `500`: generic upstream failure; a service call backed by invalid credentials can answer this while HA opens a reauth flow — `ha-nova call` reconciles the two (`reauth_flows_opened`)

Check: envelope `.ok == true`, then inspect `.data.status` for non-2xx values.

Exit codes: upstream 5xx always exits nonzero; `ha-nova relay core --strict-status` exits nonzero for any upstream error status (`.data.status` >= 400). The response envelope is still printed either way.

## Timeout and Retry Guidance

The CLI has hardcoded timeouts (not user-configurable):
- **Connect timeout:** 5 seconds
- **HTTP request timeout:** 15 seconds

The relay server has its own internal upstream timeout of 10 seconds per WS/HTTP request to HA.

On `502 / UPSTREAM_*_TIMEOUT` or CLI-level timeout:
- verify state/config first before retrying
- for a SERVICE call: retry exactly once only when verification shows no state change AND the call is a direct, consumer-free state-changing action whose read-back proves non-application — never for indirect or asynchronous runs (their effects are delayed), never for consumer-bearing calls (a listener can have fired on the first accepted call), and never for disruptive or restart-class actions (`../ha-nova/outcome-verification.md`). Config writes verified by read-back and reload retries keep their own adjacent rules — this clause narrows service-call retries only
- if config read-back succeeded but it never loaded, treat it as partial verification and confirm registry/state before retrying

## Safe Bulk Patterns

For bulk inspection or review preparation:
1. save discovery output with `--out <result-file>`
2. keep JSON filtering in `--jq-file` or `ha-nova relay jq --file <result-file>`
3. iterate over the saved shortlist with native file/loop tools
4. follow selector semantics, stable ordering, and workset limits from `../ha-nova/bulk-patterns.md`

Do not rely on external `jq` pipes as the canonical path. Never call external `jq`; use `--jq`, `--jq-file`, or `ha-nova relay jq`.

## `relay jq` Usage

- Usage: `ha-nova relay jq [--file <result-file>] [-e] [-r] [--jq-file <filter-file>] '<filter>'`
- The jq filter is positional unless `--jq-file` is used.
- The single-quoted positional filter shown here is a POSIX example. On Windows/PowerShell pass the same filter with native argument quoting.
- Do not invent a `--jq` flag for `ha-nova relay jq`; that flag belongs to `ha-nova relay ws` / `ha-nova relay core`.

## Runtime Env

- Use `ha-nova relay` for all HA communication (auth + base URL resolved inside the CLI).
- Bootstrap check: `ha-nova relay health`
