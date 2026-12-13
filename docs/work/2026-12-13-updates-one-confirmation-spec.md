# Updates: one confirmation for a batch of Marketplace/HACS updates and their restart

Status: active (0.43 train; CLI only, the two additive plan fields approved 2026-12-13)

Date: 2026-12-13. Issues: #1387 (batch safe Marketplace/HACS updates), #1389 (compound plans; this is its first milestone). Owner: skill `updates`; CLI call plans (`cli/plan_call.go`, a new `cli/update_then_restart.go`), gate requests (`cli/gate_client_plan.go`), confirmation texts (`cli/confirm_strings.*.json`).

## Today

- `skills/updates/SKILL.md` step 3 installs every update in its own plan: 18 pending Marketplace/HACS updates are 18 typed confirmations, each with its own three-minute window.
- A HACS/Marketplace integration update loads only after a Home Assistant restart. The skill offers that restart as a separate confirmed step, so one update plus its restart is two typed confirmations minutes apart; the second one often expires.
- What already works: `ha-nova call update.install <id1> <id2> …` makes one typed plan (`HACS_INSTALL` per target, `EXPLICIT_BATCH` above the explicit-target limit) whose one confirmation names every item.

## Decisions

1. **#1387, skill only.** Safe Marketplace/HACS updates go out as ONE multi-target `update.install` call: one plan, one confirmation. Afterwards every target is checked on its own (`installed_version` equals the confirmed `latest_version`, `state: off`, `in_progress: false`) and each failure is reported by name. Never in the batch, each its own confirmed step as today: Core, OS, Supervisor, Apps, device firmware, an update with breaking changes or rated risky, a HACS repository with `selected_tag` (pinned), an explicit version target, an item that raised `MARKETPLACE_WARNING`, and skipped or `in_progress` items.
2. **#1389, a follow-up flag on the call plan, not a compound-plan engine.** `ha-nova call update.install <ids…> --then-restart --skill ha-nova:updates` plans the install plus its follow-up: wait until every target reports its new version, run `check_config`, then restart Home Assistant once. One plan, one confirmation, one preview naming every step.
   - The Relay stays dumb: everything runs in the CLI's apply. The Relay's gate sees two typed requests (the install and the restart) in ONE ask, as it already does for raw plans; the App needs no change.
   - Rejected: a skill-driven sequence of plans (each plan is its own confirmation: that is the problem), and call members in `plan batch` (more code for the same result; it would start the general engine that stays out of scope).

## Design

### Plan

- New flag `--then-restart` on `plan call` and `call` (CLI only). `planCallRequest.ThenRestart` and `planAction.ThenRestart` (`json:"then_restart,omitempty"`): the action is hashed, so the follow-up is part of the confirmed plan.
- Eligibility fails closed; anything else is refused before a plan is stored (`THEN_RESTART_UNSUPPORTED`, exit 4, naming why): service `update.install`; targets named as exact entity ids only (no `--match`, `--area`, `--device`), every named id frozen; no service data and no `--response`; every target readable, platform `hacs` or `marketplace`, `state: on`, `in_progress: false`, a nonempty `latest_version`, install bit set. The registry identity and the HACS pin (`selected_tag`, from the repository info) stay the skill's pre-send checks, as today; an item whose eligibility can't be established never joins the batch.
- Chat apps can't pass it: the tool schema has no such argument, and both MCP servers refuse a flagged plan at apply, at every level, before anything is asked (fail closed). `mcpParityRoutes` names both flags as computer only.
- Tier: the highest of its steps. The install is typed (`HACS_INSTALL`); the restart is evaluated exactly as a standalone targetless `homeassistant.restart` call (service listed, `targetless`, the call set marked as for a targetless call, listener scan, own-App check), never lower than either step alone.
- Gate requests (`gateFirstRequests`): the install request, then the restart request, built by the same function the executor sends with. One ask, one grant for both.

### Apply (after the install, in a new `cli/update_then_restart.go`)

Both writes go out at most once and never re-ask: a missing or expired grant (428) is a definitive "not sent", not a second confirmation.

