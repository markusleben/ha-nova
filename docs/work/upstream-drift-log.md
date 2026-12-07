# Upstream Drift Log

Status: active

Append-only record of upstream-release screenings against skill-pinned
surfaces (rule: AGENTS.md → Releases → upstream drift check). Every run is
logged — hits AND clean passes — so the next run knows where the last one
stopped. A full screen's heading says "pre-release screen" or "deep-audit
screen" (`## YYYY-MM-DD — pre-release screen …`); `npm run verify:drift-log`
counts only those, not ad hoc checks or corrections.

Entries older than the last two releases move to
`docs/archive/work/upstream-drift-log-until-0.31.md` at each release prep (the
check reads only the newest screen); entries that code comments cite as a
standing recheck stay here.

## 2026-11-09 — service-calling platforms (MAR-127), HA 2026.11.0

- Source checked: `homeassistant/home-assistant:2026.11.0` (the test bed's
  image), grepped for `services.async_call`, `Script(`, and device actions.
- Pinned in `cli/tier_callset.go`: `callingPlatforms` (built-in platforms
  whose entities call services when actuated), `forwards` (built-in services
  whose handlers call other services), and `reactors` (built-in
  integrations that call services when other entities change).
- Re-check the three tables on each HA release: a built-in platform or
  service that calls services and is missing from them makes a
  `call_service` listener look unreachable.

## 2026-11-10 — thermostat and hygrostat helper options (MAR-131), HA 2026.11.1

- Source checked: `home-assistant/core` tag 2026.11.1:
  `generic_thermostat/config_flow.py`, `generic_thermostat/climate.py`,
  `generic_hygrostat/config_flow.py`, `generic_hygrostat/humidifier.py`,
  `helpers/schema_config_entry_flow.py`.
- Pinned in `cli/tier_helper_options.go` (`helperOptionFields`): each helper
  calls only `homeassistant.turn_on`/`turn_off` on its options' `heater`
  (climate.py:681,710) or `humidifier` (humidifier.py:579,584); the options
  flow's `init` step is a `SchemaFlowFormStep` with no callback whose
  `suggested_value`s are the stored options, and an abort saves nothing.
- Re-check on each HA release: a new service call in either platform, a
  renamed field, a callback or preview on the `init` step, or a second step
  before `init` breaks the read (it then fails closed to unbounded).

## 2026-11-17 — pre-release screen (v0.32.0 cycle): HA 2026.11.2 + developer blog after 2026-11-10 + HACS

- Window screened: Core releases after `2026.11.1` (`2026.11.2` of
  2026-11-16); contributors.home-assistant.io/blog after 2026-11-10 (none:
  "Deprecated device info constants" of 2026-11-10 is still the newest
  post); home-assistant.io/blog after the 2026.11 release post (one
  hardware announcement, no API change); HACS releases and tags after 2.0.5
  (none); Supervisor releases after `2026.11.0` (none).
- Hit, no change needed: `2026.11.2` rejects `input_text.set_value` values
  that violate the helper's pattern. The skills never set a value outside a
  helper's pattern on purpose; such a call now fails in Home Assistant, and
  HA NOVA reports the service error as it does for any refused call.
- Clean pass otherwise: the other `2026.11.2` items are integration fixes
  and dependency bumps. None changes a WS command, REST route, or service
  that `skills/**/*.md` pins, so every pinned surface stands as screened on
  HA 2026.11.1.
