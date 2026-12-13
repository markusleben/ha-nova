# HA NOVA Skill Architecture

## Overview

HA NOVA uses a flat skill layout with one context skill and 34 independent sub-skills under `skills/`.

The repo skill tree is the single source of truth. Client installers adapt that same tree to each client's packaging rules:
- Claude: plugin marketplace payload
- Codex / OpenCode: nested skill tree
- Google Antigravity: flat copied skill directories
- Hermes: namespaced nested copied skill tree with directory names aligned to installed skill IDs

Installed skill tree:
```
skills/
  ha-nova/SKILL.md              (context skill — stable top-level entrypoint)
  ha-nova/session-bootstrap.md  (shared first-use update contract)
  ha-nova/index.md              (compact dispatch index — the Claude Code hook injects it; other clients read it on demand)
  ha-nova/relay-api.md          (reference doc)
  ha-nova/best-practices.md     (reference doc)
  ha-nova/payload-schemas.md    (reference doc)
  ha-nova/helper-schemas.md     (reference doc — helper type payloads)
  ha-nova/output-rules.md       (reference doc — shared user-facing output rules, core)
  ha-nova/output-cards.md       (reference doc — on-demand cards, report/list shapes, findings)
  ha-nova/config-body-filter.jq (shared jq asset — canonical REST config-body extractor)
  ha-nova/bulk-patterns.md      (reference doc — bulk selectors, workset, aggregate audit rules, dead-reference sweep via `ha-nova get --dead-references`)
  ha-nova/template-guidelines.md (reference doc — when to use templates vs native primitives)
  ha-nova/safe-refactoring.md   (reference doc — rename, rename scheme for many entities, delete, orphan cleanup workflows)
  ha-nova/automation-patterns.md (reference doc — native HA constructs vs templates)
  ha-nova/one-shot-automations.md (reference doc — self-disabling one-shots, deadline expiry, duration requests)
  ha-nova/write-safety.md       (reference doc — pre-write diff + durable update-revert; SSOT for write/ + helper/)
  ha-nova/batch-safety.md       (reference doc — scoped batch manifest for destructive multi-target operations)
  ha-nova/grouped-change-set.md (reference doc — one confirmation for a fully previewed non-destructive change set)
  ha-nova/config-snapshots.md   (reference doc — targeted config-snapshot capture/restore on the relay blob store)
  ha-nova/input-capability-preflight.md (reference doc — verify input-device gestures before planning a remap)
  ha-nova/consumer-discovery-preflight.md (reference doc — find an input's consumers before repurposing it)
  read/SKILL.md                         (ha-nova:read — automation/script list/get/trace)
  write/SKILL.md                        (ha-nova:write — automation/script create/update/delete)
  helper/SKILL.md                       (ha-nova:helper — helper CRUD: list/read/create/update/delete)
  integration-setup/SKILL.md            (ha-nova:integration-setup — integration lifecycle, subentries, reauth and credential recovery)
  dashboard/SKILL.md                    (ha-nova:dashboard — storage dashboards, Lovelace resources, card operations)
  scene/SKILL.md                        (ha-nova:scene — storage-scene list/read/create/update/delete)
  organize/SKILL.md                     (ha-nova:organize — areas/floors/labels/categories/entity+device metadata)
  organize/display-fields.md            (on-demand — entity icon, "Show as", display precision/unit; area labels and sensors)
  device/SKILL.md                       (ha-nova:device — replace, onboard, retire a device; re-point its consumers)
  migrate/SKILL.md                      (ha-nova:migrate — rules from Node-RED, Homey, SmartThings, Hubitat, openHAB, legacy YAML into native config; soak, then retire)
  migrate/source-mappings.md            (reference doc — per-source export steps, concept tables, traps)
  history/SKILL.md                      (ha-nova:history — bounded history/logbook/statistics reads)
  health/SKILL.md                       (ha-nova:health — home status, repairs, system health; ignore or fix a repair)
  home-map/SKILL.md                     (ha-nova:home-map — exact home inventory, where-used, whole-home audit, first look via `ha-nova map`)
  calendar/SKILL.md                     (ha-nova:calendar — bounded calendar reads and single-event writes)
  hacs/SKILL.md                         (ha-nova:hacs — HACS package lifecycle: registration, download, update, uninstall, migration)
  todo/SKILL.md                         (ha-nova:todo — to-do list items + Local To-do lifecycle)
  backup/SKILL.md                       (ha-nova:backup — backup status/create/inspect/delete, automatic settings; restore and the encryption key stay in HA UI)
  updates/SKILL.md                      (ha-nova:updates — pending updates, release notes, feature-gated installs)
  energy/SKILL.md                       (ha-nova:energy — energy analysis + gated source/device config)
  energy/energy-reference.md            (reference doc — prefs schemas, KPI formulas, analysis recipes)
  maintenance/SKILL.md                  (ha-nova:maintenance — statistics repair and import, recorder purge, registry cleanup)
  maintenance/maintenance-reference.md  (reference doc — issue matrix, repair payloads, orphan gates)
  review/SKILL.md                       (ha-nova:review — config quality review + collision scan)
  entity-discovery/SKILL.md             (ha-nova:entity-discovery — entity lookup)
  entity-discovery/computed-answers.md  (on-demand — averages, totals, highest/lowest over current states by one template render)
  service-call/SKILL.md                 (ha-nova:service-call — services through `ha-nova call`/`apply`, alarm/lock runtime control)
  service-call/raw-routes.md            (on-demand — response services, App/host control, config check before a restart, refused event/webhook routes, full deferral table)
  fallback/SKILL.md                     (ha-nova:fallback — mandatory fallback for relay-ready features)
  onboarding/SKILL.md                   (ha-nova:onboarding — onboarding + diagnostics)
  diagnose/SKILL.md                     (ha-nova:diagnose — failure root-cause: traces, logs, bounded windows)
  media/SKILL.md                        (ha-nova:media — media player control, browsing, grouping, TTS announce)
  notify/SKILL.md                       (ha-nova:notify — notify targets, mobile-app sends, persistent notifications)
  camera/SKILL.md                       (ha-nova:camera — snapshots the agent can look at, stream URLs, record)
  mqtt/SKILL.md                         (ha-nova:mqtt — bounded topic windows, discovery/debug info, guarded publish)
  assist/SKILL.md                       (ha-nova:assist — utterance testing, pipelines, voice exposure, engine inventory)
  admin/SKILL.md                        (ha-nova:admin — persons, zones, tags, user accounts, settings, Labs, analytics)
  yaml-config/SKILL.md                  (ha-nova:yaml-config — YAML-only configuration through opt-in file access)
  esphome/SKILL.md                      (ha-nova:esphome — explain, check, and edit ESPHome device YAML in /config/esphome/; compile and flash stay external)
  esphome/esphome-checks.md             (reference doc — required blocks, removed keys, pin rules, device-breaking edits, each with its source)
  external-sources/SKILL.md             (ha-nova:external-sources — read-only queries against InfluxDB and friends)
```

