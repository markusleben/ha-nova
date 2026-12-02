# Typed Verbs + MCP Adapter

Status: shipped

## 0. Problem (measured, grounded)

- Today the service-call route has to read about 18.3k words before its first tool call: the router trio (`skills/ha-nova/SKILL.md` 5,652 + `session-bootstrap.md` 1,176 + `output-rules.md` 2,636), plus `service-call/SKILL.md` (5,201), plus `indirect-actuation.md` (3,629, "Read this before previewing any call", `indirect-actuation.md:11`). The write route measures 31,945 words (`tests/skills/route-context-budget-contract.test.ts:28`).
- In Claude Code, `hooks/session-start:21-23` injects the whole router plus the bootstrap (6,828 words) into every session, before any task runs.
- The bootstrap requires `ha-nova check-update --quiet` before the first relay command (`session-bootstrap.md:8-9`). That is one extra tool call per session.
- Safety is executed by hand. Examples: tiering (`service-call/SKILL.md:99`, `indirect-actuation.md:19-31`), freezing the target list (`service-call/SKILL.md:95`), drift checks (`write-safety.md:67-82`), read-back (`write/SKILL.md:128-150`). Confirmation codes are invented by the model; the digest is "a binding discriminator, not a security boundary" (`batch-safety.md:68-73`).
- Every HA call goes through `ha-nova relay core|ws` (`cli/relay.go:85-95`). Client permission rules therefore cannot tell reads from writes.
- Skills need a shell. The Relay explicitly has "No MCP protocol" (`docs/reference/bridge-architecture.md:387`). That stays true: MCP lives in the CLI.

## 1. Goals, non-goals, metrics

Goals
1. Move deterministic safety (target resolution, tiering, freezing, drift, confirmation binding, read-back) out of prose into Go verbs in `cli/`. The Relay stays a dumb pipe (`PROJECT.md:58`).
2. Split reads from writes at the argv level, so client permission rules can allow reads and ask on writes.
3. Fast path: an ordinary action on a resolved target runs in one CLI call and is verified.
4. Offer the same verbs over `ha-nova mcp` (stdio) for clients without a shell.

Non-goals (v1)
- Events and webhooks.
- `hassio.*` App control.
- Review checks (`skills/review/checks.md` stays prose).
- Reading options for template or group config entries.
- MCP over HTTP or SSE, MCP OAuth, MCP elicitation.
- Any Relay change.
- Any cross-invocation cache.

Success metrics (token = words × 1.35, an assumption; the oracle stays the word ratchet)

| Task | Today | Target |
|---|---|---|
| "turn off the kitchen light" | 35–52k tokens, 10–12 tool calls | ≤ 8k tokens; ≤ 3 tool calls (normal case: Skill + `ha-nova call`) |
| Mandatory words, service-call route | ≈ 18.3k | ≤ 3,000 (new ratchet row) |
| Automation create (single, unambiguous) | ≈ 43k+ tokens | ≤ 25k tokens; mandatory words for the write route ≤ 15,500 |
| "unlock the front door" | prose code | exactly one extra user turn; the CLI rejects any `apply` without the minted code |

Safety invariants (each one has a Go test)
- **I1** Read verbs (`find|get|history|trace|plan`) never send a mutating request. The fake relay asserts that `/core` sees only `GET` and that `/ws` types come from a fixed read allowlist.
- **I2** A typed-tier plan never runs without its exact code.
- **I3** At `apply`, the plan is recomputed. Any hash mismatch gives exit 2 and nothing is sent. One exception: when the preview's check was cut short (`LIMIT_CUT` or `SCAN_FAILED`), the plan is replayed on exactly the reads its preview made (`cli/plan_replay.go`), after a full recompute that found no reason the preview did not say. The replay is still the confirmed plan when it asked for no read the preview never made, got an answer again to every read the preview had one to, and has the same action, tier, reasons (the budget's `LIMIT_CUT` and `SCAN_FAILED` count as one), failed reads only where the preview failed them, and basis (but which reads the budget cut), and the stored fields still make the plan's hash and its seal covers those reads; a replay that fails that is drift even with the preview's hash (`cli/plan_drift.go`, `docs/work/2026-11-03-cut-plan-drift-spec.md`). Window, phone, form, and chat plans share that check. A drift's new `say` opens with what changed.
- **I4** An unread user-authored member, a failed scan, or a limit cut is never classified below typed (`indirect-actuation.md:352-366`).
- **I5** Expanded targets (area, device, group, stored members) never take the fast path. One exception (2026-10-16): an area or device that resolves to exactly one entity of the service's own domain — no group expanded, no leaf skipped — acts on exactly what naming that entity would, so it is classified as that direct call (every other rule still applies to it, the device-sibling rule of §2.2 step 2 included). A second exception (2026-11-02, `docs/work/2026-11-02-fewer-asks-spec.md`): `light.turn_on|turn_off|toggle` on an area, or on one named Home Assistant group or Hue grouped light, that reaches lights only (at most 30, while named ids stay at 10; none without state, none on a device with a lock, alarm panel, or access cover) is classified as naming each light.
- **I6** The payload sent equals the previewed frozen `entity_id` list (`service-call/SKILL.md:95`).
- **I7** Exactly one POST per execution. No automatic retry, ever. This is stricter than `relay-api.md:590`.
- **I8** Plans are single-use and expire.
- **I9** `ha-nova relay *` behaviour is unchanged, and its existing tests stay green.

## 2. Verb set

The dispatch in `cli/main.go:65-133` gains `find get history plan call apply mcp`. `trace`, `diff` and `snapshot` already exist. Every verb accepts `--server` and `--via` like `relay` (`cli/relay.go:136-137`), and `--json` is the default output.