1. The install. Refused before Home Assistant (held, Relay error): nothing was sent. Rejected (400/404/422) or the Marketplace warning: stop. Any other answer, a lost one included, may mean some or all installs ran: Home Assistant answers a multi-target install only after the slowest one, often after the Relay stopped waiting. The targets decide (step 2), never the answer.
2. Poll every target (fresh reads each round, no carried-over results) until each has `installed_version` equal to the `latest_version` the plan froze (its drift basis binds it), `in_progress: false`, `state: off`; one bounded budget (90 s). A target missing, unread, or not there by then: stop.
3. `POST /api/config/core/check_config`, added as one exact shape to the read allowlist (`checkReadOnlyRequest`; it validates and changes nothing, and `ha_read` already sends it): HTTP 200 with `result: "valid"`, decoded explicitly. Anything else: stop.
4. The restart, once. Held or refused: not sent. A lost answer (Home Assistant drops the connection while it stops) is `OUTCOME_UNKNOWN` (exit 7): read before anything else, never send again.

A restart is never sent after a failed or unfinished guard. Nothing is rolled back: installed updates stay installed (and not yet active). The plan is used up once the install may have run.

### Result

Reuses the envelope: `verification[]` holds one row per target (installed, or what it shows). Restart sent: exit 0, `status: verified`. Stopped before the restart: exit 6, `status: failed`, `error.code: FOLLOW_UP_STOPPED`, `next_step` names the step that stopped it (an update that didn't arrive, the configuration check, the confirmation running out) and says Home Assistant was not restarted; the restart is then offered as its own step only when every install arrived and the configuration is valid.

### Texts (`confirm_strings.en.json`, `.de.json`; names only through `sayText`)

- Preview/window/form/chat: the install's own text, then one new sentence: "Then HA NOVA checks that each update arrived and the configuration is valid, and restarts Home Assistant once. If a check fails, it doesn't restart."
- Phone: on a gated App the worker's existing two-step ask ("Confirm 2 steps?", then "1. Install … 2. Restart Home Assistant"); without a gate, the CLI's phone title names both steps.
- Results: done (installed, configuration valid, restart sent); stopped before the restart, with the reason.

### Skill (`skills/updates/SKILL.md`)

Step 3 replaces "one update per confirmation" with the eligibility rule of Decision 1 and the flag: integrations in the batch (HACS category `integration`, Marketplace integrations) get `--then-restart` (CLI only; chat apps: offer the restart as its own step, as today). Frontend cards and themes need no restart. Step 6: after `--then-restart`, the CLI's `result` is the per-target check; read each row. Word budgets stay (ratchets).

## Compatibility

- Plan file: two additive `omitempty` fields (`request.then_restart`, `action.then_restart`). Plans without them hash exactly as before; `planSchemaVersion` stays 5. An older CLI reading a plan with them drops the field, recomputes a different hash, and refuses (`PLAN_INVALID`/drift): fails closed, sends nothing.
- MCP tool text: unchanged (`TestMCPToolTextStable`); chat apps keep the separate restart confirmation (follow-up).
- App ↔ CLI: unchanged; the worker already words multi-request asks.

## Known limits / follow-ups

- Chat apps (`ha_plan` kind call) don't get `then_restart` yet: it changes the tool text and every chat app re-asks for permission once.
- A general compound plan (ordered steps of any kind with guards between them, #1389 items 1–3) stays out of scope; noted in #1389.
- Updates slower than the grant window (two minutes from the approval) stop before the restart; the restart is then one more confirmed step.
- On a gated App the phone body is worded by the App's worker and cut at 300 characters; with three long update names the "2. Restart Home Assistant" line can fall behind "(more on the computer)". The title ("Confirm 2 steps?"), the computer window, and the NOVA page show both steps. Wording the restart first in the worker is an App change: follow-up.

## Tests

- Go (fakes only, no credentials): plan refusals (non-update service, hassio target, any data, --area/--match/--device, idle/in-progress/unread target, chat); tier typed with the restart reason; hash differs with and without the flag and is unchanged for plans without it; gate requests [install, restart]; apply: all targets reach version → check_config → restart sent once with the grant; one target short → no restart; check_config invalid → no restart; deadline → no restart; held install or restart → not sent and no second ask; lost restart answer → exit 7.
- Texts: catalog parity en/de, window budget with 20 targets.
- Bed: a HACS stand-in (`scripts/e2e/testbed/hacs-stand-in/`: update entities on platform `hacs`, the two repository reads, one update that never finishes). `then-restart.mjs` (also in `testbed-ha-stable.yml`, last): one tap each; the stuck update stops before the restart, two good ones end in exactly one restart and no second question. `agent-updates.mjs` batch case: an agent following the skill plans ONE `update.install` with `--then-restart`.