## Discovery Model

The canonical skill entrypoints remain `skills/*/SKILL.md`.

- Claude loads HA NOVA through the installed plugin marketplace payload.
- Codex and OpenCode load the nested `ha-nova` skill tree directly.
- Google Antigravity receives flat copied skill directories because it only supports one skill level.
- Antigravity sub-skills are installed with namespaced identifiers such as `ha-nova-entity-discovery` so the flat folder names and activation names stay aligned.
- Hermes receives a nested copied `ha-nova` bundle under `~/.hermes/skills/ha-nova`, with namespaced sub-skill directories such as `ha-nova-entity-discovery/` whose directory names and frontmatter names stay identical.

The context skill (`ha-nova`) stays the stable entrypoint; sub-skills remain independently discoverable by description and naming.

## Claude Session Hook

`hooks/` ships in the release bundle and in every Claude plugin root: release snapshots under `~/.config/ha-nova/claude-marketplace/releases/vX.Y.Z`, dev-synced installs, and a marketplace added straight from GitHub. On each Claude Code session start, `hooks/session-start` injects `skills/ha-nova/index.md` and `session-bootstrap.md`, runs a Relay probe (0.5 s to connect, 2 s at most), and starts `check-update` and (on `startup` only) `doctor --auto-repair` in the background, fully detached. It finds `ha-nova` on PATH, else at the installer's fixed path (`~/.local/bin/ha-nova`; on Windows under Git Bash, `%LOCALAPPDATA%\Programs\ha-nova\ha-nova.exe`), and then tells the agent that full path. No CLI found: it injects the files only. On native Windows, Claude Code runs it only with Git Bash (without it, hooks run in PowerShell and this one does nothing); setup and `ha-nova doctor` say when Git Bash is missing. Other clients have no session hook; they route by skill descriptions and read `index.md` on demand. The flat local staged marketplace layout stays a repo-local development tool only.

## Execution Model

Every skill runs inline in the main thread. Deterministic multi-call work —
target resolution, tiering, drift checks, writes, read-back and load
verification — lives in the typed CLI verbs (`ha-nova find|get|plan|call|apply`),
not in agent templates.

Current mapping:

| Skill | Execution | Why |
|-------|-------|-----|
| read | inline | 1-2 calls, direct output |
| write | inline + CLI | `find`/`get` resolve; `plan write|delete|revert` + `apply` write, wait until Home Assistant loaded it, and verify the read-back |
| helper | inline | response-driven relay flows, direct preview/confirm loop, no agent-only normalization requirement |
| integration-setup | inline | response-driven config flows with direct preview/confirm and HA UI handoff for secrets/external steps |
| dashboard | inline | read → merge → preview → full-save → readback verify, all user-facing |
| scene | inline | 2-4 calls, flat entities payload, read → merge → preview → full-save → readback verify |
| organize | inline + CLI | field-level registry mutations with direct preview/readback; a Rename Scheme pass is one `plan raw` + `apply` |
| device | inline + CLI | `get --references` scans; `plan write` + `apply` re-point; every other family hands off to its owner |
| migrate | inline + CLI | the agent reads the export; `find`/`get` map; `plan write`/`plan call` + `apply` in one group per source rule; helpers and YAML hand off |
| history | inline | read-only bounded timeline lookups |
| health | inline | status aggregation, best-effort diagnostics; previewed repair ignore; a repair fix is typed at its start and each step, unless a reviewed declared step lowers it |
| home-map | inline + CLI | `ha-nova map` computes every count; the skill renders and hands fixes to owning skills |
| calendar | inline | bounded REST reads plus feature-gated service/WS event writes |
| todo | inline | service-based item CRUD with feature gate, single-step list flow |
| backup | inline | WS status/generate/delete with initiation-vs-completion polling |
| updates | inline | entity-based overview, feature-gated install with entity-poll verification |
| energy | inline | statistics-based analysis, prefs read → merge → preview → full-save → validate verify |
| maintenance | inline | grouped issue triage, code-gated destructive repairs with per-item verification |
| review | inline + CLI | analysis is client-side, relay calls are reads only; `get --dead-references` sweeps every automation and script |
| entity-discovery | inline | 1-2 calls, search + return |
| service-call | inline | direct preview/confirm; any listener scan stays read-only and user-facing |
| fallback | inline | research + web search + experimental relay calls (write-guarded) |
| onboarding | inline | diagnostics only |
| diagnose | inline | evidence gathering + reasoning, one gated debug escalation |
| media | inline | feature-gated service calls with state read-back |
| notify | inline | target discovery + one previewed send |
| camera | inline | one binary fetch, feature-gated services |
| mqtt | inline | one bounded window or one guarded publish |
| assist | inline | read/test flows plus full-object pipeline writes |
| admin | inline | registry-style writes with impact advisory and hard user guards |
| yaml-config | inline | read -> File-Change Preview -> write -> check_config -> reload -> verify |
| esphome | inline + CLI | read -> check -> File-Change Preview -> snapshot + drift check -> write (no check_config/reload) -> external compile/flash -> `find`/`get --references` verify |
| external-sources | inline | read-only, and the query does not go through the relay |


## Write Architecture

`ha-nova:write` uses a five-phase flow on the typed verbs:

1. Resolve — `ha-nova find` / `ha-nova get --config` (config id from the
   registry `unique_id`, never the slug); best-practice cache status.
2. Preview + Decide — build the full draft, run the pre-write checks and the
   update impact advisory (`ha-nova get --related`), then `ha-nova plan write`
   (`plan delete`, `plan revert`): the plan carries the CLI `diff`, the tier,
   and its reasons (a draft that would unlock a door is typed; a delete is
   always typed and lists its consumers). Lead the preview with the verbatim
   diff; full YAML only when asked. Pre-preview wording authorizes draft
   and preview only; a changed draft needs a new plan.
3. Apply + Verify — `ha-nova apply --plan <id>` re-plans (exit 2 on drift),
   takes the pre-delete config snapshot, sends the body byte-exactly once
   (no reload of its own: Home Assistant reloads after a save, and its
   delete hook stops a deleted item), and verifies the read-back (content and the order of
   `variables`/`trigger_variables`/`fields`), that Home Assistant loaded
   it (read-only), and the live entity.
4. Review (inline, never `ha-nova:review`) — post-write checks, collision
   scan; findings are advisory. An update lands on the per-server undo stack
   automatically (`revert` → `plan revert`); creates clean up through the
   delete flow; a delete's result names its one-call undo (`plan restore`).
5. Test offer — `skills/ha-nova/test-run.md`.

## Config Snapshot Architecture