| Class | Verb | Syntax |
|---|---|---|
| read | find | `ha-nova find ["<phrase>"] [--domain d] [--area <area_id>] [--state <s>] [--limit 20]` (the phrase is optional when a filter narrows the list; `--state` filters by current state with one `GET /api/states` and includes entities that have a state but no registry row; its rows carry the current `state` (`by:"state"` for one without registry row) and `group:true` for a group (an `entity_id` list attribute — it counts its members again); with `--state`, disabled entities never match (they have no state). Zero hits without a phrase is `ok` with `total:0` — unless no registry row and no state has the `--domain` (a typo: `NOT_FOUND`); every search (phrase or not, with or without `--state`) includes entities that have a state but no registry row, matched on `entity_id` and `friendly_name` (no area, no aliases; `--area` excludes them) from the one session-memoized `GET /api/states`, so `call --match` and `get` candidates see them too; registry rows also match on their state's `friendly_name` (a device-named entity has no registry name); a failed states read leaves a phrase search registry-only with a `partial` notice (`--match` then adds `SCAN_FAILED`, `get` keeps `NOT_FOUND`) and never claims absence (zero hits: the read error, `--match`: `SCAN_FAILED`), while a listing fails; a state-name hit counts as a name hit for the alias fallback, and `--state` compares case-insensitively; `name` is the state's `friendly_name` when set (HA copies a user-set registry name into it verbatim, so this only replaces the `original_name` fallback, e.g. `Lock` → `Entrance Door Lock`), else the registry name; a phrase without a hit is `NOT_FOUND`) |
| read | get | `ha-nova get <entity_id> [--config] [--related] [--references]` (`--config` for automation/script/scene: resolves `unique_id` through the registry, never the slug, `relay-api.md:131-158`; a YAML or package automation/script without a UI config returns its loaded config (WS `automation/config`/`script/config` by entity_id) marked `managed: yaml` — readable, never editable through `plan write`; `--references` scans every automation/script config, Lovelace dashboard, the energy prefs, and every state's attributes for the entity, its device, and the device's other entities, including a removed entity's id — `docs/work/2026-10-16-device-replace-spec.md` §1) |
| read | history | `ha-nova history <entity_id> [--since 24h] [--until <duration ago or RFC3339>] [--logbook]` (each bound a duration ago of at most 7d or an RFC3339 time; until defaults to now, must follow since and not be in the future; since defaults to 24h before until; an explicit window without data carries a recorder-retention note; window ≤ 7d, ≤ 200 rows, summarized) |
| read | trace | unchanged (`cli/trace.go`) |
| read* | plan | `ha-nova plan call <domain.service> <targets>`, `plan write --domain automation\|script [--id <cfg_id>] --file <draft.json>`, `plan delete <automation.x\|script.x>`, `plan revert [--target <id>]`, `plan restore --snapshot <file> [--id <cfg_id>]`. Only writes a local plan file. |
| write | call | `ha-nova call <domain.service> [<entity_id>…] [--match "<phrase>"] [--area <id>] [--device <id>] [--set k=v]… [--data-file f]` |
| write | apply | `ha-nova apply --plan <id> [--confirm <code>]` |

- `--match` resolves only when exactly one non-disabled entity in the service's domain contains every phrase token. Matching is case- and diacritic-folded over `entity_id`, name and aliases (`entity-discovery/SKILL.md:80-83`). Otherwise the verb exits 5 with candidates (max 10, each with its match basis).
- `--set` values are JSON-typed when they parse (`brightness_pct=40` becomes a number). This removes payload files for the common case.
- `floor_id` and `label_id` selectors are refused (`service-call/SKILL.md:95`).

Output envelope (`schema_version` 1; fields are omitted when empty):

```json
{"schema_version":1,"verb":"call","server":"default","status":"verified","tier":"ordinary",
 "plan":{"id":"p_3fa9c1d20b7e","hash":"sha256:…","expires_at":"…Z","confirm":"none|natural|code","code":"4821"},
 "say":"Unlock “Front Door” (Hall): locked → unlocked. Nothing has run yet. This unlocks a door, so it needs a one-time code from HA NOVA. Type 4821 to unlock “Front Door” — a plain yes can't confirm this.",
 "action":{"service":"light.turn_off","entity_ids":["light.kitchen"],"data":{}},
 "resolved":[{"entity_id":"light.kitchen","name":"Kitchen","by":"exact|match|area|device|group"}],
 "deltas":[{"entity_id":"light.kitchen","field":"brightness","before":"100%","after":"0%"}],
 "members":[{"entity_id":"lock.front_door","action":"lock.unlock","via":"script.leave/sequence/2","class":"typed"}],
 "consumers":[{"automation":"automation.night","match":"will","class":"ordinary"}],
 "reasons":[{"code":"ACCESS_LOCK","entity_id":"lock.front_door"}],
 "coverage":{"complete":true,"notes":["TEMPLATES_NOT_CHECKABLE","EXPANDED_TARGET_FILTERED"],"skipped":[{"code":"EXPANDED_TARGET_FILTERED","entity_id":"light.kitchen_raw","via":"area","detail":"hidden"}]},
 "diff":["| Trigger | 07:00 | 06:30 |"],
 "verification":[{"entity_id":"light.kitchen","expect":"off","observed":"off","outcome":"verified"}],
 "notices":[{"kind":"update|relay_outdated","text":"…"}],
 "outcome_unknown":true,
 "error":{"code":"AMBIGUOUS_TARGET","message":"…","candidates":[],"next":"…"}}
```

- `deltas` are rendered by the CLI: brightness in %, units, `unavailable` and `unknown` warnings. This replaces `service-call/SKILL.md:100-118`.
- `say` (only when a plan needs confirmation; `cli/confirm_say.go`) is the user-facing confirmation text, so no agent writes its own reasons: what would happen (friendly names, a single target's deltas and warnings, a not-run/not-saved line), one plain sentence per distinct reason (a member reason names its entity and the automation, script, or group it runs through), and the ask — typed: "Reply with `<code>` to go ahead — a plain yes can't confirm this."; natural call: "Reply yes to go ahead."; natural config write/revert: `Options: apply · show yaml · cancel`. A config plan's `say` omits the what line: it closes the write card (save status, reasons, ask). The tier decides the ask, never the clauses. Wording names only what the call proves: a cover position change is "opens" only above the current position (0 is "closes"), a siren toggle follows the siren's state, a generic reset button stays unspecific, and a member clause is worded only by a step that raises that very code. A `DEVICE_ACCESS_SIBLING` clause names the entity, the access entity on its device, and what pressing, switching on, or opening it may do. A plan whose named target froze nothing asks for nothing (apply refuses it). Every drift response carries a `say`, also when the new plan is ordinary. Home Assistant strings are quoted (short state tokens excepted) and defanged: no backticks, quote marks, brackets, Markdown marks, control or invisible characters, autolinks, or `confirm` followed by a colon-like mark; at most 60 characters. A member clause names its entity, what it is, and the item it runs through; when several steps act on one entity through one item, the riskiest names it. Every code-tier clause is shown (up to eight, then counted). `apply` drops it (it would name the recompute's unsaved code) except on drift, where it describes the new plan. Skills relay it, localized with keywords and code literal, and add no reason of their own; a new reason code needs its sentence (`TestConfirmationSayCoversEveryPlanReason`).
- `diff` is the existing `renderConfigChanges` output (`cli/diff.go:22-80`), passed through verbatim.
- `outcome` uses the existing vocabulary `verified|accepted|unverified|failed` (`outcome-verification.md:48-65`).
- `notices` come from the cache-only update nudge (`cli/update_nudge.go:49-55`). They replace the separate `check-update` call.

Exit codes. 2 is reused from `snapshotExitDrift` (`cli/snapshot_store.go:81`).

| Code | Meaning |
|---|---|
| 0 | read ok, plan stored by `plan`, or executed with outcome `verified`/`accepted` |
| 1 | operational error, nothing sent (existing convention) |
| 2 | drift: recomputed plan ≠ stored plan; a new plan is returned; nothing sent |
| 3 | needs confirmation: plan stored, `tier` is `preview` or `typed` |
| 4 | refused: service owned by another skill, unsupported selector, code handoff to the UI, unsupported feature bit, plan missing/expired/server mismatch, code mismatch |
| 5 | target ambiguous, not found, or registry-disabled (`ENTITY_DISABLED`: enable it first or pick another entity) |
| 6 | sent, outcome `unverified` or `failed` |
| 7 | outcome unknown after send (existing `OUTCOME_UNKNOWN` path, `cli/relay.go:837-904`); never retry |

### 2.1 Plans, hashes, confirmation codes

- **Store.** `paths.CacheDir/plans/<id>.json`, mode 0600, written through `writeFileAtomic`. TTL 15 min, at most 20 files (pruned on write). Each plan records its server profile.
- **Hash.** `sha256(canonical JSON{kind, server, action, tier, reasons, basis})`, where `action` always carries the full operation identity: for `call` the service, frozen `entity_ids` and data; for `write`/`delete`/`revert` the operation, config domain, target config id, and endpoint path. Two plans for different targets can never share a hash.
- **Basis for `call`.** Per acted entity: `pl`, `device_class`, and `supported_features` only for locks, alarm panels, and updates (elsewhere the bits change with what a device does, e.g. a media player's app). Per frozen target: the `before` value of every data field the call sets, and the `state` only when the service changes it; an `update` target also binds `state`, `installed_version`, `latest_version`, `skipped_version`, and `in_progress` (never progress, notes, picture, or title, which a refresh rewrites). Plus the sha256 of every member and consumer config, normalized with `normalizeConfig` (`cli/diff.go:139`); the listener scan's read of every automation enters only for automations the walk then uses. Reasons enter the hash as code + entity + via only (no free-text detail); listener surpluses already show in tier and reasons, so raw listener counts are not hashed.
- **Basis for `write`/`delete`/`revert`.** The digest of the normalized current config (`"absent"` on create, which also asserts the id is unused) plus the draft digest. Revert reuses `selectUndoSnapshot` and `snapshotMatchesLive` (`cli/snapshot_store.go:197,286`).
- **Nonce.** Each plan draws a random 16-byte nonce. `id = "p_" + hex(sha256(hash ‖ nonce))[0:12]`, so a re-plan never overwrites a plan or replays its code; the hash itself stays nonce-free and is what `apply` recomputes.
- **Code** (four digits since 2026-10-17, §2.1a). Only typed-tier plans carry one. `apply` derives the expected code (and checks the plan id) from the RECOMPUTED plan and the stored nonce, never from unchecked file fields (the I3 exception uses the stored hash only after re-hashing the stored fields). After 3 mismatches the plan is discarded; that counter lives in the local plan file and guards against slips, not against anyone who can edit the file.
- **`apply` order.** First **claim the plan atomically** (`os.Rename` of `<id>.json` to `<id>.claimed-<pid>`; a failed rename means another applicant holds it → exit 4, nothing sent by this applicant; the holder may still send, so its outcome is unknown and the next step never re-plans). Then re-validate kind, schema version, and the stored request (static refusals, data keys), check expiry, server, and the frozen-target guard, then **recompute the full plan from the stored request**. If the hash changed: exit 2 with the new plan and code, and invalidate the old one. If equal: check id and tier against the recomputed plan, require the code iff the recomputed tier is typed, execute once, verify, delete the claimed file. A claim left by a crashed process is never reused (single-use, I8).
- **Honesty, stated in `docs/reference/safety.md`.** The CLI cannot tell whether a human typed the code. The code binds a confirmation to one exact plan, adds expiry and drift refusal, and moves the choice of tier out of prose. The human gates are (a) the skill rule that the code must come verbatim from a user message, and (b) client permission rules on `ha-nova apply`, which become possible now that argv separates reads from writes.

### 2.1a The one-time code from HA NOVA (2026-10-17)

Replaces `confirm:<verb>-<object>-<hex6>`: the long code was hard to type on a phone or by voice, and the human-confirmation form already showed only its last six characters.

- **Format.** Four digits, `%04d` of `uint64(identity hex[12:28]) mod 10⁴` (`cli/confirm_code.go`). The identity is `sha256(hash ‖ nonce)` with a 16-byte CSPRNG nonce per plan, so the digits are uniform (bias < 10⁻¹⁵), unpredictable without the nonce, new for every plan and re-plan, and not derivable from the plan id (which shows hex[0:12]). Binding stays where it was: `apply --plan <id>` checks only that plan's code, recomputed.
- **Accepted input.** Whitespace and invisible format characters (Unicode Cf: LRM, RLM, ZWSP) are removed, and full-width (`０-９`, CJK keyboards), Arabic-Indic, Persian, and Devanagari digits read as `0-9`. So `4821`, ` 4821 `, `48 21`, `4 8 2 1` (voice dictation, chunking), `４８２１`, `٤٨٢١` pass. Why: every mapping is digit-for-digit, so exactly one value per plan still passes and nothing is interpreted; punctuation, letters, and number words are never read. If the result is not four digits (`yes`, `4.821`, `4,821`, `four eight two one`, a six-digit pairing code, the old `confirm:` form, nothing) it can never match: no attempt is used (CLI `CODE_REQUIRED`, form cancelled), and the next step asks for only the four digits. Four wrong digits are a wrong code (`CODE_MISMATCH`, an attempt). A form answer sent as a JSON number 0-9999 reads as its four digits.
- **Unchanged.** Plan binding, 15-minute expiry, single use, 3 wrong codes discard the plan, a plain "yes" never confirms, a changed plan (drift) gets a new code, the code never comes from HA data, the form flow (`2026-10-16-mcp-human-confirmation-spec.md`).
- **Wording.** Always "one-time code from HA NOVA" toward users (`say`, skills, the form), never a bare "code" or "PIN": it must not read as an alarm or lock PIN or the six-digit pairing code. The reason sentence says "…, so it needs a four-digit one-time code from HA NOVA." (four digits, never the six-digit pairing code); `say` ends `Type 4821 to unlock “Front Door” — a plain yes can't confirm this.` (the plan's own action, so the code reads as bound to it); with forms: `Your app will ask for the four-digit one-time code from HA NOVA in a form — a plain yes can't confirm this.` (the form ask is found outside quoted names, so a name holding the same words never keeps the code visible). The form asks for the whole code, titled "One-time code from HA NOVA".
- **Codes without a CLI plan** (raw routes, batch and cleanup manifests, scene/backup/to-do deletes): the agent mints four random digits per preview or manifest — no pattern like 1234 or 1111, never digits from the preview, HA data, or an earlier code (context skill → Confirmation Tiers). Only a reply that is just the code (spaces ignored) confirms; several codes in one cleanup are typed one reply each, in manifest order. These flows were always enforced by the skill only.
- **Upgrade.** No migration: plans expire after 15 minutes. A typed plan stored with a `confirm:` code is refused by `apply` (`PLAN_EXPIRED`, "made by an earlier HA NOVA version"; re-plan) whatever is typed, and no form is shown for it.
- **Known limits.** 10⁴ values: a wrong plan's or a guessed code matches with p = 10⁻⁴ per attempt (3 attempts per plan); the guard against a model confirming by itself is unchanged (forms, or the client's approval prompt), not the code's length.

### 2.2 Deterministic tiering and consumer scan (`cli/tier*.go`)

Each step is the code form of an existing prose rule, cited per step.

1. **Resolve and expand targets.**
   - Registry list rows carry neither aliases nor `device_class` (verified on HA 2026.10.1). Aliases come from `config/entity_registry/get_entries` for the in-scope candidates (chunks of 500); every `device_class` comes from state attributes. `plan`/`call --match` always runs this alias pass before accepting a unique match; `find` only lists and reads aliases on a name miss.
   - Explicit ids and `--match` use `config/entity_registry/list_for_display` once (`ei, en, pl, di, ai`, plus `hb`/`ec` when hidden or categorized; `relay-api.md:179`). The full `config/entity_registry/list` is read only when the compact match finds nothing; aliases (`get_entries`) only when its names miss too.
   - An explicit id with no registry row (YAML entity without `unique_id`) resolves through an exact `GET /api/states/<entity_id>`. Its platform is unknown, so classification fails closed: typed when the domain is an actuator a YAML platform can define (`UNREGISTERED_ACTUATOR`; a YAML group too — an `entity_id` list attribute without a platform proves nothing, a template entity can expose one; its members are still expanded and classified), preview otherwise — never the fast path (maintainer default 2026-10-15: legacy unregistered actuators are rare, the UX cost is accepted).
   - `--area` uses `search/related` on `item_type:"area"` and takes `.data.entity`, filtered by the service domain (`service-call/SKILL.md:95`).
   - `--device` filters the compact registry by `di`, over the device and its direct child devices (child rows of `config/device_registry/list` carry `parent_device_id`; `via_device_id` is a hub link, not a child), as Home Assistant expands a device target since 2026.9; a pre-2026.8 merged device id that is no longer listed resolves to its split devices (`config/device_registry/list_composite_splits`; an older core without the command has none) and their children; stored `device_id` targets expand the same way. A stored integration-service step aimed at a device or area is typed when one of those devices carries an access entity (`DEVICE_ACCESS`), whatever entities are visible.
   - `--area`/`--device` and stored `area_id`/`device_id` service targets drop, for a core-domain service, what Home Assistant's own targeting skips (`helpers/target.py` `async_extract_referenced_entity_ids`, primary entities only; an integration resolves its targets itself): hidden entities, entities with an entity category, and for an area entities assigned to another area. An entity without a registry row is kept. When this leaves nothing, `NOT_FOUND` lists the skipped entities as candidates; otherwise `coverage.skipped` names each one left out of a `--area`/`--device` call target (stored targets drop silently) (`EXPANDED_TARGET_FILTERED`, `detail` `hidden`, `entity_category`, or `other_area`), as it names a leaf without state (`EXPANDED_TARGET_WITHOUT_STATE`). An entity the call acts on anyway (named, or a group's leaf) is never listed. A device-form step (`domain` + `type`) stays unfiltered: it acts on its own chosen entity, hidden or not.
   - Groups (`attributes.entity_id` is an array) expand to their leaves with `membership_source: attributes`.
   - Expansion always produces a frozen `entity_ids` list (I6).
2. **Classify the direct action** with a static table that mirrors `SKILL.md:99` and `service-call/SKILL.md:293-295`.
   - Cover classes `awning`, `blind`, `curtain`, `damper`, `shade`, `shutter`, `window` are non-access; every other class (garage, gate, door, custom, none) is access-capable.
   - On an access-capable entity (lock, alarm panel, access-capable cover) the table is an ALLOWLIST: only `lock.lock`, `cover.close_cover`, `alarm_arm_*`, `homeassistant.update_entity` (and `homeassistant.turn_off` where it maps to `close_cover`) stay below typed; `alarm_trigger` stays preview (disruptive). Every other service on such a target — `stop_cover`, tilt, integration services such as `zwave_js.set_value` — is typed.
   - A service of a non-core (integration) domain acts on the target's DEVICE: typed when any entity on that device itself (not its parent/child family) is access-capable (`DEVICE_ACCESS`), otherwise at least preview — targetless or not. `esphome.*`, `pyscript.*`, `netdaemon.*` are typed.
   - Device siblings (every path: direct, `--match`, expansion, group leaves, script/scene/automation members, consumers): a core-domain call that can energize an opener — `button.press` (except on a configuration or diagnostic button: ping, identify, restart; ESPHome/MQTT buttons are typed as user-authored anyway), `switch.turn_on|toggle` (also `turn_on|toggle` on a `switch_as_x` light, fan, … — it is that relay), an open-capable cover service, and their `homeassistant.*` equivalents — on an entity that is not itself access-capable, whose device also carries a lock, alarm panel, or access-capable cover (disabled ones included; an unread cover state counts), is typed (`DEVICE_ACCESS_SIBLING`). Every other call there keeps its own tier (a light on or off, a switch off, climate): before this rule they were ordinary, and a preview on a garage light or a car's climate control would be daily noise. Siblings span the device's parent/child family (a child device, `parent_device_id`, is part of its parent); a `via_device_id` hub link never counts (a hub links to every node).
   - A switch wrapped by an access-capable `switch_as_x` entity (same device, or both device-less) is typed (`SWITCH_AS_X_ACCESS`).
   - Typed: `lock.unlock|open`, `alarm_control_panel.alarm_disarm`.
   - Typed: open-capable cover services (`open_cover`, `toggle`, `set_cover_position` with position > 0, `indirect-actuation.md:327-337`) on `device_class` ∈ {garage, gate, door}. A cover with no `device_class` also goes typed (fail closed; see Q3).
   - Preview (disruptive): `homeassistant.restart|stop`, `siren.turn_on`, `alarm_trigger`.
   - Refused, with the owning skill named: the deferral table (`service-call/SKILL.md:43-59`), `hassio.*`, code-bearing locks and alarms (`service-call/SKILL.md:224-226`), unsupported feature bits (`service-call/SKILL.md:216-222`).
3. **Gate entry.**
   - The target domain is `scene|script|automation|group`.
   - The service writes a trigger source (`input_*|counter|timer|schedule|button.press`).
   - Targetless reloads.
   - `pl == "template"` (`indirect-actuation.md:93-98`).
4. **Expand stored members.**
   - Read configs with `GET /api/config/{domain}/config/<id>`. Scene and script ids come from `config/entity_registry/get`; automation ids from `attributes.id`.
   - Take the union of every branch and skip `enabled:false`.
   - Recognize `action:`, `service:` and `service_template:`, the device form (`domain` + `type`) and the shorthand `scene:` (`indirect-actuation.md:120-156`).
   - `use_blueprint` goes through `blueprint/substitute`.
   - A cycle is resolved when every node in it was read.
   - **Unresolved means typed:** a `pl:template` stored action not read in v1, user-authored `esphome` or `mqtt` buttons, `python_script|shell_command|rest_command`, templated action names, templated targets on access-capable services, a failed substitution, stored `floor_id|label_id`, YAML items without an id, any failed scan, any limit cut.
   - An unread scene on an integration platform is preview with a coverage gap, unless that platform owns a lock, alarm or access-cover entity in the registry; then it is typed (`indirect-actuation.md:296-310`).
5. **Consumer scan**, for every acted entity, including ordinary ones.
   - The scan set is every acted entity plus every group containing one (from `search/related`'s `group` list and from group states already read) and every expanded direct group target; the frozen payload stays leaves-only.
   - (a) Run `search/related` on `item_type:"entity"`, keep automations whose `triggers` subtree contains the entity id (a string match, which also catches literal template and event-data references), read those configs, expand their actions as in step 4, and classify them. The tier counts every such match; the plan's `match` only words the list (2026-10-16). `wont` (never shown) rests on the action alone: a plain state trigger on the entity whose `to`/`not_to` rejects the end state `turn_on`/`turn_off` sets on an on/off entity. `will`: such a trigger whose `to`/`not_to` filters accept a real change from the plan-time state, in an automation that is on, has no conditions, is not itself acted on by the plan, and is not reached only through a `may` consumer or a step that may not run (a `choose`/`if`/`repeat` branch, or after a condition step or a step holding a wait or stop); the verdict is kept per trigger source, so `will` rests on the source that earned it; never for a config draft (it runs later). Everything else is `may` (other trigger kinds, `attribute`, `from`/`not_from` filters, `for`, unknown or unchanged state, event listeners keep `event:<type>`). An ordinary consumer that is `wont` for every live change the plan makes to the entities it watches, and is not run explicitly (`automation.trigger`; turning it on or off is not a run), is left out of `consumers[]` together with the member rows and consumers reached only through it; one that raised the tier stays, as `may`. Because `wont` never reads live state, the shown list cannot change between preview and apply without the action changing.
   - (b) Run `GET /api/events` once. If the `call_service` listener count is above the verified baseline, or the target is a `timer`, scan all automation configs (event triggers, `event_data` filters). If enumerated listeners ≠ the live count, the run is typed (`indirect-actuation.md:197-215`). Exception: a `call_service` surplus (live > enumerated automation listeners) is the note `UNEXPLAINED_LISTENER`, because an open logbook stream adds such a listener (measured on HA 2026.10.1: a stock install has no `call_service` row, so the baseline is 0), and each automation's own `event_data` filter still decides (decision A, `docs/work/2026-11-18-0.33-spec.md` §1.2; before 0.33 it was preview). Listeners the scan attributes to automations keep their own class. Every script run and automation run (direct, stored, or consumer) also fires `script_started`/`automation_triggered`; their listeners are checked the same way. The surplus stays `UNENUMERABLE_LISTENER` (typed) when a running automation (`current` above 0, also one turned off whose run goes on) or script (on) holds a `wait_for_trigger` on that event or on a templated one, or a running script can't be read: what it does after the wait is outside the census. "Unexplained" requires that every enabled automation was read: an enabled automation without id (`YAML_NO_ID`), with an id but no stored config (`UNREAD_CONFIG`), or with a templated `event_type` (`UNENUMERABLE_LISTENER`) is typed; a templated `event_data` filter counts as matching.
   - (c) Check for consumer managers with `config_entries/get` once, plus `hassio` update entities by known slug. If one is present, the run is preview (see Q2).
   - (d) Any `pl:template` entity is a coverage note only (`indirect-actuation.md:228-233`).
6. **Tier** = the maximum over the direct class, member classes, consumer classes, unresolved items (typed), expansion (preview, except the I5 single-entity area/device case) and gaps (preview).

Caching and limits. All reads go through one `relaySession` per invocation: transport resolved once, request results memoized in memory, 8 concurrent requests, 15 s per request, 30 s overall. There is no disk cache: presence must be checked per run (`indirect-actuation.md:225`). Limits: 64 acted entities, 200 visited nodes, depth 8, 100 consumer configs, 2,000 automations in the full scan. Any cut produces `LIMIT_CUT`, which is typed. This needs a new helper because `relayWSJSONContext` reloads config and reselects transport on every call (`cli/trace_loader.go:197-212`), and `runRelayProxy` is monolithic (`cli/relay.go:341-516`). `trace` then switches to the session helper.

Reason codes (`cli/tier_rules.go`; `TestTierReasonCodesAreDocumented` pins each one here). Section names refer to `skills/ha-nova/indirect-actuation.md` unless another file is named.

| Code | Tier | Rule |
|---|---|---|
| `ACCESS_LOCK` | typed | `lock.unlock`/`lock.open`, directly or as a member (Classifying what you found) |
| `ACCESS_ALARM` | typed | `alarm_disarm` (Classifying what you found) |
| `ACCESS_COVER` | typed | open-capable cover service on a garage/gate/door `device_class` (When you cannot see the members, cover paragraph) |
| `COVER_CLASS_UNKNOWN` | typed | the same on a cover without `device_class` (Q3) |
| `DISRUPTIVE` | preview | restart/stop, `siren.turn_on`/`toggle` (also through `homeassistant.*`), `alarm_trigger` (`service-call/SKILL.md` → Safety) |
| `DISRUPTIVE` (button) | preview | `button.press`, direct or stored, on a button with `device_class` `restart`/`update`, or whose entity_id/name has a whole token restart, reboot, shutdown, poweroff, reset, or the pair shut+down / power+off (PR4 review; `buttonPressTier`) |
| `DESTRUCTIVE_BUTTON` | typed | `button.press` whose entity_id/name has a whole token factory, wipe, erase, or unpair — a factory reset wipes the device's configuration, an unpair button (TP-Link hub children) removes the device from its hub (PR4 codex review; 0.38) |
| `DEVICE_REMOVAL` | typed | an integration service that removes or unpairs a device or node (`deviceRemovalServices`: `zha.remove`, `xiaomi_aqara.remove_device`, `guardian.unpair_sensor`, `homekit.unpair`, `homekit.reset_accessory`, `insteon.delete_all_link`, `deconz.remove_orphaned_entries`, `unifi.remove_clients`), direct or stored — a delete, like raw `*/remove` |
| `HACS_INSTALL` | typed | `update.install` on an entity whose registry platform is `hacs` (or `marketplace`, Home Assistant 2026.11+, whose clause names the Marketplace): third-party code that runs in Home Assistant, like `hacs/repository/download` (chat-parity spec, Decision 3) |
| `OWNED_SERVICE` | refused | the deferral table names another skill (`service-call/SKILL.md` → Owning-Skill Deferrals) |
| `OWNED_MEMBER` | preview | a deferred service, called from its skill or stored (expanding must not downgrade the owner's gate); the §4 media and to-do services are ordinary, except where §4 keeps the preview |
| `OWNED_TYPED_MEMBER` | typed | a stored `mqtt.publish` or `hassio.*` member (owning-skill escalation) |
| `HASSIO_NOT_SUPPORTED` | refused | any direct `hassio.*` (non-goal v1) |
| `UNSUPPORTED_SELECTOR` | refused | direct `floor_id`/`label_id` |
| `CODE_REQUIRED` | refused | code-bearing lock/alarm or a `code` in the payload (`service-call/SKILL.md` → Alarm Panels And Locks) |
| `UNSUPPORTED_FEATURE` | refused | missing `supported_features` bit (same section) |
| `EXPANDED_TARGET` | preview | area, device, or group expansion (I5); not raised for the I5 single-entity area/device exception or a room's lights |
| `EXPLICIT_BATCH` | preview | more than 10 explicit ids (§4) |
| `STORED_MEMBERS` | preview | the direct target is a scene, script, or `automation.trigger` run (I5) |
| `NO_REGISTRY_ROW` | preview | a non-actuator entity without registry row (§2.2 step 1) |
| `TEMPLATE_ACTION_UNREAD` | typed | `pl: template` target; its stored action is not read in v1 (What triggers the gate) |
| `UNREGISTERED_ACTUATOR` | typed | an actuator entity (button, switch, light, fan, cover, lock, select, number, valve, climate, update, …) with a state but no registry row: a YAML template/command_line/rest/mqtt entity runs whatever its author wired, unread (rule 3); other domains without a row stay `NO_REGISTRY_ROW` (preview) |
| `USER_AUTHORED_BUTTON` | typed | `esphome`/`mqtt` button press (Expanding the members, buttons) |
| `UNREAD_COMMAND` | typed | `python_script`, `shell_command`, `rest_command`, `pyscript`, `netdaemon` services; any `command_line`, `rest`, `telnet`, `tcp`, `serial` entity (Expanding the members) |
| `TEMPLATED_ACTION` | typed | templated action name or `service_template` (When you cannot see the members) |
| `UNRESOLVED_TARGET` | typed | templated, `all`/`none`, or non-literal stored target (rule 3) |
| `STORED_SELECTOR` | typed | stored `floor_id`/`label_id` (Expanding the members) |
| `BLUEPRINT_UNRESOLVED` | typed | failed `blueprint/substitute` (Expanding the members) |
| `YAML_NO_ID` | typed | YAML item without an id whose loaded config (WS `automation/config`, `script/config` by entity_id) cannot be read either (When you cannot see the members); a readable loaded config is classified like a stored one and its digest enters the basis |
| `UNREAD_CONFIG` | typed | user-authored config readable neither through the config API nor as its loaded config (rule 3; unread cycle members) |
| `INTEGRATION_SCENE_ACCESS` | typed | unread integration scene whose platform owns a lock/alarm/access cover (When you cannot see the members) |
| `INTEGRATION_SCENE_UNREAD` | preview | unread integration scene on a platform without access entities (same section) |
| `RELOAD_UNENUMERATED` | typed | any `<domain>.reload` or `homeassistant.reload_*`; v1 proves no reload side-effect-free (Expanding the members, reloads) |
| `UNENUMERABLE_LISTENER` | typed | live listener count ≠ enumerated automation listeners (step 5b) |
| `DEVICE_ACCESS` | typed | integration service on an entity whose device has a lock, alarm panel, or access cover (step 2) |
| `DEVICE_ACCESS_SIBLING` | typed | press, switch on/toggle, or cover open on an entity whose device has a lock, alarm panel, or access cover (step 2) |
| `CONFIG_WRITE` | preview | `plan write` (create or update); typed when the config's actions reach a typed action (PR5 notes). An update that only inserts steps (triggers, conditions, mode, variables, and the live steps unchanged and in order) weighs the steps from the first inserted one to the end; any other change weighs the whole draft (#1009) |
| `CONFIG_REVERT` | preview | `plan revert` of the last verified update (PR5 notes) |
| `CONFIG_RESTORE` | preview | `plan restore` of a deleted automation/script from its pre-delete snapshot; typed when the config's actions reach a typed action (PR5 notes) |
| `CONFIG_DELETE` | typed | `plan delete`, always (PR5 notes) |
| `AREA_ASSIGN` | preview | `plan rooms` (devices into existing areas) and the `plan revert` of its undo record; the write allowlist takes exactly `config/device_registry/update` with `device_id` and `area_id` (onboarding 0.27 spec §7.6) |
| `TARGET_REQUIRED` | refused | a service whose `/api/services` entry takes a `target`, called without one, would act on every entity of its domain (PR3 notes) |
| `SERVICE_NOT_FOUND` | refused | `plan call`/`call`/`apply`: a service `/api/services` does not list, refused before targets or tier, with up to 3 real candidates in `next`; in a `plan write` draft step: a preview reason, the save is not blocked (PR3 notes) |
| `SERVICE_LIST_UNREAD` | refused | `/api/services` could not be read, so no service is proven to exist (fail closed; PR3 notes); a draft step then reads `SCAN_FAILED` |
| `RESPONSE_ONLY_SERVICE` | refused | a service that only runs with `return_response` (PR3 notes) |
| `SWITCH_AS_X_ACCESS` | typed | the switch behind an access-capable `switch_as_x` wrapper (step 2) |
| `CONSUMER_MANAGER_PRESENT` | preview | Node-RED/AppDaemon/pyscript present locally (step 5c, Q2) |
| `SCAN_FAILED` | typed | any failed read inside the traversal (Limits you imposed) |
| `LIMIT_CUT` | typed | any budget cut (Limits you imposed) |
| `TEMPLATES_NOT_CHECKABLE` | note | the instance has template entities (step 5d) |
| `UNEXPLAINED_LISTENER` | note | `call_service`, `script_started`, or `automation_triggered` listeners beyond the enumerated automations, as an open logbook adds: a listener that doesn't act; each automation's own filter still decides (step 5b; decision A, `docs/work/2026-11-18-0.33-spec.md` §1.2) |
| `HELPER_CALLS_UNREAD` | note | a YAML generic thermostat or hygrostat whose service calls couldn't be bounded from `/config` (file access off, a file changed since Home Assistant started, a count mismatch, a heater that isn't a plain switch, or template heater actions that aren't plain `turn_on`/`turn_off`) while a `call_service` listener counted: names the helper (entity) and why (detail: a fixed code, then `: <entity>: <check>` when a helper, heater, or heater target isn't quiet, naming the automation or script, MAR-262), and raises no tier (MAR-245, `docs/work/2026-11-20-yaml-helper-read-spec.md`) |
| `NO_LOCAL_CONSUMER_MANAGER` | note | none installed locally — informational, not a gap: the presence check found no Node-RED/AppDaemon/pyscript here (an external one cannot be seen) (step 5c) |
| `INTEGRATION_SERVICE` | preview | service of a non-core domain, targetless or on a device without access entities (step 2); a device removal is `DEVICE_REMOVAL` |
| `ZIGBEE_JOIN` | preview | opening a Zigbee network: `zha.permit` with a whole `duration` 1-254, or Zigbee2MQTT `permit_join` `{"time": 1-254}` in its strict shape; closing (`0`) is ordinary. The automations a join can set off are consumers (event triggers on `device_registry_updated`, `entity_registry_updated`, `state_changed`, `zha_event`; MQTT triggers on Zigbee2MQTT or discovery topics), so a typed action among them makes either typed (`docs/work/2026-11-30-radio-pairing-spec.md`, D1/D5) |
| `USER_AUTHORED_SERVICE` | typed | `esphome.*` API service defined in device YAML (rules 2 and 3) |
| `EXPANDED_TARGET_WITHOUT_STATE` | note | an area/device/group leaf has no state (disabled or not loaded) and is not frozen (step 1) |
| `EXPANDED_TARGET_FILTERED` | note | an `--area`/`--device` entity Home Assistant's own targeting skips (hidden, entity category, another area) is not frozen; `coverage.skipped` names it (step 1) |

### 2.3 Execute and verify

**Service calls.**
- Before the POST, take one best-effort snapshot of `config_entries/flow/progress` with `context.source=="reauth"`. On an upstream 500, re-read it and report `reauth_flows_opened` (`service-call/SKILL.md:239-272`).
- Exactly one `POST /api/services/<d>/<s>` with the frozen ids (I7).
- Verification polls `/api/states` with an expect table per domain and service. Transitional states (`opening`, `locking`, …) are waited out: lights up to 3 s, covers, locks and alarms up to 10 s, polling every 500 ms (`service-call/SKILL.md:130,228`).
- Stateless targets (scene, script, button) report `accepted`, except that a scene with read members is `verified` only when every member probe matches (`service-call/SKILL.md:131-132`).
- An unknown service reports `accepted`, never `verified`.

**Config writes.**
- `POST` the config, reload the domain, read it back, and compare `renderConfigChanges(draft, readback)`. `verified` requires both an empty diff **and** a successful reload; a failed or falsy reload reports `unverified` (persisted, not yet running) even when the read-back matches.
- Match the registry `unique_id` to find the real `entity_id`, then confirm the state is present (`relay-api.md:160-168`).
- Updates save to the undo stack automatically (`saveUndoSnapshotBytes`, `cli/snapshot_store.go:92`; the receipt goes into the output).
- Deletes capture the pre-delete config snapshot through Relay `/backups` (`config-snapshots.md`), then run the consumer check on their own `entity_id` (`write/SKILL.md:99`), and are typed.

## 3. Prose replaced → skill shrink (words, rough)

| File | Now | After | Replaced by |
|---|---:|---:|---|
| `hooks/session-start` injection | 6,828 | ~600 | Inject a compact index (mission, safety core, dispatch rows only). The full router moves on demand. |
| `skills/ha-nova/SKILL.md` | 5,652 | ~2,600 | Quoting Reliability (`:49-67`) only for raw-relay routes; Confirmation Tiers (`:95-104`) point to CLI `tier`; dispatch examples deduplicated |
| `skills/ha-nova/session-bootstrap.md` | 1,176 | ~250 | `notices[]` on every verb |
| `skills/ha-nova/output-rules.md` | 2,636 | ~700 core + cards on demand | Verb routes carry a 3-line result rule |
| `skills/service-call/SKILL.md` | 5,201 | ~1,600 | Flow 1–6 (`:86-135`), state-delta rules, alarm/lock gates (`:208-228`), reauth (`:239-272`) and helper patterns move to `call`/`apply`. Deferral table, events/webhooks and response services stay. |
| `skills/ha-nova/indirect-actuation.md` | 3,629 | ~3,600, off verb routes | Becomes the engine's spec. Loaded only by the prose routes (events, assist, scene test). Reason codes are pinned to its sections by a contract test. |
| `membership-resolution.md` / `consumer-discovery-preflight.md` / `outcome-verification.md` | 933 / 536 / 874 | off call route | CLI expansion, scan, verification |
| `skills/entity-discovery/SKILL.md` | 2,439 | ~1,300 | Steps 1–2, jq recreate blocks, alias, diacritics and truncation rules move to `find`/`get`. State-snapshot semantics stay. |
| `skills/ha-nova/relay-api.md` | 4,217 | ~2,900, off call/write mandatory lists | ID resolution (`:131-158`), post-write verification (`:160-168`), consumer jq (`:195-199`) |
| `skills/write/SKILL.md` | 2,727 | ~1,500 | Phase 1 resolve, 3c impact, Phase 3 apply, Phase 4 step 1 read-back, snapshot save → `plan write` + `apply` |
| `agents/resolve-agent.md` + `apply-agent.md` | 1,871 | 0 | deleted |
| `skills/ha-nova/write-safety.md` | 3,330 | ~1,900 | Drift check (`:67-82`), diff invocation, snapshot mechanics. Behavior narrative and honesty wording stay. |
| `skills/ha-nova/update-revert.md` | 494 | ~150 | `plan revert` |
| `*.jq` assets | — | kept | until the last raw-relay consumer migrates |
| `skills/review/checks.md` | 7,901 | unchanged | Optional split into a pre-write core (~3,500) only if the write route misses 25k tokens live |

Route totals after the change:
- Service-call: ~600 + 1,600 + 250 ≈ 2.5k words (≈ 3.4k tokens).
- Write: ~15.4k words (≈ 20.8k tokens) before tool I/O.

The Safety Core needs amendments, and they are linter-enforced byte for byte (`docs/reference/skill-architecture.md:611-621`, `tests/skills/skill-template-contract.test.ts`):
- Bullet 1 becomes "Preview before write, except the CLI fast path (`tier: ordinary`)".
- Bullet 6 becomes "through the `ha-nova` CLI".
- `write/SKILL.md:180` ("no MCP") must be reworded.

## 4. Fast-path decision table

| Situation (as computed by the CLI) | Tier | Behaviour | Example |
|---|---|---|---|
| One exact id or unique `--match`, ordinary action, no consumer or only ordinary fully-read consumers, coverage notes only | ordinary | execute + verify, no preview | "turn off the kitchen light", "set the hallway thermostat to 21", "lock the front door", "close the garage door" |
| Explicitly listed ids (≤ 10), each meeting the row above | ordinary | one call, per-member verification | "turn off kitchen and hallway light" |
| Area / device resolving to exactly one entity of the service's domain (I5 exception), meeting the first row | ordinary | execute + verify, like naming it | "turn off the kitchen lights" (one light there) |
| A room's lights (I5 second exception, up to 30), each meeting the first row | ordinary | one call, per-light verification | "lights off in the kitchen" |
| From its owning skill: media play/pause/stop/next/previous, source, mute, a moderate volume change (ends ≤ 0.8 and rises ≤ 0.3 from a known level), to-do add/update; not on a device with a lock, alarm panel, or access cover, a `universal` or `media_player_template` player, a player grouped with another, or a stored volume step | ordinary | execute + verify | "pause the music", "add milk to the shopping list" |
| Helper / trigger-source write whose consumers are all read and ordinary | ordinary | execute; consumers listed in the result | "turn on guest mode" (an automation answers with lights) |
| Area / device with several entities, group, generic `homeassistant.*` over an area/device, stored-member run (scene, script, `automation.trigger`) | preview | exit 3 → user "yes" → `apply` | "everything off in the kitchen", "activate Movie Night", "run the bedtime script" |
| Disruptive service; unread integration-owned member; consumer manager present (Q2) | preview | exit 3 → natural confirm → `apply` | "restart Home Assistant", Hue scene |
| Config create/update/revert | preview | `plan write` shows `diff` → `apply` | "create an automation …" |
| Ambiguous or zero match | — | exit 5, one question | "turn off the light" (12 lights) |
| Unlock/open lock, alarm disarm, access-cover open (or cover without `device_class`), button press / switch on / cover open on a device that also has a lock, alarm panel, or access cover, any member or consumer reaching these, any unresolved user-authored item or limit cut, delete | typed | exit 3 with `code` → user types it → `apply --confirm` | "unlock the front door", "run leave-home" (script unlocks), "delete automation X" |
| Owned service, floor/label selector, code-required alarm/lock, missing feature bit | refused | exit 4 + owner/handoff | `mqtt.publish` → `ha-nova:mqtt` |

## 5. MCP adapter: `ha-nova mcp`

- **Transport.** stdio, newline-delimited JSON-RPC 2.0. Methods: `initialize`, `tools/list|call`, `prompts/list|get`, `resources/list|read`. Hand-rolled on stdlib, about 400 LOC; this follows the dependency rule (`AGENTS.md:13`). The official Go SDK is the fallback if the protocol surface grows.
- **In-process.** Tools call the same verb functions. No subprocess.
- **Auth.** The server reuses `loadConfig` + `selectRelayTransport` (paired device credential from the OS store, `cli/relay_transport.go:75-112`). No new credential. A locked keyring returns a tool error with `ha-nova setup`, and no secure-storage UI is shown (`docs/reference/safety.md` ForbidUI row).
- **Server selection.** `ha-nova mcp --server <name>` or the `HA_NOVA_SERVER` env var in the client config.
- **Update notices.** Results carry the verbs' `notices[]`; `ha_trace` gets the same notices (cached update notice, Relay version header of its own call) plus `server`. The instructions tell the model to tell the user each kind once per session in plain words. `next_step` adds a plain-language hint for `relay_outdated` and `update` only (`undo` is never hinted). Session = one `ha-nova mcp` process; memory is in-process only. A notice counts as told once its hint is emitted in a result, whether or not the model relays it. `update` is keyed by kind (one HA NOVA install for every profile); `relay_outdated` by kind + server profile (each profile has its own Relay).

| Tool | Verb | readOnlyHint | destructiveHint | idempotentHint |
|---|---|---|---|---|
| `ha_find` | find | true | false | true |
| `ha_get` | get | true | false | true |
| `ha_history` | history | true | false | true |
| `ha_trace` | trace | true | false | true |
| `ha_read` | raw `core GET` / `ws` from the read allowlist (same as I1) | true | false | true |
| `ha_plan` | plan `call\|write\|delete\|revert\|restore\|raw` (raw writes: tier ≥ preview, DELETE or `*/delete` = typed) | true | false | false |
| `ha_call` | call | false | false | false |
| `ha_apply` | apply | false | true | false |

- **Typed confirmation over MCP (two steps).** `ha_call` or `ha_plan` returns `status: needs_confirmation`, a text preview and `code`. The tool-result text says: show the preview, ask the user to type the code, then call `ha_apply` with `plan_id` and the user's exact `confirm_code`. `ha_apply` checks it exactly as the CLI does (§2.1); a client that shows confirmation forms gets no code and the human types it into the form instead (`2026-10-16-mcp-human-confirmation-spec.md`). The `initialize.instructions` field (~150 words) carries the safety core, including "never pass a code the user did not type".
- **Prompts and resources.** Prompts expose `ha-nova` plus each `skills/<name>/SKILL.md` as `ha-nova-<name>`, read from the installed bundle via `resolveSourceRoot` (`cli/install_source.go:44`). Each prompt gets an ~80-word preamble that maps `ha-nova <verb>` to its tool, and `ha-nova relay …` to `ha_read` or `ha_plan kind=raw`. Resources expose `ha-nova://skills/<path>.md` for shared references, read on demand.
- **Out of scope for v1.** HTTP, SSE and streamable transports; remote access; MCP OAuth; elicitation (added later: `2026-10-16-mcp-human-confirmation-spec.md`); sampling; subscriptions; writing client MCP configs automatically (docs carry the JSON snippet instead).

## 6. Delivery: stacked PRs (≤ ~800 prod LOC each)

Every PR is release-bound because it contains Go code. PR2, PR3 and PR5 are high-risk (`AGENTS.md:18`) and get adversarial subagents before opening (`AGENTS.md:46`).

**PR1 (~650 LOC): `relaySession` + envelope + `find` / `get` / `history`, plus `notices`.**
- Oracle: Go tests with the existing fake relay (`setupTraceRelayTest`, `cli/trace_test.go:186`):
  - truncation counts are exact
  - alias fallback runs only after a compact-registry miss
  - diacritic folding
  - `get --config` never resolves by slug
  - I1 allowlist asserted
- E2E: `scripts/e2e/disposable-ha/run.sh` writes `demo:` into the fresh config (`run.sh:41-43` currently starts empty), builds the CLI, configures it with `setup --service --relay-url --relay-token` (`cli/command_setup.go:34-35`), and asserts that `ha-nova find "bed light"` returns `light.bed_light`.

**PR2 (~800 LOC): tier engine + `plan call` (read-only).**
- Oracle: table-driven golden cases, one per rule in `indirect-actuation.md`:
  - template light
  - disabled unlock step
  - device-form unlock
  - shorthand scene
  - `use_blueprint`
  - read cycle vs unread cycle
  - depth cut
  - `call_service` listener surplus
  - garage `set_cover_position: 10`
  - integration scene on a lock-owning platform
  - YAML automation without id
- A contract test pins every reason code to a section heading of that doc.
- E2E: on the disposable HA, measure the baseline `call_service` listener count. This is the blocking verification for §2.2 step 5b.

**PR3 (~600 LOC): `call` + `apply` for services (store, hash, code, expiry, drift, verify, reauth, exit codes).**
- Oracle: Go tests for I2, I3, I6, I7 (one POST even on timeout) and I8 (including two concurrent `apply` processes on one plan: exactly one sends).
- E2E, demo platform:
  - `call light.turn_off light.bed_light` gives exit 0 `verified` in one invocation
  - `call lock.unlock lock.front_door` gives exit 3 typed
  - `apply` with a wrong code gives exit 4
  - a state change between plan and apply gives exit 2
  - the right code gives `verified`

**PR4 (skills + hook; ~50 LOC Go): migrate service-call and entity-discovery.**
- Session-start index, bootstrap via notices, output-rules split, Safety Core amendment, `safety.md` rows.
- Oracle: add a `service-call` row to `route-context-budget-contract.test.ts` (≤ 3,000 words); skill-template test updated.
- Behavioral e2e: a Codex scenario "turn off the bed light" in `tests/fixtures/review-scenarios/scenarios.json` must contain `ha-nova call` and forbid `relay core`.

**PR5 (~700 LOC): `plan write|delete|revert` + `apply` config path.**
- Oracle: Go tests for drift on an external edit (normalized compare), read-back mismatch reported as `unverified`, an undo receipt on update, a pre-delete snapshot, and delete typed-only.
- E2E: create an automation, edit it through raw relay, then `apply` the stale plan gives exit 2.

**PR6 (skills only): migrate write.**
- Delete the agents, shrink `write-safety.md` and `update-revert.md`, lower the write ratchet to ≤ 15,500. Add the `checks.md` split only if live runs exceed 25k tokens.
- Oracle: ratchet plus the existing write contract tests.

**PR7 (~600 LOC): `ha-nova mcp`.**
- Oracle: a Go test drives the server over pipes: `initialize` → `tools/list` (exact annotations) → `ha_call` typed → `ha_apply` with a wrong code, then the right code, against the fake relay.
- E2E: a scripted stdio client in `run.sh` calls `ha_call` on `light.bed_light` and expects `verified`.

**Backward compatibility.**
- `ha-nova relay health|ws|core|files|backups|jq|version` is untouched (`cli/relay.go:75-110`), so unmigrated skills keep working through every PR.
- The `.jq` assets stay until no skill references them.
- Verbs carry `schema_version` and `--help`.
- Skills and CLI ship in one bundle, so no skew rule is needed beyond dev-sync.
- The `relay` line stays in `printUsage` (`cli/main.go:207`).

## 7. Risks and open questions

Risks
- **The tier engine becomes a single point of truth.** Mitigations: fail-closed defaults, golden cases per prose rule, reason codes pinned to the doc, adversarial review.
- **Wrong target on the fast path through `--match`.** Mitigations: unique match within the domain only, the result echoes the resolved name, ambiguity exits 5.
- **The model can confirm a code on its own** (§2.1). The documented gate is a client permission rule on `apply`; over MCP, a client that shows confirmation forms takes the code from the human instead (`2026-10-16-mcp-human-confirmation-spec.md`).
- **Latency over the Cloud transport** when the full automation scan triggers. Bounded at 30 s; a cut goes typed.
- **v1 UX regressions.** `pl:template` targets go typed, and Hue-style scenes go preview.
- **Known limit: unfiltered `state_changed` listeners.** An automation with an event trigger on `state_changed` (no entity filter) consumes every state change, but neither `search/related` nor the per-type listener check discovers it: core keeps its own `state_changed` listeners, so no baseline separates them. The prose has the same gap. A plan does not see such an automation.
- **Known limit: physically wired openers.** A plain switch or relay wired to a door opener, with no `switch_as_x` wrapper or access `device_class`, is indistinguishable from a lamp switch and stays ordinary.
- **Public guarantees change.** `docs/reference/safety.md:16` ("Nothing is written before you see a preview"), README, and the conventions in `AGENTS.md:100` and `PROJECT.md:58-59`. The README change goes only into the release-prep PR (`AGENTS.md:96`); the "What To Watch" note goes into the release-body draft (for 0.28.0, archived as `docs/archive/work/0.28.0-release-body.md`).

Decisions (maintainer, 2026-10-14)
- **Q1 → yes.** Consumer hits whose actions are fully read and ordinary keep the fast path; the result lists them.
- **Q2 → preview.** A present but unreadable consumer manager (Node-RED, AppDaemon) puts ordinary device control at preview, with a coverage note.
- **Q3 → typed.** An open-capable cover without `device_class` is typed (fail closed).
- **Call-service surplus → preview** (maintainer default 2026-10-14, analogous to Q2), replaced on 2026-11-18 by decision A (`docs/work/2026-11-18-0.33-spec.md` §1.2): an unexplained surplus on `call_service`, `script_started`, or `automation_triggered` is the note `UNEXPLAINED_LISTENER`; a surplus listener the full scan attributes to an automation reaching a typed action stays typed.
- **ESPHome/MQTT entities stay ordinary** (maintainer default 2026-10-14). Only their buttons are user-authored typed; switches, lights, and covers are real devices, and escalating them would put every zigbee2mqtt switch on typed.
- **Q4 → change with an explicit exception.** Public wording: "Unambiguous everyday actions run immediately and are verified afterwards; everything else shows a preview first; locks, gates, alarm, and deletes need a code." `docs/reference/safety.md` and the Safety Core change with PR4; README only in the release-prep PR.

PR7 implementation notes
- `ha-nova mcp` is dual-era (MCP revision `2026-07-28` and its backward-compatibility rules): a request whose `_meta` carries `io.modelcontextprotocol/protocolVersion` `2026-07-28` (plus `clientCapabilities`) is served statelessly; any other version gets `UnsupportedProtocolVersionError` (`-32022`, listing the supported versions); `server/discover` is implemented; every result carries `resultType: "complete"` and `_meta` serverInfo. An `initialize` request selects legacy semantics for the process, answering the client's revision when it is `2025-11-25`, `2025-06-18`, `2025-03-26`, or `2024-11-05`, else `2025-11-25`. A request with neither is `-32602`. Notifications never get a reply; batches are `-32600`.
- Tools run the CLI verbs in process with stdout/stderr captured; the process's own stdout is reserved for JSON-RPC (everything else is redirected to stderr). Every argument is schema-checked (required, known, typed) and becomes `--flag=value` or a pattern-checked positional, so no argument can turn into a flag; data and drafts travel as 0600 temp files with their bytes intact. `isError` is set for every exit ≠ 0 except 3 (needs confirmation); a needs-confirmation result is preceded by guidance that the code must come from the user.
- Prompts are `skills/<name>/SKILL.md` of the installed bundle (`resolveSourceRoot`) behind a short tool-mapping preamble; resources are the other `.md` files under `skills/`, and `resources/read` serves only a URI from that list (no path is ever built from the URI).
- Annotations follow the §5 table; `openWorldHint` is false for every tool (one bounded Home Assistant, not the open web).
- Review round: `server/discover` and `-32022` name only `2026-07-28` (legacy revisions only via `initialize`, which no longer offers `2025-03-26` because that revision requires batches). Cacheable results carry `ttlMs: 0, cacheScope: "public"`; `resources/templates/list` answers an empty list; a legacy `resources/read` miss is `-32002`. Ids must be strings or numbers; a readable id is echoed on invalid requests.
- The envelope itself carries `next_step` (needs confirmation, drift, Relay errors), so clients that read only `structuredContent` see the same guidance as the text. Invalid tool arguments are tool errors (`INVALID_ARGUMENTS`); an unknown tool stays `-32602`.
- `mcp --server` pins every call (the verbs get `--server`, so `apply` refuses another server's plan); process-wide selection is restored after each call. `ha_read` core reads only the skills' read surfaces; the shared read check (`checkReadOnlyRequest`) denies webhook, hassio, proxy/stream, and backup paths on the decoded, normalized path for every read verb.
- The one-time code comes from identity hex [12:28], which the plan id does not show. A client that shows confirmation forms (elicitation) never sees the code: `ha_apply` asks the human for it in a form (`docs/work/2026-10-16-mcp-human-confirmation-spec.md`); a client without forms still gets the code in the tool result, and there the human gate is the client's approval prompt for `ha_apply`. `ha_plan kind=raw` (§5 table) is intentionally not implemented in v1.

PR6 implementation notes
- `skills/write/SKILL.md` runs on `ha-nova find|get` and `ha-nova plan write|delete|revert` + `apply`; the resolve/apply agent templates are deleted. The skill drafts, runs the pre-write checks and the 3c/3d preflights, shows the plan's `diff`, reasons, members, and consumers, and reviews after `apply`; read-back, reload, verification, the pre-delete snapshot, and the undo checkpoint are the CLI's.
- Mandatory write route (single item): bootstrap, output-rules core + cards, write, payload-schemas, best-practices, write-safety, smallest-solution, and the core `skills/review/checks.md`; the router joins only for multi-step work (own ratchet row). `checks.md` was split: Evidence Boundaries and the SC/D/HX/TS families moved to the on-demand `skills/review/checks-extended.md` (always read on the review route); the per-skill recovery matrix moved from `write-safety.md` to `skills/ha-nova/recovery-coverage.md`.
- Batch and cross-family deletes of automations/scripts list one CLI code per item (the CLI binds a code to one delete; the agent never passes a code the user did not type), capped at 10 because the plan store keeps 20 plans for 15 minutes.
- Open (CLI): `plan write` is an upsert by id with no create intent, so a create draft that carries an existing `id` (or `--id`) plans an update. The skill guards it (a create never carries an id; a create plan whose diff shows a before side stops), but a `--create` flag that forces the unused-id check would close it in code.
- Helper checkpoints share the undo stack; `plan revert` refuses one with `REVERT_UNSUPPORTED` naming `ha-nova:helper`, whose manual path lives in `skills/ha-nova/update-revert.md`.

PR5 implementation notes
- `plan write --domain automation|script [--id] --file` keeps the draft's bytes exactly (whitespace removed, key order untouched) — Home Assistant evaluates `variables`, `trigger_variables`, and script `fields` top-down, so the POSTed body is the body given; a revert restores the checkpoint's bytes the same way. Ids: automations take `--id`, the draft's `id`, or a minted millisecond id like the HA UI (must be unused); scripts take `--id` or a key derived from the alias (`^[a-z0-9_]+$`), never a minted number, and a script draft carries no `id`. A 404 config whose id a YAML/package item owns in the registry is refused (`CONFIG_NOT_UI_MANAGED`), never created over. The plan carries `diff` (`renderConfigChanges(current, draft)` plus order rows for those maps) and walks the draft's actions with the tier engine, so a write that makes an automation unlock a door is typed.
- `plan delete <automation.x|script.x>` resolves the config id from the entity (never the slug), is always typed, and lists what references the entity (`search/related` automation/script/scene) as consumers.
- `plan revert [--target] [--domain]` uses this server's checkpoints (records carry `server`; untagged legacy records stay eligible, the drift check compares them with this server's live config); automation/script `update` checkpoints only. When the live config no longer matches the stored post-write read-back (`snapshotMatchesLive`), it plans nothing and exits 2 (`REVERT_DRIFT`).
- The action hash covers op, domain, config id, endpoint path, and body; the basis holds the normalized live-config digest plus the key order of order-semantic maps (`absent` on create), the draft digest, member config digests, and acted entities. Cosmetic key order elsewhere and HA bookkeeping keys never drift; a reorder of `variables`/`fields` does.
- `apply` keeps the call rules (claim, re-validation, recompute, code from the recomputed plan, single use). Execution: (delete only) a pre-delete snapshot of the raw live config through Relay `/backups` (`auto-<entity-slug>`); a failed snapshot deletes nothing, marks the plan, and hands it back — only then is `--no-snapshot` accepted (exit 4 otherwise). Then exactly one `POST`/`DELETE /api/config/<domain>/config/<id>`, one reload (`automation.reload` scoped to `{"id": <config id>}`, as Home Assistant's own config hook does; `script.reload` in full), and the read-back. A write is `verified` only when the read-back equals the body (content and semantic order), the reload barrier succeeded, and the registry `unique_id` maps to an entity that is not `unavailable`; a delete when config and entity are gone (a delete answered 400/404 because the item was already gone is verified with a note).
- `plan restore --snapshot <file> [--id <cfg_id>]` undoes a delete in one call; a delete result whose snapshot was taken and whose DELETE got an answer names it in `restore` (`ha-nova plan restore --snapshot <file> --id <cfg_id> --server <name>`: the snapshot lives in that server's Relay; over MCP, pinned to one server, `ha_plan` kind `restore` with `snapshot` and `id`). The plan loads the file once through Relay `/backups` `load` (the read allowlist admits exactly that action for `automations/`/`scripts/` files), takes the domain from the file's category, and uses the snapshot's bytes as the draft (whitespace removed, key order kept). An automation snapshot must carry an `id` (and match `--id` when given); a script snapshot must carry none and needs `--id`, since the snapshot name keeps only the entity slug. A mismatch is `SNAPSHOT_MISMATCH` (exit 4), a missing file `SNAPSHOT_NOT_FOUND` (exit 5), an unreadable one `SNAPSHOT_CORRUPT` (exit 1). The plan is a create under that id: an existing id is `CONFIG_ID_IN_USE` at plan time and again at apply (the recompute reads the live config), a registry row without UI config is `CONFIG_NOT_UI_MANAGED`. Tier, diff, reasons, and verification are `plan write`'s; apply writes the planned body and never re-reads the snapshot. Known limits: the Relay stores snapshots as parsed JSON, so the restore gets what it stored, not the original bytes: integer-like object keys in JavaScript's numeric order, numbers re-serialized (`1.10` → `1.1`, integers beyond 2^53 rounded). A script snapshot is bound to its key only by `--id` (the file name keeps the entity slug); a wrong key can only create a new script, never overwrite. The snapshot holds the config, not the entity-registry entry: area, labels, or a name override come back only as far as Home Assistant restores a re-created entity.
- Checkpoints follow `update-revert.md`: an update — a revert included — saves its checkpoint on any 2xx write and on an unknown outcome (expected-after = the read-back, else the body), and the output carries `before_config` whenever the update may have landed. So a saved-but-unverified update stays revertible, and a second revert reverts the revert.
- The write allowlist (`checkWriteRequest`) grows to exactly these: config `POST`/`DELETE` for automation/script, service `POST` (reload included), and a `/backups` `save` in categories `automations`/`scripts` with an `auto-` name. Read verbs keep I1.
- One comparator (`configChanges`: normalized content plus the order of `variables`/`trigger_variables`/`fields`) serves the plan diff, the read-back check, the revert guard (`snapshotMatchesLive`), `ha-nova snapshot verify`, and `ha-nova diff`; the drift digest hashes the same two parts.
- Registry-disabled automations/scripts have no state: `plan delete` resolves their config id from the registry `unique_id`, and a write to one verifies on the read-back plus the registry row (noted as disabled, not running).
- `ha-nova snapshot show|verify` select by server like `plan revert` (`--server`, else the default profile; untagged legacy records stay eligible, newest per domain+target wins), and `--list` shows each record's server.

PR3 implementation notes
- `call` executes only ordinary plans and never stores them; every other tier is stored and exits 3. `apply` on a preview plan is the confirmation step itself (the skill obtains the natural confirmation first); typed plans need `--confirm`, a missing code is refused without counting as a mismatch.
- The only write is `relaySession.postService` (core `POST /api/services/<d>/<s>`, 30 s, no retry); `read()` keeps refusing it (I1). Relay 4xx before upstream → exit 1 (nothing sent); transport errors, redirects, Relay 5xx, unreadable replies → exit 7 with status `unverified` and `outcome_unknown: true` (the status stays in the verified|accepted|unverified|failed vocabulary). Upstream HA 400/404/422 (proven rejection) → exit 6 `failed`, no probes; any other upstream ≥ 400 (e.g. 500) → probes run, exit 6 `unverified`; a 500 adds `reauth_flows_opened` — only flows of a target's config entry, or of its integration when that has exactly one entry — from one re-read 2 s later. The pre-call reauth snapshot is bounded to 5 s.
- Apply order: peek (server only) → session → atomic claim → kind/version/request re-validation → expiry/server/empty-target guard → recompute (exit 2 stores the new plan, the claimed file is deleted) → id/tier/code from the recomputed plan → one POST → verify → delete. A claimed plan is never reused; a wrong code below three attempts releases it.
- Response-only services (`calendar.get_events`, `todo.get_items`, `weather.get_forecasts`, and any service `/api/services` lists with `response.optional: false`) are refused (`RESPONSE_ONLY_SERVICE`).
- Service existence: every call plan first checks `/api/services`. A service it does not list is refused before targets or tier (`SERVICE_NOT_FOUND`, exit 4, nothing stored), so an invented name never reaches a confirmation; `error.next` names up to 3 real candidates: for reset/restart wording the target device's buttons naming the same operation (never a destructive one the name lacks) (`button.press on <id>`), then the domain's own services. An unreadable list refuses every call (`SERVICE_LIST_UNREAD`). A `plan write` draft step calling an unlisted service only adds a `SERVICE_NOT_FOUND` reason (Home Assistant saves such configs; the step fails when it runs); members of stored configs a call reaches are not checked.
- Targetless calls: a service whose `/api/services` entry has a `target` is refused without named targets (`TARGET_REQUIRED`, exit 4, nothing stored), except `script.<id>` and `scene.apply`. Genuinely targetless services keep their tiering. A request that named targets but froze none is refused on both `call` and `apply` (`UNRESOLVED_TARGET`).
- Fields whose value is the entity state (`option` on select/input_select, `value` on number/input_number/text/input_text, `hvac_mode` on climate) are read from the state — one function for verification, the drift basis, and deltas — so a change during confirmation drifts (exit 2).
- A Relay that never answers in the invocation (connection refused, DNS, TLS, timeout before any reply) is an operational error: exit 1 `RELAY_ERROR` with the usual connect or Cloud wording, nothing planned or stored, and `apply` releases its claim. `SCAN_FAILED` (typed) stays for failures after the Relay answered at least once, and for upstream Home Assistant errors.
- Verification renews the read budget after the POST and bounds every read by what is left of its window. Probes check the state and every data field the call sets (brightness within rounding, color temperature, percentage, positions, temperatures, modes, select/number/text values, `rgb_color`); text compares literally, numbers numerically. A field without a probe downgrades the target to `accepted`. Scenes probe every member reached through the Via chain (groups included) with the stored state and its known attributes. A cover, valve, lock, or alarm panel still in a transitional state when its window closes is `accepted` with a note.

PR2 implementation defaults (fail closed; open for maintainer review)
- `call_service` baseline is the named constant `callServiceListenerBaseline` = 0 until the disposable-HA E2E measures it. A core listener that is never enumerated then reads as `UNENUMERABLE_LISTENER` (typed).
- Any non-literal stored target (templated, `all`/`none`) is typed, not only on access-capable services (rule 3).
- Every reload is typed (`RELOAD_UNENUMERATED`); v1 does not enumerate any reload's effect set.
- `alarm_trigger` on an alarm panel stays preview (disruptive, grants no access) inside the access allowlist.
- A trigger targeted by `area_id`/`floor_id`/`label_id`/`device_id` (or a templated target) counts as a consumer match.
- A failed read during target resolution is a typed gap (exit 3); a selector that resolves to nothing because its read failed is `UNRESOLVED_TARGET`, and PR3 `apply` must never execute a plan whose request named targets but froze none.
- A present consumer manager is preview for every target, trigger sources included (Q2 wording), although the prose escalates trigger sources further.
- `call_service` listeners ignore `event_data` filters: every enumerated listener counts as a consumer of the run (over-approximation). Since MAR-127 (0.29) a listener counts only when its literal `event_data` domain and service can match the run's calls, and every listener counts when those can't be bounded (`cli/tier_callset.go`).
- PR6 follow-up landed in the same PR: `plan write --create` refuses an existing config id (`CONFIG_ID_IN_USE`) and an `id` inside an automation draft, so a copied automation can never overwrite its original; the write skill passes `--create` on every create.