- The 0.32 train pins no new upstream surface: its changes are between HA
  NOVA, its App, and the computer (window approval, the Mac key, Link
  sign-out through Home Assistant's existing OAuth token revoke).
- Source checked: github.com/home-assistant/core/releases (API listing);
  developers.home-assistant.io/blog/; home-assistant.io/blog/;
  github.com/hacs/integration/releases and tags;
  github.com/home-assistant/supervisor/releases.
- Next screen: before the next release cycle, or on HA 2026.11.3 or
  2026.12.0, whichever comes first. Watch Supervisor 2026.12, which turns
  the smaller App capability set on.

## 2026-11-18 — pre-release screen (v0.33.0 cycle): HA after 2026.11.2 + developer blog after 2026-11-10 + HACS + Supervisor

- Window screened: Core releases after `2026.11.2` (none);
  contributors.home-assistant.io/blog after 2026-11-10 (one post, "The
  multicast plugin is being deprecated" of 2026-11-17); home-assistant.io/blog
  since the last screen (a partner announcement and a hardware launch, no API
  change); HACS releases and tags after 2.0.5 (none); Supervisor releases
  after `2026.11.0` (none).
- Hit, no change needed: Supervisor 2026.12 stops installing the multicast
  plugin on new installations, and a later release removes it. Only apps that
  listen for mDNS themselves on the internal network are affected. The NOVA
  App doesn't: it publishes its ports and uses Supervisor discovery
  (`nova/config.yaml`), and the CLI finds Home Assistant from the computer, not
  from inside an app. No skill pins a multicast surface.
- The 0.33 train pins no new upstream surface. Decision A (MAR-209) reads the
  same `call_service` listener counts as 0.32; the chat code, the phone offer,
  and the file-key offer are between HA NOVA, its App, and the computer.
- Source checked: github.com/home-assistant/core/releases (API listing);
  contributors.home-assistant.io/blog/; home-assistant.io/blog/;
  github.com/hacs/integration/releases and tags;
  github.com/home-assistant/supervisor/releases.
- Next screen: before the next release cycle, or on HA 2026.11.3 or
  2026.12.0, whichever comes first.

## 2026-11-20 — pre-release screen (v0.34.0 cycle): HA after 2026.11.2 + developer blog after 2026-11-18 + HACS + Supervisor

- Window screened: Core releases after `2026.11.2` of 2026-11-16
  (none; no `2026.11.3` or `2026.12.0` beta); contributors.home-assistant.io/blog
  after 2026-11-18 (none; “The multicast plugin is being deprecated” of
  2026-11-17 is still the newest post, covered in the last screen);
  home-assistant.io/blog since the last screen (one post, “Community Day
  2026: You knocked it out of the park!” of 2026-11-19, no API change);
  HACS releases and tags after `2.0.5` of 2025-01-28 (none); Supervisor
  releases after `2026.11.0` of 2026-11-06 (none). The beta channel still
  lists Core `2026.11.2` and Supervisor `2026.11.0`.
- Clean pass: nothing new changes a WS command, REST route, or service
  pinned in `skills/**/*.md` or `cli/*.go`, including the registry commands,
  `system_log/list`, `manifest/list`, the Core `/api/` routes, and the
  Supervisor `/addons` and `/store` routes.
- The 0.34 train adds a filesystem dependency (MAR-245), not a new
  upstream WS command or REST route. The NOVA App's own `list_dir` and
  `read_file` use the existing `homeassistant_config` mount at `/config`;
  `list_dir` now reports change time from `lstat`. Against Core `2026.11.2`,
  the run lock still records `start_ts`, the YAML loader still uses
  `annotatedyaml`, and the generic thermostat `heater`, generic hygrostat
  `humidifier`, and template switch `unique_id` and `turn_on`/`turn_off`
  shapes still match. No change needed. The announced Supervisor 2026.12
  capability reduction does not remove a capability used by these reads.
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=1),
  [Core tags](https://github.com/home-assistant/core/tags), and the
  [2026.11 patch notes](https://www.home-assistant.io/blog/2026/11/04/release-202611/#patch-releases);
  [contributors blog](https://contributors.home-assistant.io/blog/);
  [home-assistant.io/blog](https://www.home-assistant.io/blog/);
  [HACS releases](https://github.com/hacs/integration/releases) and [tags](https://github.com/hacs/integration/tags);
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases) and
  the [beta channel](https://version.home-assistant.io/beta.json);
  Core `2026.11.2` [runner](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/runner.py),
  [YAML loader](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/util/yaml/loader.py),
  [generic thermostat](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/components/generic_thermostat/climate.py),
  [generic hygrostat](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/components/generic_hygrostat/__init__.py),
  [template helpers](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/components/template/helpers.py)
  and [switch](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/components/template/switch.py);
  [App mount configuration](https://contributors.home-assistant.io/docs/apps/configuration/)
  and the [Supervisor capability announcement](https://contributors.home-assistant.io/blog/2026/11/06/apps-fewer-default-capabilities/).
- Next screen: before the next release cycle, or on HA `2026.11.3` or
  the `2026.12.0` beta, whichever comes first. Watch Supervisor 2026.12
  for the smaller App capability set and multicast rollout.

## 2026-11-23 — pre-release screen (v0.35.0 cycle): HA after 2026.11.2 + developer blog after 2026-11-18 + HACS + Supervisor

- Window screened: Core releases after `2026.11.2` of 2026-11-16
  (none; no `2026.11.3` or `2026.12.0` beta); contributors.home-assistant.io/blog
  after 2026-11-18 (one post, “Dict-style access to device info is
  deprecated” of 2026-11-19, which changes the Python `DeviceInfo` API for
  integrations, not a WS command or REST route); HACS releases after
  `2.0.5` of 2025-01-28 (none); Supervisor releases after `2026.11.0` of
  2026-11-06 (none). The beta channel still lists Core `2026.11.2` and
  Supervisor `2026.11.0`.
- Clean pass: nothing new changes a WS command, REST route, or service
  pinned in `skills/**/*.md` or `cli/*.go`.
- The 0.35 train adds no upstream WS command or REST route. Batching
  (`POST /ws` with `batch`, `ws_batch` in `/health`) is a NOVA route;
  the App sends the same `automation/config` and `script/config`
  messages one after another (MAR-180). It relies on these existing
  shapes, all unchanged:
  - Core `2026.11.2`: the event trigger
    (`components/homeassistant/triggers/event.py`) renders `event_data`
    once with the trigger variables and matches it key by key (MAR-262);
    `search/related` still returns the scripts and automations of an area
    or floor (MAR-262); the state trigger accepts entity registry ids
    (`cv.entity_ids_or_uuids`, resolved by `er.async_validate_entity_ids`),
    matched against the `id` field of `config/entity_registry/list`
    (MAR-263).
  - Supervisor `2026.11.0` and the frontend: `/addons/self/info` still
    reports the App's `slug`, and the App panel lives at `/app/<slug>`
    (MAR-266).
  - Companion apps: notification data `url` (iOS), `clickAction`
    (Android, including `noAction`), `sticky`, and `push.sound` (MAR-266).
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=3),
  [contributors blog](https://contributors.home-assistant.io/blog/),
  [HACS releases](https://github.com/hacs/integration/releases),
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases) and
  the [beta channel](https://version.home-assistant.io/beta.json);
  Core `2026.11.2` [event trigger](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/components/homeassistant/triggers/event.py)
  and [state trigger](https://github.com/home-assistant/core/blob/2026.11.2/homeassistant/components/homeassistant/triggers/state.py);
  [Companion app notifications](https://companion.home-assistant.io/docs/notifications/notifications-basic/).
- Next screen: before the next release cycle, or on HA `2026.11.3` or
  the `2026.12.0` beta, whichever comes first. Watch Supervisor 2026.12
  for the smaller App capability set and multicast rollout.

## 2026-11-25 — pre-release screen (v0.36.0 cycle): HA 2026.11.3 + developer blog after 2026-11-19 + HACS + Supervisor

- Window screened: Core releases after `2026.11.2` (one: `2026.11.3` of
  2026-11-23; no `2026.12.0` beta yet, the beta channel lists Core
  `2026.11.3`); contributors.home-assistant.io/blog after 2026-11-19
  (none); HACS releases after `2.0.5` (none); Supervisor releases after
  `2026.11.0` (none).
- `2026.11.3` touches three areas outside device integrations, none of
  them a pinned shape:
  - `core_config.py` (#193306): `config/core/update` now checks the time
    zone before it changes anything, so an invalid time zone changes
    nothing. The message, its fields, and the tier HA NOVA gives it are
    unchanged.
  - `auth/indieauth.py` (#193440): larger response headers when Home
    Assistant fetches an OAuth `client_id` page. The Link OAuth flow sends
    the same requests.
  - Marketplace (#193438, #193439): install fallback and card file mode
    only; `marketplace_remove` and the Marketplace reads keep their shapes.
- Clean pass: nothing new changes a WS command, REST route, or service
  pinned in `skills/**/*.md` or `cli/*.go`.
- The 0.36 train adds no upstream WS command or REST route. It relies on
  these existing shapes, all unchanged in Core `2026.11.3`:
  - `config/auth/list` rows carry `id`, `is_owner`, `is_active`,
    `system_generated`, and `group_ids` (MAR-170, MAR-181: the role read
    per request and under the chat lock);
  - `config/entity_registry/update` with `name`, `aliases`, and
    `new_entity_id` (#979 Rename Scheme);
  - the entity, device, and area registry lists,
    `config/device_registry/list_composite_splits`, `/api/states`,
    `/api/services`, `/api/events`, and `automation/config` /
    `script/config` (#978 dead-reference sweep, MAR-272, MAR-280).
- The test bed pin moves to Core `2026.11.3` with #1297 (merged into
  `main` as c21a521e; the train takes it at its landing).
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=5),
  the [2026.11.2...2026.11.3 compare](https://github.com/home-assistant/core/compare/2026.11.2...2026.11.3),
  [contributors blog](https://contributors.home-assistant.io/blog/),
  [HACS releases](https://github.com/hacs/integration/releases),
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases) and
  the [beta channel](https://version.home-assistant.io/beta.json);
  Core `2026.11.3` [config/auth.py](https://github.com/home-assistant/core/blob/2026.11.3/homeassistant/components/config/auth.py)
  and [config/entity_registry.py](https://github.com/home-assistant/core/blob/2026.11.3/homeassistant/components/config/entity_registry.py).
- Next screen: on the `2026.12.0` beta (due this week) or before the next
  release cycle, whichever comes first. Watch Supervisor 2026.12 for the
  smaller App capability set and the multicast plugin's removal.

## 2026-11-29 — pre-release screen (v0.37.0 cycle): HA 2026.12.0 beta + developer blog after 2026-11-19 + HACS + Supervisor

- Window screened: Core releases after `2026.11.3` (three betas:
  `2026.12.0b0` of 2026-11-25, `b1` and `b2` of 2026-11-26; no newer
  tag, the beta channel lists Core `2026.12.0b2` and Supervisor
  `2026.11.1`); contributors.home-assistant.io/blog after 2026-11-19
  (five posts, 2026-11-24 and 2026-11-25); HACS releases after `2.0.5`
  (none); Supervisor releases after `2026.11.0` (one: `2026.11.1` of
  2026-11-25).
- One hit, fails closed, no break for administrators: Core `2026.12.0b2`
  makes `supervisor/api` administrator-only for every endpoint
  (`hassio/websocket_api.py` drops `WS_NO_ADMIN_ENDPOINTS` and adds
  `@require_admin`). The App-info read (`/addons/<slug>/info`) and the
  ingress session (`/ingress/session`) that `cli/cloud_ha_api.go`
  (`NOVAAppInfo`, `CreateIngressSession`) send during Home Assistant
  sign-in pairing and `cli/cloud_session.go` were the two the old list
  allowed a non-administrator. An administrator signs in as before; a
  non-administrator is now refused by Home Assistant at the first call
  instead of by the relay's own ownership check, so that sign-in ends
  with the App-missing message rather than the friendlier refusal. Nothing
  opens: the NOVA page stays `panel_admin: true` and the relay still
  re-reads the role. The comments in `cli/cloud_ha_api.go` and the
  `WS_NO_ADMIN_ENDPOINTS` row of
  `docs/work/2026-10-16-ha-sign-in-pairing-spec.md` go stale on stable
  2026.12; the CLI's `supervisor/api` calls in `cli/ha_supervisor_app.go`
  are administrator calls already. Follow-up for the train after 0.37, if
  stable keeps the change.
- Everything else in the compare `2026.11.3...2026.12.0b2` (components
  `websocket_api`, `config`, `api`, `auth`, `automation`, `script`,
  `repairs`, `backup`, `hassio`, `frontend`, `lovelace`,
  `homeassistant`, `energy`, `recorder`, `logbook`, `history`,
  `search`; `core.py`, `data_entry_flow.py`, `helpers/service.py`)
  leaves the pinned shapes alone:
  - Repairs: the fix flow is unchanged. `POST /api/repairs/issues/fix`
    still takes `{handler, issue_id}` and puts `issue_id` in the flow
    context; the new deprecation (`issue_id` passed in `data`, removal
    2027.12) is for integrations that start a flow themselves.
    `repairs/list_issues`, `repairs/ignore_issue`, and
    `repairs/get_issue_data` keep their fields; the manager moved to a
    typed `hass.data` key (internal only).
    Pinned in `skills/health/SKILL.md:181-185` and
    `skills/ha-nova/live-schema-preflight.md:45`.
  - `data_entry_flow.py`: flow ids now come from `secure_uuid_hex`,
    a failed first step drops the flow, and a step result type that is not
    a `FlowResultType` raises. The flow REST shapes (config, options,
    subentries, repairs) and their step/`flow_id` fields are unchanged
    (`skills/integration-setup/SKILL.md:31-33`,
    `skills/ha-nova/relay-api.md:329-397`).
  - Config reads: `config/entity_registry/list_for_display` gains optional
    `entity_ids` and include/exclude filters (additive; the unfiltered
    reply is the same,
    `skills/ha-nova/relay-api.md:174-179`). `get_automatic_entity_ids`
    gains optional `overrides`; `config/device_registry/update` and
    `config/auth/update` now answer a bad value with a WS error instead
    of an internal error; `config/auth/list` is unchanged
    (`skills/admin/SKILL.md:42`); `config/core/update` keeps its
    fields (schema moved to a shared constant,
    `skills/admin/SKILL.md:45`).
  - Automation and script config: the REST `POST` error body for
    `/api/config/automation/config/<id>` and
    `/api/config/script/config/<id>` keeps `message` and gains an
    `errors` list; the WS `validate_config` reply gains `errors` beside
    `valid` and `error`. Both additive; neither command is pinned in
    `skills/**/*.md` or `cli/*.go`.
  - Service calls: `/api/services`, `/api/states`, and WS `call_service`
    keep their shapes; only the error log line now names the target, and
    the error text for a bad data template changed to a translated
    message (the text, not a field).
  - New and removed: WS `subscribe_bootstrap_progress` is new; no WS
    command or REST route was removed or renamed. The OAuth
    protected-resource metadata route also answers sub-paths (the Link
    OAuth flow sends the same requests).
  - Core `hassio` (not WS `supervisor/api`): `/api/hassio/*` proxying
    moved onto a shared connection object; paths and auth are unchanged.
  - Recorder, history, logbook, energy, lovelace, search, backup,
    frontend: the history stream is rebuilt internally with the same
    event shape; the recorder gains services and `database_usage`;
    `energy/save_prefs` accepts `device_consumption_gas`; the Lovelace
    `mode` option is removed from YAML (storage is the only mode, as
    HA NOVA's dashboard skill assumes). None is a pinned shape.
- Developer blog after 2026-11-19, none touching a pinned shape: cover
  tilt properties, frontend list components removed, Marketplace README
  sections and ZIP dashboard cards (the `marketplace_*` reads and
  `marketplace_remove` keep their shapes in the beta), the vacuum
  segments repair issue, and device info as a mapping (deprecated, removal
  2027.12; integrations only).
- Supervisor `2026.11.1`: per-App Unix sockets, a log entry for Apps that
  call the Supervisor API over TCP, an `stopping` App state and operation
  status in App WS events, and a CalVer month without a leading zero. No
  endpoint HA NOVA calls changes. Watch the TCP report: the NOVA App
  reaches the Supervisor API over TCP today.
- HACS: no release after `2.0.5`.
- The 0.37 train adds no upstream WS command or REST route. The repair
  and setup dialogs rely on the existing `/api/repairs/issues/fix`,
  `/api/config/config_entries/{flow,options/flow,subentries/flow}`
  shapes, all unchanged in `2026.12.0b2`.
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=6),
  the [2026.11.3...2026.12.0b2 compare](https://github.com/home-assistant/core/compare/2026.11.3...2026.12.0b2),
  [contributors blog](https://contributors.home-assistant.io/blog/),
  [HACS releases](https://github.com/hacs/integration/releases),
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases) and
  the [beta channel](https://version.home-assistant.io/beta.json);
  Core `2026.12.0b2` [hassio/websocket_api.py](https://github.com/home-assistant/core/blob/2026.12.0b2/homeassistant/components/hassio/websocket_api.py),
  [repairs/websocket_api.py](https://github.com/home-assistant/core/blob/2026.12.0b2/homeassistant/components/repairs/websocket_api.py),
  [data_entry_flow.py](https://github.com/home-assistant/core/blob/2026.12.0b2/homeassistant/data_entry_flow.py)
  and [config/entity_registry.py](https://github.com/home-assistant/core/blob/2026.12.0b2/homeassistant/components/config/entity_registry.py).
- Next screen: on `2026.12.0` stable (due about 2026-12-02/03) before
  the test bed pin moves, or before the next release cycle, whichever
  comes first. Re-check that `supervisor/api` stays administrator-only.

## 2026-12-01 — pre-release screen (v0.38.0 cycle): HA 2026.12.0 beta 3 + developer blog + HACS + Supervisor

- Window screened: Core releases after `2026.12.0b2` (one: `2026.12.0b3`
  of 2026-11-30; `2026.12.0` stable is not out yet, the stable channel
  still lists Core `2026.11.3` and Supervisor `2026.11.0`, the beta
  channel Core `2026.12.0b3` and Supervisor `2026.11.1`);
  contributors.home-assistant.io/blog after 2026-11-25 (no new post);
  HACS releases after `2.0.5` (none); Supervisor releases after
  `2026.11.1` (none).
- No skill-relevant hit. The `b2...b3` release notes list integration
  fixes and bumps only. The WS and REST shapes pinned in `skills/**/*.md`
  (`config/*` registry reads and writes, `repairs/*`, `supervisor/api`,
  the config, options, subentries and repairs flow routes) are not
  touched. Items worth knowing, none pinned: application credentials in
  use can no longer be deleted (`application_credentials`; not pinned in
  `skills/**` or `cli/*.go`), Schlage PIN code actions need an
  administrator (integration services), MCP OAuth2 gains PKCE and a
  resource indicator (client side), Z-Wave, Matter and ZHA fixes and
  bumps (ZHA `2.5.1`).
- Carry-over from the `b2` screen: `supervisor/api` stays
  administrator-only in `b3` (`hassio/websocket_api.py` unchanged in the
  `b2...b3` file list); the stable-day re-check stays open.
- The 0.38 train (`v0.37.0..origin/release/0.38`: #1336 chat protocol
  status codes and header checks, #1337 Link address reason reusing the
  existing `cloud/status` read, #1339 update menu and App chat code,
  #1341 background entity-registry read and lazy redaction in the gate
  worker, #1343 device removal and unpair typed) adds no WS command or
  REST route to `skills/`; #1336 changes HA NOVA's own chat endpoint, not
  a pinned Home Assistant route (its one skill edit is two rows in
  `skills/ha-nova/confirmed-actions.md`). New upstream surface in `cli/`
  is classification only, all present in `2026.12.0b3`:
  - `cli/tier_rules.go` types the services `zha.remove`,
    `xiaomi_aqara.remove_device`, `guardian.unpair_sensor`,
    `homekit.unpair`, `homekit.reset_accessory`,
    `insteon.delete_all_link`, `deconz.remove_orphaned_entries`, and
    `unifi.remove_clients` as `DEVICE_REMOVAL`; each is in the
    integration's `services.yaml` at `2026.12.0b3`.
  - Test fixtures (`cli/gate_verdict_test.go`, refused by the raw
    allowlist) name WS `zwave_js/remove_node`,
    `zwave_js/remove_failed_node`, `matter/remove_matter_fabric` (all
    registered in `2026.12.0b3`; Matter's with `require_admin`) and
    `config/device_registry/remove_config_entry`.
  - Not a hit, watch: `config/device_registry/remove_config_entry` has
    been deprecated since stable `2026.11` (logs a deprecation; removal
    in 2027.9, `config/device_registry/remove` is the replacement). The
    skills pin only `config/device_registry/remove`
    (`skills/organize/SKILL.md:106`); the old name appears only as a
    refused fixture, so removal later changes nothing shipped.
  - `config/entity_registry/list` (background read, #1341) and
    `config_entries/get` are existing, unchanged commands.
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=8),
  [2026.12.0b3 release notes](https://github.com/home-assistant/core/releases/tag/2026.12.0b3),
  the [2026.12.0b2...2026.12.0b3 compare](https://github.com/home-assistant/core/compare/2026.12.0b2...2026.12.0b3),
  [contributors blog](https://contributors.home-assistant.io/blog/),
  [HACS releases](https://github.com/hacs/integration/releases),
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases),
  the [stable](https://version.home-assistant.io/stable.json) and
  [beta](https://version.home-assistant.io/beta.json) channels; Core
  `2026.12.0b3` `config/device_registry.py`, `zwave_js/api.py`,
  `matter/api.py` and the `services.yaml` of the eight integrations above.
- Next screen: on `2026.12.0` stable (not out as of 2026-12-01) before the
  test bed pin moves, or before the next release cycle. Re-check that
  `supervisor/api` stays administrator-only.

## 2026-12-02 — pre-release screen (v0.39.0 cycle): HA 2026.12.0 beta 6 + developer blog + HACS + Supervisor + Zigbee2MQTT

- Window screened: Core releases after `2026.12.0b3` (three:
  `2026.12.0b4` of 2026-12-01, `2026.12.0b5` and `2026.12.0b6` of
  2026-12-02; `2026.12.0` stable is not out yet, the stable channel
  still lists Core `2026.11.3` and Supervisor `2026.11.0`, the beta
  channel Core `2026.12.0b6` and Supervisor `2026.12.0`);
  contributors.home-assistant.io/blog after 2026-11-25 (two posts:
  2026-11-30 infrared receiver callbacks return a `bool` from Core
  2027.1, 2026-12-01 new integrations go to the Marketplace; neither
  touches a pinned surface); HACS releases after `2.0.5` (none; `2.0.5`
  of 2025-01-28 is still the newest); Supervisor releases after
  `2026.11.1` (one: `2026.12.0` of 2026-12-01); Zigbee2MQTT `2.14.4`
  (2026-12-01), read only for the `permit_join` request.
- No skill-relevant hit. The `b3...b6` compare (58 commits, 153 files,
  100 outside `tests/`) touches no file under `components/hassio/`,
  `components/config/`, `components/config_entries` or
  `components/zha/` other than ZHA's `manifest.json` (ZHA `2.5.2`,
  zha-quirks `2.5.1`); the release notes are integration fixes and
  bumps. Items worth knowing, none breaking a pinned shape:
  - `search/related` (pinned in `skills/` and used by the tier gate) now
    resolves entity registry ids that device actions in an automation or
    script use (`search/__init__.py`, #194204, "Fix related search for
    automation and script entity registry IDs"); the answer only gains
    consumers, so the gate's consumer lists get more complete, never
    smaller.
  - The entity selector filter gains `capabilities`
    (`helpers/selector.py`, #194794), MQTT and template covers gain
    tilt options, MQTT discovery updates now unsubscribe removed topics
    (#195766); none is pinned in `skills/**` or `cli/*.go`.
  - Supervisor `2026.12.0` (#7402, #7556) turns app capability
    restrictions on and the multicast plugin off by default for new
    installations; the other entries are watchdog, disk-space and
    socket fixes. The Supervisor routes `cli/` and `skills/` pin
    (`/addons`, `/addons/<slug>/info`, `/host/reboot`, `/ingress/session`
    through `supervisor/api`) are not in its notes. Watch, not a hit:
    `nova/config.yaml` declares no `privileged` list (so `NET_RAW`,
    `MKNOD`, `AUDIT_WRITE`, `SETFCAP` are dropped on a new install) and
    the Relay is an HTTP/TLS service, but the Relay code was not audited
    for raw sockets; the App promote proof on a fresh VM covers it.
- Carry-over from the `b3` screen: `supervisor/api` stays
  administrator-only in `b6` (`hassio/websocket_api.py`: `@websocket_api.require_admin`
  directly above the `WS_TYPE_API` command at line 111, the same
  decorator at `2026.12.0b3`; the file is not in the `b3...b6` file
  list); the stable-day re-check stays open.
- The 0.39 train (`v0.38.0..origin/release/0.39`: #1348 chat-apps
  address, #1349 open a Zigbee network at preview and close it as an ordinary call, #1351
  pairing, naming and room skills, #1352 join tier check, #1353 bed
  scenarios; #1350 scenario eval; `0686c1ed`) names these Home Assistant
  surfaces newly in `skills/` and `cli/`; each exists with the pinned
  shape in `2026.12.0b6` (read from the upstream source at that tag):
  - Service `zha.permit` (`skills/integration-setup/pairing.md:26`,
    `cli/tier_zigbee.go:32`): `zha/services.yaml` has `duration`
    (number 0-254, default 60), `ieee`, `source_ieee`, `install_code`, `qr_code`;
    `SERVICE_PERMIT_PARAMS` (`zha/helpers.py:1956`) is `ieee`
    through `EUI64.convert` (the colon form the CLI's `ieeePattern`
    allows), `duration` `Range(0, 254)`; `_permit` (`zha/services.py:247`)
    calls `permit(time_s=duration, node=ieee)`, so `duration=0` closes.
    The install-code keys stay refused by the CLI
    (`cli/tier_zigbee.go` `installCodeKeys`), HA accepts them.
  - WS `zha/devices` (`pairing.md:26`, already in
    `cli/relay_raw_allow.go:77`): `zha/websocket_api.py:226`, administrator
    only, each row carries `ieee` (`zha/helpers.py:508`), the router
    address the skill reads. `zha/devices/permit` (same parameters,
    administrator only, `websocket_api.py:172`) exists but the train does
    not name it.
  - Service `mqtt.publish` for Zigbee2MQTT (`pairing.md:27`,
    `cli/tier_zigbee.go:23` topic `zigbee2mqtt/bridge/request/permit_join`):
    `MQTT_PUBLISH_SCHEMA` (`mqtt/services.py:46`) takes `topic`, a string
    `payload`, `retain` (default false), `qos`, `evaluate_payload`,
    `message_expiry_interval`; registered as an administrator service
    (`services.py:193`). The CLI's strict shape (`topic`, `payload`,
    `retain` absent or false) is a subset.
  - Zigbee2MQTT `2.14.4`, `lib/extension/bridge.ts:372` `permitJoin`:
    object payload, `time` required (`parseInt`, a non-number answers
    `Invalid payload`), optional `device` resolved by name and refused
    when it is no device; `{"time": 254}`, `{"time": 0}` and
    `{"time": 60, "device": "bulb"}` are the documented payloads (the
    skill reads the outcome from `bridge/info`, not from
    `bridge/response/permit_join`). `bridge/info` carries
    `permit_join` and `permit_join_end` (`bridge.ts:832`, docs
    `mqtt_topics_and_messages.md:148`), `bridge/devices` rows carry
    `type` (`Router`) and `friendly_name`, the two bridge reads the skill
    pins. The `2.14.4` release body was read in part (converter
    improvements); the docs and source above are the evidence.
  - WS `config/entity_registry/get_automatic_entity_ids`
    (`add-device.md:23`, `cli/relay_raw_allow.go:44`,
    `cli/relay_raw_guard.go:416`, `cli/relay_session.go:52`):
    `config/entity_registry.py:350-396`, `entity_ids` required, optional
    `overrides` (the CLI refuses it), answer an object from entity id to
    the new id or `null` (the skill's "not `null`, not the current id"
    rule); not administrator-gated; the command is also in `2026.11.3`,
    so the skill's `unknown_command` branch is only for older Core.
  - WS `config/device_registry/update` (`add-device.md:19`): administrator
    only, accepts `device_id`, `name_by_user`, `area_id`, `labels`, `disabled_by`
    (`config/device_registry.py:150`).
  - WS `config_entries/flow/progress` (`add-device.md:11`): administrator
    only, lists flows whose `context.source` is neither `user` nor `reconfigure`
    (`config/config_entries.py:391`), the discovery
    candidates the skill picks from; `config_entries/get` with `domain`
    (`config_entries.py:674`) answers the `loaded` `zha` check.
  - Event types `device_registry_updated`, `entity_registry_updated`
    (`helpers/device_registry.py:79`, `helpers/entity_registry.py:86`),
    `state_changed` and `zha_event` (`zha/helpers.py:618` fires it;
    `ZHA_EVENT = "zha_event"` in `zha==2.5.2`, `zha/application/const.py:168`),
    the list `joinEvents` classifies (`cli/tier_zigbee.go:173`).
  - Not rechecked at `b6`, existing names the train reuses unchanged:
    WS `entity/source` (`cli/tier_join_state.go:113`), REST
    `GET /api/states` (fresh state list in `cli/tier_zigbee.go`), WS
    `config/device_registry/list`, `config/device_registry/remove`
    (`skills/organize/SKILL.md:106`). The template helper options flow
    that #1352 now reads exists (`template/config_flow.py:1004`,
    `options_flow = OPTIONS_FLOW`); the `suggested_value` shape of its
    form was not read.
  - #1348 and #1353 add no Home Assistant route: #1348 changes the
    saved-Link-address wording on the existing Link status read, #1353
    is test bed scenarios.
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=8),
  the [2026.12.0b3...2026.12.0b6 compare](https://github.com/home-assistant/core/compare/2026.12.0b3...2026.12.0b6)
  and the release notes of `b4`, `b5`, `b6`,
  [contributors blog](https://contributors.home-assistant.io/blog/)
  (feed, plus the two posts after 2026-11-25),
  [HACS releases](https://github.com/hacs/integration/releases),
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases)
  (`2026.12.0` notes), the [stable](https://version.home-assistant.io/stable.json)
  and [beta](https://version.home-assistant.io/beta.json) channels,
  [Zigbee2MQTT releases](https://github.com/Koenkk/zigbee2mqtt/releases)
  with its [MQTT topics docs](https://www.zigbee2mqtt.io/guide/usage/mqtt_topics_and_messages.html)
  and `lib/extension/bridge.ts` and `lib/zigbee.ts` at `2.14.4`; Core
  `2026.12.0b6` `zha/services.yaml`, `zha/services.py`, `zha/helpers.py`,
  `zha/websocket_api.py`, `mqtt/services.yaml`, `mqtt/services.py`,
  `config/entity_registry.py`, `config/device_registry.py`,
  `config/config_entries.py`, `hassio/websocket_api.py`,
  `template/config_flow.py`, `helpers/device_registry.py`,
  `helpers/entity_registry.py`; `zha==2.5.2` `zha/application/const.py`.
- Next screen: on `2026.12.0` stable (not out as of 2026-12-02) before the
  test bed pin moves, or before the next release cycle. Re-check that
  `supervisor/api` stays administrator-only, and re-read `zha.permit`,
  `mqtt.publish` and `get_automatic_entity_ids` at the stable tag.

## 2026-12-05 — pre-release screen (v0.40.0 cycle): HA 2026.12.0 stable + contributors blog + HACS + Supervisor + Zigbee2MQTT + my.home-assistant.io

- Window screened: Core releases after `2026.12.0b6` (two: `2026.12.0b7`
  of 2026-12-02 16:16 UTC and `2026.12.0` stable of 2026-12-02 18:57 UTC,
  published the evening of the last screen; no `2026.12.x` patch is out
  yet, and the stable and beta channels both list Core `2026.12.0` and
  Supervisor `2026.12.0`); contributors.home-assistant.io/blog after
  2026-12-02 (one post: 2026-12-03 the Marketplace filters on
  `connectivity`, custom integrations only; it touches no pinned
  surface); HACS releases after `2.0.5` (none; `2.0.5` of 2025-01-28 is
  still the newest); Supervisor releases after `2026.12.0` (none);
  Zigbee2MQTT after `2.14.4` (none; `dev` carries only dependency bumps,
  no release); my.home-assistant.io `redirect.json` changes since
  2026-11-24 (Marketplace redirect params, the `cloud` redirect renamed
  `link` with `cloud` kept as the legacy key).
- One skill-relevant hit, a watch item for the Zigbee pairing flow, not a
  broken WS shape: Core `2026.12.0` makes ZHA create child devices
  (release post, "Zigbee Home Automation", #194481: multi-gang switches
  and relays, power strips, dual dimmers, cover modules, dual plugs and
  valves get one child device per output; only devices the ZHA library
  and its quirks list are split). `config/device_registry/list` returns
  them (`config/device_registry.py:96`, `chain(registry.devices,
  registry.child_devices)`, the same since `2026.9`) as reduced rows
  without `manufacturer` and `model`, with `parent_device_id` and the
  same singular `config_entry_id` (`helpers/device_registry.py:957`,
  `ChildDeviceEntry.dict_repr`; ZHA builds them in `zha/entity.py:148`
  through `ChildDeviceInfo`). Effect on `origin/release/0.40`:
  - `skills/integration-setup/pairing.md:19` (baseline: "rows whose
    singular `config_entry_id` is the `zha` entry") counts child rows,
    and the jq filter on line 17 (`manufacturer`, `model`) leaves them
    null.
  - `pairing.md:39` ("new ids are new devices"; "Two or more: close
    first, then list them and ask which is which") makes one joined
    multi-output plug read as several new devices, and the person is asked
    "which is which" for one physical device; the name and room step then
    has no single row to name.
  - `skills/integration-setup/add-device.md:14` ("Exactly one: Name and
    Room. None or several: list them and ask") degrades the same way for
    Matter and HomeKit Device multi-outlet devices, which the same release
    splits into child devices (release post, "Matter", #186033;
    "HomeKit Device"). It asks, never guesses, so it is noise, not a wrong
    action.
  - Zigbee2MQTT rows are unaffected (the skill matches `mqtt` identifiers
    `zigbee2mqtt_0x…`; the release notes name no MQTT child devices).
  - Not run on a real ZHA multi-gang device: that a new multi-output
    device shows as a main row plus child rows is read from the Core
    source and the release post, and the ZHA split list lives in the
    ZHA library, not in Core. The `2026-12-02` entry did not flag it
    although ZHA `2.5.0` (#194481, merged 2026-11-25) was already in
    `b6`. Suggested fix for the next train: count only rows without
    `parent_device_id` as devices in the pairing baseline, watch and
    name steps (children belong to their parent), and say so in
    `pairing.md` and `add-device.md` step 4; no CLI change is needed
    (`cli/tier_device.go:98-126` already reads `parent_device_id`).
    Tracked as #1363 for 0.41.
- The rest of the `b6...2026.12.0` compare (16 commits, 55 files, 32
  outside `tests/`) is integration fixes (Nintendo, universal media
  player, Nmap Tracker, PECO, Whirlpool, Wyoming, Miele, Marketplace
  catalog name), the frontend bump to `20261125.4` and the version
  bump. Items worth knowing, none breaking a pinned shape:
  - `helpers/trigger/__init__.py` and `helpers/automation.py` (#196035,
    "Fix validation error paths for trigger and condition options") only
    change where a validation error is reported (`options` prefix for
    fields moved to or from the top level); the accepted shapes are
    unchanged, so the automation consumer walk in `cli/tier_zigbee.go`
    reads the same `triggers`/`trigger`, `platform`/`trigger` keys.
  - Calendar, KNX, sun, zone, webostv and Z-Wave JS triggers and
    conditions changed in the same fix (error paths only); none is
    pinned in `skills/**` or `cli/*.go`.
  - No file under `components/hassio/`, `components/config/`,
    `components/search/`, `components/mqtt/`, `components/template/`,
    `components/zha/`, `helpers/script.py`, `helpers/service.py` or
    `helpers/config_validation.py` is in the compare, so every shape read
    at `b6` on 2026-12-02 holds at stable.
- Release post "Backward-incompatible changes" screened against the
  pinned surfaces (https://www.home-assistant.io/blog/2026/12/02/release-202612/,
  read in full): the Supervisor entry is the already-carried one (see
  the stable-day re-check below); the integration entries (AccuWeather,
  AprilAire, BSB-LAN, Matter and Z-Wave cover device classes, UniFi,
  Vallox and others) change entity or attribute values of those
  integrations, not WS or REST shapes. "Home Assistant Cloud is now Home
  Assistant Link": the user copy already says Link; the redirect key is
  `link` (`cloud` stays as its legacy key in `ha-panel-my.ts` of
  frontend `20261125.5`), and the repo uses neither. Zigbee, Matter and
  HomeKit child devices are the hit above. Custom-integration changes in
  the post (Apps lose four default Linux capabilities, the multicast
  plugin deprecation, device info deprecations) touch no pinned surface;
  the Supervisor capability change is the 2026-12-02 "watch" for a fresh
  App install and is unchanged: `nova/config.yaml` declares no
  `privileged` list, the Relay is an HTTP/TLS service, and the App promote
  proof on a fresh VM covers it. For app developers, ingress requests now
  also carry `X-Forwarded-Prefix` (same value as `X-Ingress-Path`, which
  is deprecated and removed in HA 2027.12); `nova/src`, `cli/` and
  `skills/` read neither header.
- Carry-over closed: `supervisor/api` is administrator-only at stable
  (`hassio/websocket_api.py`: `@websocket_api.require_admin` at line 111
  directly above `@websocket_api.websocket_command` with
  `Required(WS_TYPE): WS_TYPE_API`, at `2026.12.0`); the release post
  lists it as a breaking change for non-administrator custom clients,
  which should move to `supervisor/ingress/info`, `supervisor/ingress/session`
  and `supervisor/ingress/validate_session`. `cli/cloud_ha_api.go:199,241`
  and `cli/ha_supervisor_app.go:128` call it with the paired
  administrator's token, so no change; a non-administrator token there
  fails closed on both sides.
- The 0.40 train (`488cf02b..origin/release/0.40`, head `963135d7`:
  #1359 plan reasons output, #1360 relay read retries, #1361 Zigbee2MQTT
  close tier, #1362 ChatGPT wording and the redirect link) names these
  upstream surfaces newly in `skills/` and `cli/`; each exists with the
  pinned shape at `2026.12.0` or the Zigbee2MQTT tag named:
  - Entity registry rows with `platform` and `unique_id`
    (`cli/tier_zigbee.go:265`, `closeListeners`, finds the bridge's
    "Permit join" switch by `platform == "mqtt"` and a `unique_id` that
    starts `bridge_`, contains `_permit_join` and ends `_zigbee2mqtt`):
    `config/entity_registry/list` rows carry both (`helpers/entity_registry.py:403-425`,
    `as_partial_dict`). Zigbee2MQTT `2.14.4` (`dev` identical)
    discovery gives `unique_id = bridge_<ieee>_permit_join_<base_topic>`
    (`lib/extension/homeassistant.ts:493` `ID: bridge_<ieee>`, `:1869`,
    the switch at `:2428-2444` with `command_topic: <base>/request/permit_join`,
    `payload_on {"time": 254}`, `payload_off {"time": 0}`), so the
    default `zigbee2mqtt` base topic matches the suffix. Known limit
    unchanged and by design: a custom `base_topic` neither matches this
    suffix nor `zigbeePermitTopic` (default base only).
  - Zigbee2MQTT `bridge/request/permit_join` (`bridge.ts` identical
    between `2.14.4` and `dev`): the `{"time": 0}` close the train now
    treats as an ordinary call; unchanged from the 2026-12-02 read.
  - Automation and script consumer shapes the close scan reads
    (`cli/tier_zigbee.go` `closeConsumer`, `templateReaction`,
    `mqttTriggerOnBridge`, `topicReachesBridge`): `mqtt` trigger `topic`
    is `valid_subscribe_topic_template`, so a template or a wildcard
    filter is valid (`mqtt/trigger.py:43-46`; the CLI treats a templated
    topic and any filter reaching `zigbee2mqtt/bridge/#` as reaching the
    bridge); `template` trigger requires `value_template`
    (`template/trigger.py:32-35`); `wait_template` and
    `wait_for_trigger` keys exist (`helpers/config_validation.py:2024`,
    `:2085`); `event` triggers on `state_changed` and the `*` wildcard
    are as before. None of these files is in the `b6...2026.12.0`
    compare.
  - my.home-assistant.io redirects `automations` and `scripts` with the
    `search` parameter (`cli/mcp_server.go:84-85`, the delete hand-off
    link `https://my.home-assistant.io/redirect/automations/?search=<name>`
    and `redirect/scripts/`): both exist in `redirect.json` (`introduced`
    2021.3) with `params.search: string?`; the frontend resolves them
    (`ha-panel-my.ts`: `automations` → `/config/automation/dashboard`,
    `scripts` → `/config/script/dashboard`, `automationsTableParams` and
    `scriptsTableParams` list `search`) in `20261125.4` (Core `2026.12.0`
    pin), `20261125.5` (newest stable) and `20261028.8` (Core `2026.11.3`
    pin), so the link works on both stable lines. The `cloud` to `link`
    rename (my.home-assistant.io #847) does not touch these.
    `cli/setup_urls.go` (not in this train) still builds
    `/_my_redirect/supervisor_addon?addon=`; `supervisor_addon` is the
    legacy key of `supervisor_app` (`introduced` 2026.2), and the
    frontend `20261125.5` still lists `supervisor_addon` with `addon`
    and optional `repository_url`.
  - Existing names the train reuses, unchanged: `zha.permit` (shape and
    `duration` 0-254 as on 2026-12-02, `zha/helpers.py:1956-1968`,
    `zha/services.py:247`, `zha/services.yaml`), `mqtt.publish`
    (`mqtt/services.py:46,192-193`, still an administrator service),
    `config/entity_registry/get_automatic_entity_ids`
    (`config/entity_registry.py:350-363`, `entity_ids` required,
    optional `overrides`), `config/device_registry/list`
    (`config/device_registry.py:80-100`, see the hit above).
  - #1359 (plan reasons output) and #1360 (relay read retries, Go-side
    idle timeout and redial order toward the Relay) add no Home Assistant
    route; #1362 changes only wording plus the link above.
- Test bed pin: `scripts/e2e/testbed/docker-compose.yml:8` and
  `README.md:319` still pin `homeassistant/home-assistant:2026.11.3`, and
  `scripts/e2e/vm-lane/run.mjs:35` `2026.11.1`; both pass on the older
  stable line. The bed has not run against `2026.12.0`; the child-device
  hit above needs a ZHA multi-output device or a stubbed child row to
  reproduce, which the bed's Zigbee2MQTT stand-in does not cover.
- Source checked: [Core releases (API listing)](https://api.github.com/repos/home-assistant/core/releases?per_page=8),
  the [2026.12.0b6...2026.12.0 compare](https://github.com/home-assistant/core/compare/2026.12.0b6...2026.12.0)
  (file list and diff), the [2026.12 release post](https://www.home-assistant.io/blog/2026/12/02/release-202612/)
  and [changelog](https://www.home-assistant.io/changelogs/core-2026.12),
  the [stable](https://version.home-assistant.io/stable.json) and
  [beta](https://version.home-assistant.io/beta.json) channels,
  [contributors blog](https://contributors.home-assistant.io/blog/)
  (feed, plus the 2026-12-03 post),
  [HACS releases](https://github.com/hacs/integration/releases),
  [Supervisor releases](https://github.com/home-assistant/supervisor/releases),
  [Zigbee2MQTT releases](https://github.com/Koenkk/zigbee2mqtt/releases)
  and `lib/extension/homeassistant.ts`, `lib/extension/bridge.ts` at
  `2.14.4` and `dev`,
  [my.home-assistant.io redirect.json](https://raw.githubusercontent.com/home-assistant/my.home-assistant.io/main/redirect.json),
  frontend `src/panels/my/ha-panel-my.ts` at `20261125.5`, `20261125.4`
  and `20261028.8`; Core `2026.12.0` `hassio/websocket_api.py`,
  `zha/services.py`, `zha/helpers.py`, `zha/services.yaml`, `zha/entity.py`,
  `mqtt/services.py`, `mqtt/trigger.py`, `template/trigger.py`,
  `config/entity_registry.py`, `config/device_registry.py`,
  `helpers/device_registry.py`, `helpers/entity_registry.py`,
  `helpers/config_validation.py`. The developers.home-assistant.io blog
  feed was not used separately: its RSS URL returns the identical
  contributors feed.
- Next screen: on the first `2026.12.x` patch or before the next release
  cycle. Re-read `config/device_registry/list` row shapes and the ZHA
  child-device list (ZHA `2.5.x` quirks) once the pairing skills handle
  child rows, and re-check that `supervisor/api` stays
  administrator-only.

## 2026-12-06 — pre-release screen (v0.41.0 cycle): HA 2026.12.0 stable + contributors blog + HACS + Supervisor + Zigbee2MQTT + Matter + Z-Wave JS

- Window screened: Core releases after `2026.12.0` (none; `2026.12.0` of
  2026-12-02 18:57 UTC is still the newest, and the stable and beta
  channels both list Core `2026.12.0` and Supervisor `2026.12.0`). The
  `rc` branch already carries "Bump version to 2026.12.1" (34 commits
  ahead of the `2026.12.0` tag) but no tag, so no patch is out yet.
  contributors.home-assistant.io/blog after 2026-12-03 (no newer post;
  the feed's newest is the already-screened 2026-12-03 Marketplace
  filter); HACS releases after `2.0.5` (none); Supervisor releases after
  `2026.12.0` (none; `main` has nine commits since 2026-12-01, none a
  release); Zigbee2MQTT after `2.14.4` (none; no commit to
  `lib/extension/bridge.ts` or `lib/extension/homeassistant.ts` since
  2026-12-01).
- The 0.41 train (`98dff960..origin/release/0.41`, head `1ce2a3f7`: #1373
  Zigbee close ask, #1374 CLI Matter code and Z-Wave SmartStart, #1375
  skills) names two Home Assistant routes newly:
  - `matter/commission` (`cli/radio_codes.go`, `cli/relay_raw_allow.go:133`,
    `skills/integration-setup/pairing-codes.md`), sent only as
    `{"type":"matter/commission","code":"<code>","network_only":true}`.
  - `zwave_js/provision_smart_start_node` (`relay_raw_allow.go:134`),
    sent with `entry_id` and `qr_provisioning_information` only.
  - `zwave_js/network_status` is not new (a read since before 0.40, in
    `relay_raw_allow.go:77` and `skills/fallback/relay-ready.md:23`);
    `matter/commission_on_network` is not used and the CLI refuses it
    (the allowlist holds only `matter/commission`).
  Both exist with the pinned shape at Core `2026.12.0`. The Matter and
  Z-Wave `api.py` files are identical at `2026.12.0` and `dev` except as
  noted below.
- Matter, Core `2026.12.0` `matter/api.py` (the same file at `2026.11.3`
  and `dev`; the only change in `components/matter/` since `2026.11.3` is
  the `manifest.json` client pin):
  - `matter/commission`: `@require_admin`, schema `code: str` (required),
    `network_only: bool` (optional); the handler calls
    `matter_client.commission_with_code(code, network_only=msg.get("network_only", True))`
    and answers `send_result` with no data once the device is added. The
    CLI's literal `network_only: true` matches the default. The paired
    administrator token satisfies `require_admin`; a non-administrator
    fails closed on both sides.
  - Errors: `MatterError` becomes `send_error(id, str(err.error_code), err.args[0])`,
    so `NodeCommissionFailed` arrives as WS error code `"1"` with the
    server's message. `MissingNode` and `ServerVersionTooOld` become
    `not_found` and `not_supported`. The server's `reason`
    (`not-discovered`, `passcode-mismatch`, `invalid-payload`,
    `attestation-rejected`, `timeout`, `other`; matterjs-server schema 14)
    is not forwarded by Home Assistant. `pairingOutcome`
    (`cli/radio_codes.go:245`) goes by the error code and the
    `UPSTREAM_WS_TIMEOUT` timeout only and never shows Home Assistant's
    own message, so nothing depends on `reason`.
  - `matter/commission_on_network` (`pin: int`, optional `ip_addr: str`),
    `matter/open_commissioning_window`, `matter/set_wifi_credentials`
    and `matter/set_thread_dataset` are all unchanged and not used by the
    train.
  - Requirement pin: Core `2026.12.0` moves `matter-python-client` from
    `1.5.5` (`2026.11.3`) to `1.6.1` (#194734, merged 2026-11-26). That
    client is the matterjs-server Python client (client `SCHEMA_VERSION`
    11; `network_only` needs server schema 6). The Matter Server app on
    `master` is `9.3.0` and ships server `1.5.5` (schema 14); server
    `1.6.0` (2026-11-14) and `1.6.1` (2026-11-25, schema 15, minimum 11)
    are out but no app carries them yet. Client `1.6.1` works with both
    servers, so the commission route is unaffected by the skew.
  - matterjs-server `1.5.0` to `1.6.1` changes that touch commissioning
    by code (CHANGELOG.md, `docs/websockets_api.md`):
    - Hit, Relay wait shorter than the server search: without
      `discovery_timeout_s` (schema 14; `matter/commission` does not pass
      it) matter.js searches for 3 minutes. The Relay stops waiting at
      120 s (`nova/src/ha/ws-client.ts:80`, `SLOW_REQUEST_TIMEOUT_MS`) and
      the CLI at 150 s (`cli/relay_write.go:24`, `matterCommissionWait`),
      so for a device that is slow to be found the server can still add it
      after the CLI saw `UPSTREAM_WS_TIMEOUT`. Already handled: that
      timeout is `unknown`, "Home Assistant is still adding the device",
      with a next step that says never apply again and watch
      (`radio_codes.go:252`, `plan_raw_apply.go:170`;
      `pairing-codes.md` §5 and §6, watch up to 2 minutes after the
      result). No change needed; if a person reports a device that
      appeared late, this is why. Not compared with the `1.5.5` default.
    - `1.6.0`: after a failed commissioning attempt the device can be added
      again right away (before: only after a waiting time), so the
      skill's "offer one more try" after a failure now works at once.
    - `1.6.0`: adding a device is refused when its certification was not
      signed by the CSA or its security data is invalid (and, since
      `1.5.0`, the error names the failed checks). A DIY or test-certified
      device is refused with error code `"1"`; the CLI reports "did not add
      the device" without Home Assistant's text. By design, no change.
    - `1.6.1`: BLE proxy fixes only (Bluetooth connection closed after
      commissioning, 60 s proxy command timeout, larger packets). Not
      reached: the train sends `network_only: true`, so a new device that
      needs Bluetooth goes to the Home Assistant phone app.
    - `1.6.0` (breaking, Matter Server dashboard only): uploading an OTA
      file needs `--enable-test-net-dcl`. Unrelated to the pinned
      surfaces.
  - `dev` (2027.1 line): `matter/api.py` and the manifest are identical to
    `2026.12.0`; `components/matter/` since 2026-11-26 is entity fixes
    (contact sensor primary entity, thermostat 0 °C, action field enums)
    and no WS shape.
- Z-Wave JS, Core `2026.12.0` `zwave_js/api.py`:
  - `zwave_js/provision_smart_start_node`: `@require_admin`; required
    `entry_id: str` and `qr_provisioning_information`
    (`QR_PROVISIONING_INFORMATION_SCHEMA`: required `version`,
    `securityClasses`, `dsk`, `genericDeviceClass`, `specificDeviceClass`,
    `installerIconType`, `manufacturerId`, `productType`, `productId`,
    `applicationVersion`; optional `maxInclusionRequestInterval`, `uuid`,
    `supportedProtocols`, `requestedSecurityClasses`, `status` default
    active; extra keys allowed); optional `protocol`, `device_name`,
    `area_id`. It does not take `qr_code_string`
    or `planned_provisioning_entry` (those belong to
    `zwave_js/add_node`, which takes exactly one of
    `planned_provisioning_entry`, `qr_provisioning_information`,
    `qr_code_string`, `dsk`; `zwave_js/parse_qr_code_string` takes
    `entry_id` plus `qr_code_string` and returns the information, but its
    answer shows the DSK, which is why the CLI parses the text itself).
    `skills/integration-setup/pairing-codes.md` §4 plans `qr_code_string`,
    and `cli/radio_codes.go` (`pairingIngress`, `parseSmartStartQR`,
    `pairingShape`) rewrites it to `qr_provisioning_information` before
    anything is sent; every key in `smartStartFields` is a name the schema
    reads (`api.py:150-195`). `device_name`, `area_id` and `protocol` are
    refused by `pairingShape`, so the placeholder device and the new area
    check never apply.
  - Behaviour: a version 0 (S2) QR code answers `invalid_format` "QR code
    version S2 is not supported" (the CLI refuses it first,
    `zwave_qr.go:34`); the handler calls
    `driver.controller.async_provision_smart_start_node(ProvisioningEntry)`
    and answers `send_result` with no data when no `device_name` is sent
    (no device row until the node joins, which the skill's watch expects);
    `FailedCommand` becomes a WS error with the server's code; entry not
    loaded gives `not_loaded`. `SecurityClass` accepts `-1, 0, 1, 2, 7`
    and `Protocols` `0` and `1`; the CLI's allowed classes (0-2, 7) match.
    A QR code advertising a protocol bit above 1 would be sent and
    refused by Home Assistant with an error. zwave-js's parser emits the
    same bits, so the repo and upstream behave alike; fail-closed, noise
    only.
  - `zwave_js/network_status`: `@require_admin`, exactly one of
    `entry_id` and `device_id` (neither gives `invalid_format`), unchanged.
  - Only change since `2026.11.3`: `area_id` is checked against the area
    registry (`not_found` "Area ... not found") when `device_name` is
    given (#194231, `api.py:1243-1248`); two `assert client and client.driver`
    lines were dropped. Not reachable from the train.
  - Requirement pin: `zwave-js-server-python` `0.74.0` to `0.75.0`
    (2026-11-12): "Require schema 52" (#1554, breaking), preserve raw
    unknown enum values, fractional metadata bounds. No change to
    provisioning. Server side: zwave-js-server `3.12.0` (2026-11-10,
    schema 52, zwave-js `15.32.3`) is what the Z-Wave JS app `1.11.0`
    ships; it matches the `0.75.0` client. A newer Core with an older
    Z-Wave JS app (schema 51) is a repair problem for the person's
    `zwave_js` entry, not a change in the route.
  - Hit, zwave-js `15.32.4` (2026-11-19, not in the app yet):
    "Tolerate slightly malformed SmartStart QR codes" (#9449; some Heatit
    Z-TRM6 labels carry the application version as a float, ending
    `…9999999999999`; the parser now checks the checksum on the raw text,
    stops at the first invalid character and drops the rest).
    `cli/zwave_qr.go` is a strict port that sends characters zwave-js only
    tolerates to the Home Assistant UI (its comment says so), so this label
    is refused with "the text is no Z-Wave QR code" and nothing is sent
    (the skill passes on that refusal). Effect: fail closed, no wrong
    add. The Home Assistant UI cannot read such a label either until the
    app ships `15.32.4` (`master` of the app repo is `1.11.0` with
    `15.32.3`). If wanted: mirror the tolerance in the port (about
    ten lines) after the app ships it; not a blocker. Tracked as #1376.
  - `dev`: `zwave_js/api.py` and manifest identical to `2026.12.0`; the
    last commit to the file is 2026-11-25 (#194231).
- Core `2026.12.1` preview (`2026.12.0...rc`, 71 files, 34 commits, no
  tag): integration fixes (KNX, Freebox, iCloud, Withings, Waze, Matter
  contact sensor primary entity, template cover tilt options, numeric
  state trigger trace overwrite, frontend `20261125.5`). Only two touch
  pinned surfaces, neither changes a shape:
  - Backup: #196511 accepts the Supervisor's `apps/local` folder name and
    `apps_local` archive (Supervisor `2026.10.1` and later write them; the
    v1 API Core uses still says `addons/local`). It fixes encrypting,
    decrypting and reading uploaded backups; `backup/info`,
    `backup/details` and `backup/generate*` as pinned in
    `skills/backup/SKILL.md` are unchanged.
  - Trace: #195948 stops the numeric state trigger from overwriting the
    trace of other runs; `trace/list` and `trace/get` shapes unchanged.
  Nothing in `components/hassio/`, `components/config/`,
  `components/websocket_api/`, `components/zha/`, `components/mqtt/` or
  `components/zwave_js/` is in the compare.
- Zigbee2MQTT (the train's #1373 and the `2026-12-05` read): `bridge.ts`
  and `homeassistant.ts` have no commit since 2026-12-01, so the
  `bridge/request/permit_join` and `unique_id` shapes read at `2.14.4` on
  2026-12-05 hold. HACS `2.0.5` (2025-01-28) is still the newest; no HACS
  surface changes.
- Test bed pin: `scripts/e2e/testbed/docker-compose.yml:8` still pins
  `homeassistant/home-assistant:2026.11.3`. The new bed stand-ins
  (`scripts/e2e/testbed/radio/matter/__init__.py`,
  `radio/zwave_js/__init__.py`) register their own `matter/commission`
  and `zwave_js/provision_smart_start_node`, so the bed does not run the
  real Core handlers. They copy the real shapes (the Matter stand-in:
  `code: str`, `network_only` default true, `require_admin`; the Z-Wave
  one: `qr_provisioning_information`) and use `probatio`, which Core
  `2026.12.0` uses too. A real Matter server and a Z-Wave JS server are
  not exercised by any lane; the Cloud checklist and phone lanes stay
  with the maintainer.
- Source checked: [Core releases](https://api.github.com/repos/home-assistant/core/releases?per_page=6)
  and the [`2026.12.0...rc` compare](https://github.com/home-assistant/core/compare/2026.12.0...rc),
  the [stable](https://version.home-assistant.io/stable.json) and
  [beta](https://version.home-assistant.io/beta.json) channels,
  [contributors blog](https://contributors.home-assistant.io/blog/),
  [HACS](https://github.com/hacs/integration/releases),
  [Supervisor](https://github.com/home-assistant/supervisor/releases),
  [Zigbee2MQTT](https://github.com/Koenkk/zigbee2mqtt/releases),
  Core `2026.12.0`, `2026.11.3` and `dev` `components/matter/api.py`,
  `matter/manifest.json`, `zwave_js/api.py`, `zwave_js/manifest.json`;
  [matterjs-server](https://github.com/matter-js/matterjs-server)
  releases `v1.6.0` and `v1.6.1`, `CHANGELOG.md`, `docs/websockets_api.md`,
  `docs/websocket-api-schema-changelog.md` and the Python client
  (`client.py`, `connection.py`, `errors.py`) at `v1.6.1`;
  [home-assistant/addons](https://github.com/home-assistant/addons)
  `matter_server` and `zwave_js` config and changelogs;
  [zwave-js-server-python `0.75.0`](https://github.com/home-assistant-libs/zwave-js-server-python/releases/tag/0.75.0)
  (`const/__init__.py`, `model/controller/__init__.py`),
  [zwave-js-server `3.12.0`](https://github.com/zwave-js/zwave-js-server/releases/tag/3.12.0),
  zwave-js `CHANGELOG.md` (`15.32.0` to `15.32.4`), PR #9449 and
  `packages/core/src/qr/parse.ts` and `utils.ts` at `v15.32.3`; Core PRs
  #196511 and #194231; repo files `cli/radio_codes.go`, `cli/zwave_qr.go`,
  `cli/relay_write.go`, `cli/relay_raw_allow.go`, `nova/src/ha/ws-client.ts`
  and `skills/integration-setup/pairing-codes.md` at
  `origin/release/0.41` (`1ce2a3f7`). The developers.home-assistant.io feed
  is the same contributors feed (as on 2026-12-05).
- Next screen: on the first `2026.12.x` patch (`2026.12.1` is on `rc`) or
  the first `2027.1` beta; re-check `matter/commission` and
  `zwave_js/provision_smart_start_node` in `api.py`, the
  `matter-python-client` pin once a Matter Server app carries server
  `1.6.x`, the Z-Wave JS app carrying zwave-js `15.32.4` (then decide on
  the tolerance in `parseSmartStartQR`), and the `reason` the matterjs
  server sends, in case Home Assistant starts forwarding it.

## 2026-12-07 — pre-release screen (v0.42.0 cycle): HA 2026.12.0 stable + contributors blog + HACS + Supervisor + Zigbee2MQTT + MCP Apps extension + MCP spec

- Window screened: everything after 2026-12-06. Core: no release after
  `2026.12.0` (2026-12-02); the stable and beta channels still list Core
  `2026.12.0` and Supervisor `2026.12.0` (beta only moves HAOS to
  `18.5.rc1`, which no pinned surface touches). `rc` is unchanged from
  2026-12-06 (34 commits ahead of the `2026.12.0` tag, "Bump version to
  2026.12.1", no tag), and there is no `2027.1` beta. HACS: newest is still
  `2.0.5`. Supervisor: newest is still `2026.12.0`. Zigbee2MQTT: newest is
  still `2.14.4` (2026-12-01). Matter server and Z-Wave JS: no release
  beyond the 2026-12-06 pins. No new hit on any WS/REST surface pinned in
  `skills/**/*.md` or in the CLI/Relay.
- The 0.42 train (`origin/release/0.41..origin/release/0.42`, head
  `56dd5ac0`: #1368 `ha_status` and card fields, #1369 status card, #1370
  plan card, #1380) adds no Home Assistant route. The card is a
  bridge-side MCP surface: `cli/mcp_app.go` serves one `ui://ha-nova/view-<hash>.html`
  resource with mime `text/html;profile=mcp-app` and links `ha_plan` and
  `ha_apply` to it through `_meta.ui.resourceUri` plus the flat
  `_meta["ui/resourceUri"]`. `ha_status` is a read (`mcpLocklessTools`,
  `cli/mcp_tools.go:147`). The view (`cli/mcpapp/view.html`) speaks
  `ui/initialize` (`protocolVersion: "2026-01-26"`), `ui/message`,
  `ui/notifications/*`, `ui/resource-teardown` and `tools/call` for
  `ha_apply` and `ha_status`.
- MCP Apps extension (`modelcontextprotocol/ext-apps`): newest release is
  still `v2.1.0` (2026-11-10); the only commit on `main` since 2026-11-18
  is `87bcdc8` (2026-11-25, Zod locale tree shaking in browser bundles; no
  spec text). `specification/` holds `2026-01-26` (stable) and `draft`; the
  last spec commit is 2026-11-04 (#717, relaxes the double sandboxed iframe
  requirement for hosts). Draft against stable, on the pinned fields:
  - `ui://` scheme, `text/html;profile=mcp-app` (MUST) and
    `_meta.ui.resourceUri`: unchanged.
  - Flat `_meta["ui/resourceUri"]`: marked deprecated ("will be removed
    before GA") in stable and in draft alike; the code sends both forms, so
    a future removal costs nothing. Fail-safe: a host reading either form
    finds the card; a host reading neither shows today's text.
  - Draft adds `UIResourceMeta` (CSP, permissions, domain, prefersBorder) on
    `resources/list` entries or `resources/read` content items; the
    content item wins. The card sets none, which keeps the host's default
    (no external domains), matching a view that loads nothing remote. A host
    that starts requiring one fails closed (no card, text stays).
  - `tools/call` from a view: the host must reject tools whose `visibility`
    lacks `"app"`; the default is `["model","app"]` and `cli/*.go` sets no
    `visibility`, so `ha_apply` and `ha_status` stay callable.
- MCP spec (`modelcontextprotocol/modelcontextprotocol`): newest release
  tag is `2026-07-28` (published 2026-07-28; RC 2026-05-29); commits since
  2026-11-18 are docs, governance and the Events extension registration
  (SEP-3415, 2026-11-19/20), no change to the `2025-11-25`, `2025-06-18`
  or `2024-11-05` revisions `cli/mcp_server.go:37` serves, to the modern
  `_meta io.modelcontextprotocol/protocolVersion` path
  (`cli/mcp_serve_modern.go:36`), or to `resources/read` and `tools/call`.
  SEP-3415 (Events) is not used by the bridge.
- Nothing needs an issue or blocks the release.
- Source checked: [Core releases](https://api.github.com/repos/home-assistant/core/releases?per_page=4),
  [tags](https://api.github.com/repos/home-assistant/core/tags) and the
  [`2026.12.0...rc` compare](https://github.com/home-assistant/core/compare/2026.12.0...rc),
  the [stable](https://version.home-assistant.io/stable.json) and
  [beta](https://version.home-assistant.io/beta.json) channels,
  [HACS](https://github.com/hacs/integration/releases),
  [Supervisor](https://github.com/home-assistant/supervisor/releases),
  [Zigbee2MQTT](https://github.com/Koenkk/zigbee2mqtt/releases),
  [ext-apps releases](https://github.com/modelcontextprotocol/ext-apps/releases),
  [commits](https://github.com/modelcontextprotocol/ext-apps/commits/main) and
  `specification/2026-01-26/apps.mdx` against `specification/draft/apps.mdx`,
  [MCP spec releases](https://github.com/modelcontextprotocol/modelcontextprotocol/releases)
  and [commits](https://github.com/modelcontextprotocol/modelcontextprotocol/commits/main);
  repo files `cli/mcp_app.go`, `cli/mcpapp/view.html`, `cli/mcp_server.go`,
  `cli/mcp_serve_modern.go` and `docs/work/mcp-apps.md` at
  `origin/release/0.42` (`56dd5ac0`).
- Next screen: on the first `2026.12.x` patch (`2026.12.1` is on `rc`) or
  the first `2027.1` beta; for the card, on the next ext-apps release or
  when the draft spec becomes stable (removal of the flat
  `_meta["ui/resourceUri"]`, required `UIResourceMeta`).