The `ha-nova` context skill owns generic config snapshot listing and deletion
through `skills/ha-nova/config-snapshots.md`; restore delegates to the skill
that owns the captured Home Assistant item because restore fidelity and write
verification are family-specific. Exact multi-file deletion is the sole
context-owned destructive batch family: `config-snapshots`, capped at 20,
sequential, fail-fast, and verified per blob. The Relay remains an opaque blob
store and gains no Home Assistant business logic.

## Read Architecture

`ha-nova:read` is intentionally direct/low-overhead:
- no subagent dispatch for routine reads
- `/ws config/entity_registry/list_for_display` for list operations
- `/core` config reads for single-item get operations
- one blocking question only if target ambiguity remains
- multi-target scope is inventory-only; use the shared bulk selector rules from `skills/ha-nova/bulk-patterns.md`
- room/area bulk resolution is area-first: resolve the area, then use `search/related` on the area response object instead of assuming compact-registry `ai` is populated
- do not dump full YAML for many targets in one response

## Dashboard Architecture

`ha-nova:dashboard` owns safe storage-dashboard work:
- list dashboards
- read one dashboard config
- list Lovelace resources
- inspect dashboard structure (views, cards, badges, header cards)
- create a storage dashboard shell
- update dashboard metadata
- create/update/delete Lovelace resources
- build whole dashboards and views; add/reorder/delete views; add/update/move/delete cards; installed custom cards
- broken-card sweep (`ha-nova get --dashboards`, read-only)
- delete a storage dashboard

Content writes, creates, and deletes go through `ha-nova plan write|delete|revert --domain dashboard` + `ha-nova apply` (view/card diff, snapshot before every save, drift check, one save, read-back verify, revert); the CLI refuses new unknown entities and YAML dashboards.

Write contract:
- resolve `dashboard_id`, `url_path`, and `mode` through `lovelace/dashboards/list`
- only `mode=storage` may be created/updated/deleted here
- metadata changes go through `lovelace/dashboards/create|update|delete`
- metadata update sends `dashboard_id` plus only changed metadata fields: `title`, `icon`, `show_in_sidebar`, `require_admin`
- `dashboard_id` is the mutation identifier for `update|delete`; `url_path` is the config identifier for `lovelace/config|save`
- resource CRUD goes through `lovelace/resources|create|update|delete`
- content edits always read the current full config first
- merge in memory; the draft is the full config
- custom card types only when their resource is installed; options from the card's documentation or existing usage

Still excluded:
- non-storage dashboard writes/deletes
- energy dashboard preferences

## Organize Architecture

`ha-nova:organize` owns metadata-first Home Assistant organization:
- areas / floors / labels / categories CRUD
- entity registry metadata updates
- entity category assignment/removal by scope
- device registry metadata updates
- integration-supported device deletion (HA 2026.9+, typed raw plan; snapshot and consumer preview first)

Mutation rules:
- exact target resolution first
- every `config/category_registry/*` call includes the exact `scope`
- rich metadata stays first-class:
  - areas: `floor_id`, `icon`, `picture`, `aliases`, `labels`, `temperature_entity_id`, `humidity_entity_id`
  - floors: `level`, `icon`, `aliases`
  - labels: `color`, `icon`, `description`
  - categories: `icon`
- entity/device label updates may replace, add, remove, or clear labels
- field-level preview before write
- destructive area/floor/label/category delete requires impact preview + one-time code
- read back the changed registry fields after every mutation

Still excluded:
- entity removal
- device categories do not exist; offer entity categories instead
- zones / persons / tags

## Device Architecture

`ha-nova:device` owns the device lifecycle: swap (re-point everything that
names an old device to its replacement), onboard, and retire.
- one read-only scan per device: `ha-nova get <entity_id> --references`
  (automation/script configs, Lovelace dashboards, energy prefs, state
  attributes; entity ids, registry ids, the device id, a phone's notify
  service), with `not_scanned` and `not_covered` named
- path choice: the entity_id takeover (old device removed first, new entity
  renamed to the old id: history and statistics continue) or a consumer
  rewrite; device-level references and notify services are rewritten either way
- writes it owns: automation/script re-points through `plan write` + `apply`
  (grouped, at most 5 per group for the undo store, CLI tiers) and takeover
  renames (organize rules; typed for access-capable entities or typed
  consumers); every other family hands off to its owning skill
- device removal goes to `organize` (HA 2026.9+) or the Home Assistant UI

## Migrate Architecture

`ha-nova:migrate` translates rules from Node-RED, Homey, SmartThings, Hubitat,
openHAB, and legacy HA YAML into native config. Expertise only: no verb, no
importer — the agent reads the export the user gives.
- per source rule: a behaviour list (the acceptance checklist) before any
  draft; entities mapped through `ha-nova find`/`get`; the smallest design
  that meets every line (an installed blueprint only when its
  `blueprint/substitute` expansion does); unmappable parts named
- writes: one grouped change set per source rule — automation/script creates
  through `plan write` + `apply`, the old HA automation's `automation.turn_off`
  through `plan call`; helpers via `ha-nova:helper`, YAML via
  `ha-nova:yaml-config`; CLI tiers stand
- soak: new item on, old rule disabled; check-ins read traces and the
  logbook; the old rule is deleted (HA: typed delete flow with snapshot;
  elsewhere: the user) only once every behaviour line is proven
- legacy syntax-only modernization: an in-place update group, `revert` kept,
  no soak

## History Architecture

`ha-nova:history` is a bounded read-only timeline skill:
- entity history via `/api/history/period`
- human-readable timeline via `/api/logbook`
- long-term trends via `recorder/statistics_during_period`
- summary-first answers

Rules:
- always use a bounded time window
- prefer concise summaries over raw dumps
- reject or narrow oversized requests

## Health Architecture

`ha-nova:health` reports home status and owns repair ignore and fix flows:
- repairs/deprecation issues through `repairs/list_issues`
- integration setup/load status through `config_entries/get`
- system health through generic bounded WS event collection for `system_health/info`
- config/components through `/api/config` and `/api/components`
- unavailable/unknown and low-battery summaries through `/api/states`

Rules:
- `repairs/ignore_issue` hides or restores one listed issue via a previewed raw plan; it never fixes it
- one fixable repair at a time through the existing live-schema flow loop; deletion/removal repairs raise the raw item to typed
- no restart/reload/service calls
- check `ha-nova relay health` and skip `system_health/info` when the relay is below the enforced floor (`min_relay_version`)
- summarize by source and bind conclusions to evidence
- keep Home Status table-first and cause-oriented: overall state + visible Detail×Privacy modes (default `Explained + Private`), prioritized actions, sanitized integration reasons (#440)
- label unavailable/unknown totals as entity-state counts, never device/problem counts
- when availability states exist, best-effort join full entity/device registries and config entries for restored/current, integration, config-entry-state, and device-attribution coverage
- use one finding ledger across Entities and Integrations; a failed entry owns its joined impact once under Integrations ("associated states" wording)
- assign every raw availability row to exactly one of six categories (sum equals the raw total); render groups under the Explained budget of 50 entity-detail rows (1-10 full detail, 11-50 five examples, >50 summarized) — in `Private` mode friendly names and sanitized config-entry titles are legitimate output (exact entity IDs only for a missing or shared name, or on request), while `Shareable`/`Aggregate` hide identity; secrets, addresses, and hosts stay out in every mode
- report known device-registry records plus entity-state row coverage, never an inferred exact device total
- aggregate and cap privacy-safe device-subcluster sizes independently of integration attribution; device IDs remain hidden tie-breakers only
- treat setup/unload progress as context, and only the explicit config-entry failure set as attention
- when availability rows exist, missing entity/device registry sources make coverage limited and are named separately
- treat availability classification as context only; it never changes overall status without an existing attention source
- deprioritize noisy/stateless domains (`button`, `event`, `scene`, `stt`) for attention while retaining their contextualized counts
- localize output slot headings and labels; keep HA state values literal when used as evidence

## HACS Architecture

`ha-nova:hacs` owns the HACS package lifecycle end to end — registration,
download/install, update, redownload, uninstall, and custom-integration
migration:
- a pinned, schema-guarded WS command map for the supported HACS major line;
  capability detection reads `hacs/info` first and fails closed with the
  HACS-UI pointer on an unrecognized schema — never guessed commands, never
  `.storage` edits, never a transport outside the Relay
- registration, downloaded files, and config entries are three distinct
  lifecycle objects, named as such in output
- a Relay timeout is an UNKNOWN outcome: bounded reconcile loops re-read
  HACS/HA API state over a settle window; non-idempotent mutations never
  auto-retry
- every uninstall/removal runs HACS-specific consumer discovery first
  (search/related plus, for frontend packages, Lovelace resources and
  storage dashboards; template consumers disclosed as unscanned)
- migrations require a CURRENT completed full HA Backup before the first
  destructive step; config entries sit outside config snapshots
- verification is category-appropriate (integration manifest/config-entry
  state vs. frontend resource registration vs. theme version) and
  distinguishes INSTALLED from ACTIVE (restart pending)
- update ownership: `update.*` entity flows stay in `ha-nova:updates`; this
  skill owns what the entity flow cannot do
- Home Assistant 2026.11+ builds HACS in as the Marketplace and removes
  `hacs/*`: the gate falls through to `marketplace/info`, and the skill then
  reads the Marketplace inventory, installs and uninstalls as typed plans
  (accepting the Marketplace warning for HA NOVA's user first, as a plan of
  its own), and gives the Home Assistant steps for everything else (never a
  "HACS is missing" answer)

## Calendar Architecture

`ha-nova:calendar` owns bounded calendar reads and single-event writes:
- list calendars through `/api/calendars`
- read events through `/api/calendars/{entity_id}?start=<timestamp>&end=<timestamp>`
- create through `calendar.create_event`; update/delete through WS `calendar/event/update|delete`
- capability gates use `supported_features` bits 1/2/4 before create/delete/update
- update/delete identity is `(uid, recurrence_id)`; recurring scope is one occurrence (`""`) or this-and-future (`THISANDFUTURE`)
- update merges into the stored event: omitted optional fields keep their value, an empty string clears description/location, and recurrence cannot be removed by an update (ending a series is a this-and-future delete)
- this-and-future changes only summary/description/location: the local calendar ignores a new end there and can lose occurrences on a time or rule change

Rules:
- default to the next 7 days
- always use a bounded event window
- resolve ambiguous calendar names before querying events
- create/update use natural bound confirmation; delete uses the one-time code
- drift-check immediately before the write; verify through bounded REST read-back and never auto-retry a write
- recurring creation goes through WS `calendar/event/create` with an `rrule` (`calendar.create_event` has no recurrence field); verification re-reads the window and reports the pre-expanded instances as one series

## Integration Setup Architecture
`ha-nova:integration-setup` owns UI-configurable integration add/remove, subentries, entry options/reconfigure through the standard config-entry flows, entry reload, pending reauthentication flows, and invalid-credential recovery when no reauth flow is pending:
- add starts through REST `POST /api/config/config_entries/flow` after resolving an exact handler from `/api/config/config_entries/flow_handlers`
- options/reconfigure follow the live-schema preflight contract: options via `POST /api/config/config_entries/options/flow` with the entry as handler, reconfigure via a config-flow start carrying `entry_id`; reconfigure verification requires the same `entry_id` to persist with no new entry created
- entry reload previews the disruption (setup re-runs, entities drop briefly) and reports the entry's actual post-reload state; entry remove belongs to integration-setup with owned devices/entities and consumers previewed before a typed raw plan; enable/disable (`config_entries/disable`, refused for an entry with a lock, alarm panel, or access cover), rename and system options (`config_entries/update`), and ignoring a discovery (`config_entries/ignore_flow`) run as one-item raw plans
- subentry list/rename/delete and live-schema add/reconfigure flows use that same owner and machinery; deletes are typed, title edits previewed; flow starts and deletion reuse the parent entry's access-target refusal
- reauthentication continues an existing `context.source == "reauth"` flow discovered through WS `config_entries/flow/progress`; it never synthesizes a reauth flow
- credential recovery (no reauth pending) previews and reloads the exact config entry, then re-reads flow progress and continues the reauth handoff, or fails closed to the HA UI
- menu/form steps use only the live response schema and require a preview-bound confirmation before each submit
- credential-requiring, external/OAuth, or progress add steps started through the Relay are canceled and restarted in the Home Assistant UI; user-started flows are omitted from `config_entries/flow/progress`, and the Relay cannot supply the frontend-origin header
- credential-requiring, external/OAuth, or progress steps on pre-existing reauth flows hand off to the matching Home Assistant UI card; secrets never enter chat and the reauth flow stays preserved
- config-entry existence/state is primary verification evidence; linked devices/entities are secondary
- agent-created canceled add flows are deleted; Home Assistant-created reauth flows are preserved

## Service Call Architecture

`ha-nova:service-call` runs entity service calls through the typed verbs `ha-nova call` / `ha-nova apply`: the CLI resolves and freezes targets, computes the tier (ordinary runs at once and is verified; preview needs natural confirmation; typed needs the user's own confirmation — window or phone, else the one-time code), refuses owned services unless `--skill <owner>` names the calling skill, sends exactly one request, and verifies. Response services use `--response`; App/host control uses `--skill ha-nova:service-call` (on-demand `skills/service-call/raw-routes.md`). It owns ordinary HA service calls plus two guarded runtime families:
- alarm-panel runtime services with feature bits 1/2/4/8/16/32
- lock runtime services, with `lock.open` gated by feature bit 1

Raw event firing (`POST /api/events/{event_type}`, WS `fire_event`), webhook calls (`/api/webhook/*`, WS `webhook/*`), and every raw service POST are refused by the CLI (`cli/relay_raw_guard.go`, exit 4; `docs/work/2026-10-17-confirmation-hardening-spec.md`). Raw writes are deny-by-default: a skill that needs a new raw write adds it to `cli/relay_raw_allow.go` with a one-line reason, and only if it cannot act on a device. Running an automation on purpose goes through `ha-nova call automation.trigger`, tiered by what it runs.

Alarm/lock rules:
- inspect the exact state and `supported_features` immediately before preview
- codes/PINs never enter chat or Relay payloads; alarm arming hands off whenever `code_arm_required` is true, while other code-bearing actions use `code_format`
- unlocking/opening a lock and disarming an alarm use the typed high-consequence confirmation
- security-state verification is transition-aware and never auto-retries

## Review Architecture

`ha-nova:review` is a self-contained read-only reviewer:
- Config quality: safety (S-01..S-03), reliability (R-01..R-32), performance (P-01..P-05), style (M-01..M-05; M-04 retired, moved to R-20), script-specific (F-01..F-09), helper-specific (H-01..H-15), scene (SC-01..SC-07), dashboard (D-01..D-07), cross-item (HX-01..HX-05), YAML sensors (TS-01..TS-07)
- `R-25` is pasted-YAML only (legacy template platform syntax, removed in HA 2026.6); `M-05` is a modernize advisory for pre-2024.10 automation keys
- Collision scan: `search/related` on top 3 target entities
- Conflict analysis: 3-step test (polarity → temporal → guard conditions)
- Explorative questions: standalone automation/script reviews add a gated edge-case pass for complex behavior
- Suggestion synthesis: standalone single-target review splits uncertainty into **Questions to consider** and keeps only confident recommendations in **Suggestions**
- Remove/simplify ideas pass a design-intent gate before they can become confident suggestions
- Confident suggestions are ranked by intervention depth: fix existing → simplify existing → extend existing → add new
- User-facing review text never shows internal rule codes; findings use a short descriptive title plus `Why` and `Fix`, and clean states stay generic
- `R-17` is intra-config only; collision scan stays cross-item conflict work, not overwrite/rebound detection
- `R-18` is same-mapping only; it checks a sibling variable used above its declaration inside one `variables:` block, not cross-scope references
- `R-19` is branch-structure reachability only; it covers direct `trigger.id` checks in a terminal bare `else` after entity-state `if` / `elif` guards, without intent inference
- `R-23` catches boolean-like templates compared to string boolean literals such as `"True"` / `"False"`
- `R-24` is a low-severity capacity-source advisory when a capacity-like variable reads `available_energy`
- Known safe/problem pattern matching from `skills/review/checks.md`
- resolved targets `== 1`: stable 8-section single-target output (`Review target`, `Findings`, `Collision check`, `Conflicts`, `Questions to consider`, `Suggestions`, `Summary`, `Instant help`)
- resolved targets `> 1`: switch to aggregate multi-target mode automatically, materialize and trim the current workset before any per-item reads, audit max 5 items in stable order, aggregate findings by pattern, and report `matched / audited / remaining`
- bulk mode disables Quick-Fix; it stays strictly read-only
- post-write review stays compact and keeps the advisory-only `Findings` / `Collision check` / `Advisory` structure

## Helper Architecture

`ha-nova:helper` now has two explicit helper families:

- **Storage-based family**
  - Types: `input_boolean`, `input_number`, `input_text`, `input_select`, `input_datetime`, `input_button`, `counter`, `timer`, `schedule`
  - Transport: WS (`{type}/create`, `{type}/update`, `{type}/delete`)
  - Identity: `{type}_id` from `{type}/list`, not entity_id
  - Write verify: `{type}/list`
  - Review: H-01..H-11 helper-specific checks + collision scan via `search/related`
  - No domain reload needed

- **Config-entry family**
  - Types: `utility_meter`, `derivative`, `integration`, `min_max`, `threshold`, `tod`, `statistics`, `group`, `history_stats`, `template`, `generic_thermostat`, `switch_as_x`, `trend`, `random`, `filter`, `generic_hygrostat`
  - Read/list: WS `config_entries/get` + WS `config/entity_registry/list`
  - Readback: current editable options snapshot when `supports_options: true`; metadata-only fallback otherwise
  - Mutation transport: relay `/core`
  - Create: config-entry flow loop, including menu/form step iteration
  - Update: options-flow loop with required-field carry-forward from the current editable options snapshot
  - Identity: `entry_id` is canonical; linked `entity_id` values are derived only
  - Write verify: config-entry layer first for identity/existence, reopened editable options snapshot for field-level update verification
  - Review: minimal config-entry post-write contract (plus H-12/H-13/H-15 where readable), not H-01..H-11
  - `group` remains menu-driven; end-to-end support is proven for the `sensor` subtype, and other subtypes must stay anchored to the live step schema instead of guessed fields

## Diagnose Architecture

`ha-nova:diagnose` is the failure-root-cause skill (read-only apart from one gated mutation):
- traces first (`ha-nova trace latest <entity_id> --json`, plus `trace list` / `trace get`) for automation/script symptoms
- no log lines (`/api/error_log`, Supervisor logs, and `system_log/list` in any other shape are refused): `system_log/list` alone answers log facts (counts and times per integration and level, `cli/log_facts.go`); the user reads the few lines that matter on Settings > System > Logs
- bounded logbook/history windows around the incident (default ±30 min)
- `POST /api/template` to probe suspect conditions against live state
- WS `diagnostics/list` + `/api/diagnostics/config_entry/<entry_id>` when an integration is the suspect

Rules:
- starts from a concrete symptom; current-status questions go to `ha-nova:health`, plain timelines to `ha-nova:history`
- recency honesty: error/system logs only reach back to the last Core restart
- the single mutation is a temporary `logger.set_level` debug escalation — preview, confirm, and always schedule the reset in the same interaction
- conclusions bind to evidence (trace step, log line, state sequence); otherwise present ranked hypotheses plus the deciding probe
- fixes hand off to `ha-nova:write` / `ha-nova:helper` / `ha-nova:service-call`

## Media Architecture

`ha-nova:media` owns media player work:
- `supported_features` bitmask gate BEFORE any action (browse 131072, grouping 524288, stop 4096, select source 2048, ...) — the full MediaPlayerEntityFeature table lives in the skill
- transport/volume/source via `media_player.*` services; verify by re-reading the entity state
- browsing: WS `media_player/browse_media` (player library) and `media_source/browse_media` + `media_source/resolve_media` (HA media sources); `media_content_type` and `media_content_id` are a pair
- grouping via `media_player.join|unjoin`, verified through `group_members`
- TTS announce via `tts.speak` (+ WS `tts/engine/list`), with the legacy `tts.*_say` fallback named explicitly

Rules: never invent a `media_content_id`; volume jumps and announcements are disruptive side effects and need an explicit confirmation.

## Notify Architecture

`ha-nova:notify` owns notification delivery:
- two surfaces, explicitly disambiguated: notify ENTITIES (`notify.send_message`) for plain messages and UI groups; legacy `notify.mobile_app_<device>` services for everything with a `data` payload (actionable buttons, tag replace/clear, sticky, channel/importance, url, image)
- discovery from `/api/services` (notify domain) plus the entity registry — never guess a device name
- persistent notifications via WS `persistent_notification/get` + `persistent_notification.create|dismiss`
- honesty: a 200 means Home Assistant accepted the send, never that the phone displayed it
- actionable callbacks are out of reach (they arrive as `mobile_app_notification_action` events, which need a subscription): hand off to `ha-nova:write` for the automation pattern

## Camera Architecture

`ha-nova:camera` owns camera access and is the first consumer of the relay's binary path (guaranteed at the enforced relay floor, `version.json` → `min_relay_version`):
- frames via `GET /api/camera_proxy/<entity_id>` with `--out-binary` ONLY (`--out`/`--jq` would write the JSON envelope instead of an image)
- stream URL via WS `camera/stream` (needs the STREAM feature bit)
- `camera.snapshot` / `camera.record` write on the HA host and need `allowlist_external_dirs` — previewed and confirmed
- frames are private data: client-private scratch only, never the workspace, and no claim about image content beyond what the frame shows

## MQTT Architecture

`ha-nova:mqtt` owns MQTT work and is the first consumer of envelope window mode (guaranteed at the enforced relay floor):
- listening is a bounded WINDOW (`mqtt/subscribe` inside `collect_events` with `on_limit: "return"`), never a stream; the relay unsubscribes when it closes
- an empty window is a real answer ("nothing published"), reported as one — an `UPSTREAM_WS_TIMEOUT` (subscription never established) is a different finding
- discovery/debug via WS `mqtt/device/debug_info` (device_id from the registry, never guessed)
- publishing is guarded: retained messages and command/`set` topics take the one-time code, because they persist on the broker or actuate hardware

## Assist Architecture

`ha-nova:assist` owns Home Assistant's voice assistant:
- utterance testing through `ha-nova call conversation.process --skill ha-nova:assist --response` — the flagship capability, and a LIVE command: it executes what it understands, so the CLI always puts it on the typed tier
- pipelines via WS `assist_pipeline/pipeline/*` (update resends every settings field addressed by `pipeline_id`; delete is code-gated because a satellite may depend on it)
- voice exposure via WS `homeassistant/expose_entity[/list]`
- engine inventories: `tts/engine/list`, `stt/engine/list`, `conversation/agent/list`, `wake_word/info`
- `assist_pipeline/run` stays out of reach: it is an audio subscription, not request/response

## Admin Architecture

`ha-nova:admin` owns persons, zones, tags, user accounts, general settings, Labs features (`labs/update`, typed), and analytics sharing (`analytics/preferences`, previewed):
- persons/zones/tags via WS `person/*`, `zone/*`, `tag/*` (updates resend every mutable field, addressed by the `*_id` key)
- zones are presence infrastructure: every zone change runs `search/related` first and names the automations that depend on it, in the preview
- users via WS `config/auth/*` — the strictest writes in HA NOVA: owner, system-generated, and the relay's own account are refused outright; everything else needs the one-time code
- passwords and auth providers stay in the Home Assistant UI on purpose

## YAML Config Architecture

`ha-nova:yaml-config` owns configuration that has no API, through the relay's opt-in file access (probed once, not version-gated):
- read -> File-Change Preview (effect sentences + the changed section only, never a unified diff) -> confirm -> `write_file` (automatic `.bak`) -> `POST /api/config/core/check_config` -> targeted reload -> verify the entity in `/api/states`
- an invalid `check_config` restores the `.bak` BEFORE reporting, and never reloads
- whole-file replacement: never write a file that was not read first
- when `file_access` is off (the default), the skill degrades to producing the exact YAML block plus the two commands to apply it — a fully supported path, not a failure
- HA NOVA's own additions live in `/config/ha_nova/`, included once from `configuration.yaml`

## ESPHome Architecture

`ha-nova:esphome` reads, explains, checks, and edits ESPHome device YAML in
`/config/esphome/` through the same opt-in `relay files` path. Expertise only:
no verb, no relay change.
- checks come from `skills/esphome/esphome-checks.md`, each with its
  esphome.io or changelog source; anything else is not asserted from memory
- edits reuse yaml-config's read-before-write, `yaml` snapshot, drift check,
  and `.bak`; never Home Assistant's `check_config` or a reload
- secrets: the relay refuses every `secrets.yaml`; inline credential values
  are masked in every shown YAML and never written by the skill
- compile, flash, and logs stay in the ESPHome Device Builder App or CLI; the
  skill verifies the device's entities afterwards with `find`/`get --references`

## External Sources Architecture

`ha-nova:external-sources` covers data Home Assistant writes out but cannot read back (InfluxDB is the case that matters):
- the relay is NOT the transport: it cannot reach other hosts by design, so the query goes out with the client's own HTTP tooling
- credentials come from the user's environment (`HANOVA_INFLUXDB_*`), never from chat
- read-only by contract: no INSERT/DELETE/DDL is ever constructed
- the premise is corrected first: the `influxdb` integration is write-only from Home Assistant's side
- the durable fix for a recurring query is an `influxdb` sensor via `ha-nova:yaml-config`

## Fallback Architecture

`ha-nova:fallback` is the mandatory safety fallback for HA features without a dedicated skill:
- Blueprints belong to write; integration removal belongs to integration-setup; device deletion belongs to organize
- Three-tier capability map: Covered (redirect to existing skill), Relay-Ready (experimental relay calls), External (web search)
- All inline, no agents — research + web search + experimental relay calls
- Safety: all experimental relay calls follow Write Safety by Endpoint Type guardrails (full-overwrite, field-level replace, merge, delete)

## Dev Installer Contract

The remaining shell-adjacent scripts are a development/compatibility surface, not a second product lifecycle.

Active dev helpers:
- `scripts/onboarding/install-local-skills.sh`
- `scripts/onboarding/bin/ha-nova`
- `scripts/dev-sync.sh`

Rules for this helper family:
- no end-user installer contract
- no product lifecycle logic beyond runtime discovery and forwarding
- no Git/network self-update flow
- keep behavior narrow: local skill refresh, local cache refresh, runtime forwarding, or pre-Go compatibility only

`scripts/onboarding/install-local-skills.sh` is the main repo-local installer helper.
`npm run dev:sync` / `scripts/dev-sync.sh` is the canonical repo-local refresh helper once a local install already exists.

It handles repo-local skill refreshes for development and validation:
- source skill tree: `skills/` (repo-local, flat layout)
- client-specific install strategies:
  - **Claude Code:** for repo-local development only, stages a local marketplace root under `~/.config/ha-nova/claude-marketplace`, registers it with `claude plugin marketplace add`, then installs/reinstalls `ha-nova@ha-nova`
  - **Codex** (the `codex` command, the IDE extension, and Codex in the desktop app, which all read `~/.agents/skills`): symlink on Unix, copy fallback on Windows at `~/.agents/skills/ha-nova`; `ha-nova setup` (for Codex or Antigravity) also moves HA NOVA's own old flat `ha-nova-*` copies there into `~/.config/ha-nova/backups/codex-legacy-<time>/`
  - **OpenCode:** symlink on Unix, copy fallback on Windows at `~/.config/opencode/skills/ha-nova`
  - **Google Antigravity:** Flat copy `~/.gemini/config/skills/ha-nova/SKILL.md` plus `~/.gemini/config/skills/ha-nova-*/SKILL.md` sub-skills (1-level limit), with namespaced sub-skill names matching those folder names
  - **Hermes Agent:** Namespaced nested copy under `~/.hermes/skills/ha-nova/ha-nova-*`, with sub-skill directory names and frontmatter names both using the same `ha-nova-*` identifier
- cleans up legacy flat skill directories (old `ha-nova-*` prefixed dirs)
- supports targets: `codex`, `claude`, `opencode`, `antigravity`, `hermes`, `all`; `gemini` is accepted as a legacy alias for Antigravity

The other helper roles are intentionally smaller:
- `scripts/onboarding/bin/ha-nova` forwards repo-local setup/update/check-update calls into the Go runtime
- repo/dev compatibility wrappers such as `~/.config/ha-nova/version-check` are generated from `scripts/onboarding/install-local-skills.sh` or `scripts/dev-sync.sh`, not tracked as standalone repo scripts
- `scripts/dev-sync.sh` refreshes detected local client installs and Claude cache state during development

The end-user installer contract is:
- `install.sh` / `install.ps1` bootstrap the runtime, handle legacy gating, and hand off into `ha-nova setup`
- `ha-nova setup` owns product setup, migration, and client attachment
- bundled Claude installs attach to a versioned local release snapshot under `~/.config/ha-nova/claude-marketplace/releases/vX.Y.Z`; the flat `~/.config/ha-nova/claude-marketplace` root stays repo/dev-only

## Skill Section Template (v2)

Canonical structure for all sub-skills, enforced by `tests/skills/skill-template-contract.test.ts`. Follow this when creating or auditing skills.

**Canonical H2 order** (domain-specific sections may appear in the `[domain]` slots; the canonical sections must appear in this relative order):

```
Scope → Bootstrap (once per session) → Relay Contract → [domain] → Flow → [domain]
  → Error Handling (optional, always directly before Output Format)
  → Output Format → Safety → Guardrails (optional) → References (optional)
```

**Required for ALL sub-skills:**
- **Scope** — what this skill does + inverse scope (what it does NOT do, which skill to use instead)
- **Bootstrap (once per session)** — exact heading; shared
  `../ha-nova/session-bootstrap.md` pointer, relay CLI verification, and
  onboarding fallback. The shared contract runs `ha-nova check-update --quiet`
  for the selected server before the first HA task, on every route (typed
  verbs' `notices[]` only report later status), then keeps any callouts
  post-task and once-per-session.
- **Relay Contract** — the file-based `ha-nova relay` command contract this skill uses
- **Flow** — step-by-step operations with relay commands
- **Output Format** — first line starts with ``Apply `skills/ha-nova/output-rules.md` `` ; then what the user receives
- **Safety** — risk mitigations, confirmation rules, relay-only constraint

**Required for behavior-config-persisting skills** (write, helper):
- **Post-Write Review** — mandatory inline review phase after every create/update/delete (a Flow phase, not a separate H2)
- **References** — links to schema docs, relay API, review checks

`integration-setup` persists config entries through Home Assistant-owned flows. It verifies the resulting config entry instead of applying automation/helper quality checks.

**Optional:**
- **Error Handling** — error classification + remediation (recommended for external calls); when present it sits directly before Output Format
- **Guardrails** — hard limits and constraints (e.g. "never use raw `get_states`")
- **Latency Policy** — when to optimize for speed

**Declared deviations** (the only allowed ones):
- `onboarding` — heading `## Bootstrap` (it repairs the relay; "once per session" would be wrong), applies the shared session bootstrap only when the CLI exists, and has no `Relay Contract` section (the diagnostics skill's whole body is remediation commands)
- `fallback` — heading `## Bootstrap (before Home Assistant tasks)`; the shared session bootstrap applies before Home Assistant work, while Roadmap/External guidance needs no Relay probe

**Forbidden heading variants** (normalized in 2026-07, must not return): `## Output Rules`, `## Safety Baseline` (sub-skills; the context skill keeps its own), `## Safety Guardrails`, `## Agent Flow`.

**Terminology rule:** prose says "App(s)"; `add-on` / `addon` may appear only inside inline code or fenced blocks as literal API identifiers (`include_all_addons`, `failed_addons`, `<addon_slug>`, ...) or as backticked search-query strings.

**Portability rule:** if a referenced shared file is unavailable in an install, do not guess its content — ask the user to re-run `ha-nova setup`. Exception: the existing `config-body-filter.jq` "recreate exactly" blocks (a one-line filter, self-recreation is strictly better).

**The context skill (`ha-nova/SKILL.md`) is exempt** from the sub-skill template: it is a router, not an operation skill. Its required anchors stay pinned by `tests/skills/ha-nova-contract.test.ts`.

### Safety Core (canonical text)

Every mutation-capable sub-skill opens its `## Safety` section with this pointer, byte-identical (linter-enforced; the linter extracts this fenced block as the SSOT). The Safety Core itself lives once, in `skills/ha-nova/safety-core.md`: the Claude Code session hook injects it into every session, `ha_skill` and `prompts/get` put it ahead of every skill that carries this pointer (a missing or malformed file fails the call), and any other agent reads it before its first write. It carries the bootstrap-independent guarantees — preview binding, the CLI-decided confirmation (a person's own for deletes and high-consequence actions), relaying `say` in full, and the fallback write gate. Their detail (what a preview must show, the tiers, menus) is `skills/ha-nova/confirmation.md`.

```text
- Safety Core: before any write, apply `../ha-nova/safety-core.md`; not yet in this conversation → read it first; unreadable or incomplete → stop and write nothing.
```

Read-only sub-skills open `## Safety` with this block instead:

```text
- Read-only skill: never issue mutating relay or service calls.
- For write intent, hand off to the owning skill; unfamiliar writes go through `ha-nova:fallback` first.
```

Skill-specific safety bullets follow the pointer; bullets that merely restate a core line are removed, domain nuances (confirmation tiering, no-revert notes, session-cleanup rules) stay. The router (`skills/ha-nova/SKILL.md`, for its snapshot deletes) and the `config-snapshots.md` write recipe carry the same pointer; MCP prepends the Core to anything that carries it, the dispatch table included.

A skill may declare an explicit, named exception to a single core rule directly below the pointer — it must name the rule it narrows ("Declared exception to the Safety Core's delete rule (`../ha-nova/confirmation.md` → Confirmation Tiers)") so a bare agent never sees two contradicting instructions. Current declared exceptions: `helper` may abandon its own unfinished create flow; `todo` item removes (`todo.remove_item`, `todo.remove_completed_items`) stay at natural preview confirmation (the CLI runs up to 5 listed items off the built-in shopping list at once) while list deletion keeps the one-time code; `integration-setup` and `health` may cancel only their own unfinished transient flows at preview tier, never an entry, subentry, or issue.

## Post-Write Review Standard

Unified spec for post-write review. Both `write` and `helper` skills reference this.

After any mutation (automation, script, or helper):
1. Re-read written config via relay
2. Apply `skills/review/checks.md` → Application (family matrix + evidence boundaries):
   - **Automations:** S + R + P + M checks. If actions reference helpers, also H checks on those helpers.
   - **Scripts:** S + R + P + M + F checks. If actions reference helpers, also H checks.
   - **Helpers:**
     - storage-based family: H checks only
     - config-entry family: minimal config-entry review contract + collision scan on linked entities
   - Traverse all `variables:` blocks, not just the top-level block.
   - `R-18` may still be reported from the persisted read-back config even when the rest of the config matches the draft. Do not suppress them purely as pre-write dedup.
   - If persisted `R-18` remains after a write, offer the reorder fix. Do not auto-trigger the config or auto-read traces from post-write review.
   - All other checks, including `R-19`, `R-23`, and `R-24`, follow normal pre-write/post-write dedup. The explicit persisted-repeat exception stays unique to `R-18`.
   Focus on 🔴 findings. Report 🟠🟡 findings as advisory.
3. Collision scan: `search/related` for top target entities, max 3 related configs (standalone review uses max 5)
4. Output format — apply `skills/ha-nova/output-rules.md`. Use semantic slots, not literal Markdown headings, in terminal-like clients. Report only what has substance; the scans still run, only their empty output is suppressed:
   - **Findings**: 🔴🟠🟡 findings with short descriptive titles plus `Why` / `Fix` — only when there are real issues.
   - **Collision check**: only when related items exist (list them + the conflict verdict).
   - **Advisory**: 🟠🟡 findings — only when non-empty.
   - Omit any section with nothing to report — never print an empty "none" bucket. When all are empty, the result's `say` alone (a helper: one scope-honest line; write-safety → Verification Honesty; never a bare "verified").
   - Do not emit `Questions to consider`, `Suggestions`, or `Instant help` in post-write mode.

After every saved create/update, the `write` skill closes with one line offering a test preview; its "yes" shows a structured test plan (feasibility, one recommended option, single bound confirmation) per `skills/ha-nova/test-run.md` (Phase 5: Test Offer) — offer only; execution follows `ha-nova:service-call` → Automation And Script Runtime Calls. The `helper` skill keeps the plain Verification Honesty offer.

## Adding a New Skill — Checklist

When creating a new skill under `skills/{name}/SKILL.md`:

1. Skill file follows Skill Section Template (see above)
2. `skills/ha-nova/SKILL.md` — add to Dispatch table + add disambiguation examples
3. `skills/{name}/SKILL.md` — reference `skills/ha-nova/output-rules.md` in its output section
4. `skills/ha-nova/SKILL.md` — add domain to Response Format if needed
5. `skills/review/SKILL.md` — keep entrypoint/flow aligned; add or update detailed rules in `skills/review/checks.md`
6. `docs/reference/skill-architecture.md` — add to skill tree + add Architecture section
7. `docs/reference/skill-architecture.md` — add to Agent vs Inline table
8. `scripts/onboarding/install-local-skills.sh` — verify dynamic discovery picks up new skill
9. `PROJECT.md` — update the active inventory; defer `README.md` feature claims to the release-prep PR
10. `version.json` — bump only in the release-prep PR that publishes the skill
11. For file-based clients, re-run `npm run dev:install:<client>-skill` and start a new session. Use `npm run dev:sync` only when you need the Claude cache sync helper or already have a repo-local install to refresh.

## Review Check Single Source of Truth

`skills/review/SKILL.md` is the stable review entrypoint for standalone reviews (workflow, output shape, collision/conflict analysis).
`skills/review/checks.md` (S/R/P/M/F/H rules, Application) plus its on-demand part `skills/review/checks-extended.md` (evidence boundaries, SC/D/HX/TS families) are the authoritative source for the detailed review catalog (S/R/P/M/F/H/SC/D/HX/TS), with the `## Application` section (family matrix, evidence boundaries, live-helper evidence).
There is deliberately no review agent template: `write` and `helper` run their post-write review inline against `skills/review/checks.md` only — they no longer load the standalone review workflow.
When adding or modifying checks, update `skills/review/checks.md` first and keep `skills/review/SKILL.md` aligned as the facade/workflow file.

## Review Check Taxonomy

Review checks use the format `{CATEGORY}-{NN}`:
- `S` = Safety
- `R` = Reliability
- `P` = Performance
- `M` = Style
- `F` = Script-specific
- `H` = Helper-specific
- `SC` = Scene-specific
- `D` = Dashboard-specific
- `HX` = Cross-item
- `TS` = YAML-sensor-specific

`NN` is the running rule number inside that family. Severity is separate from the code.

Examples:
- `R-10` = the 10th reliability rule
- `H-09` = the 9th helper-specific rule

These codes are contributor-facing/internal only. User-facing output must use localized descriptive titles instead of exposing codes.

## Safety Baseline

Global safety expectations:
- no guessed ids
- preview before any write, except the CLI fast path (`tier: ordinary`)
- delete requires one-time code
- a write a raw plan types goes through `ha-nova plan raw` → `ha-nova apply`, never a code the agent makes up; `ha-nova relay` refuses it
- pre-preview approval is never write confirmation; live writes require confirmation after the concrete preview/diff/payload/manifest is shown
- multi-target writes require a grouped manifest only where the owning skill already supports multi-target writes; otherwise process targets sequentially
- structured failure output: what failed / why / next step
- diagnostics only after real capability failure
- claim-evidence binding: verify data-target match before presenting conclusions (see context skill)

## Operational Goal

Minimize context and maintenance overhead while preserving strict write safety:
- flat skill layout for direct discovery
- context skill remains the stable top-level entrypoint
- centralized relay contract
- explicit phase boundaries
- deterministic preview/confirm/apply behavior
