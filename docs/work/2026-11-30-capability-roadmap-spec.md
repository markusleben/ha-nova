# Capability roadmap: cover every Home Assistant area, stay lean and reliable

Status: active

Date: 2026-11-30. Baseline: `main` 4fc4b9e4 (0.37, 0.38 queued). Parents: `2026-10-25-chat-parity-spec.md` (chat apps do what the CLI does), `2026-10-26-ha-ui-parity-spec.md` (everything the Home Assistant UI does), `2026-11-12-raw-typed-parity-spec.md` (one tier on every raw route). First phases: `2026-11-30-radio-pairing-spec.md` (#972), building on `2026-11-30-adopt-device-with-name-spec.md` and `2026-11-30-ids-from-device-name-spec.md`. KISS and safety review: gpt-6.2-sol (high); its findings are folded in.

## Goal

A household that is not technical can ask HA NOVA for anything Home Assistant can do, including the steps people find hardest (adding a radio device, finding out why a sensor drops), and every answer is safe by default and measurably reliable. Breadth grows in skills and tier rules, not in tools or Relay code.

## Where the gaps are

Areas already covered (ha-ui-parity, chat-parity) stay as they are. What is open, by household value per cost:

| Gap | Value | Cost | Relay source | App |
|---|---|---|---|---|
| Adding and removing Zigbee devices (ZHA, Zigbee2MQTT) | high: the first thing a new user gets stuck on | S–M | no | yes (gate: stricter call rules) |
| Adding Matter devices by code, Z-Wave by SmartStart | high | M | no | yes (gate) |
| Radio diagnostics: neighbours, routes, signal; rebuild routes | medium: "why does my sensor keep dropping" | S | no | yes (gate) |
| Everyday call speed (a lamp takes several seconds on a slow connection) | high | M | no | maybe |
| Small parity items: area and floor order, a condition or trigger test | low | S each | no | yes (gate) |
| A scenario eval that measures reliability per area | high (trust) | M | no | no |

Kept out on purpose, with the reason the skills already state: firing events, controller reset and network restore, Thread network writes, backup restore from chat, a code sandbox, an App API proxy, a person's own password and MFA.

## Lean guardrails

1. **No new MCP tool** unless `ha_call`, `ha_plan` kind `raw`, `ha_apply`, and `ha_read` cannot carry the request. A new kind or argument on the existing tools comes first; a new tool needs a written reason in its spec and a change to `TestMCPToolTextStable`.
2. **Breadth goes into skills and tier rules.** A new capability is a tier rule (`cli/tier_rules.go` for calls, `cli/plan_raw_tier.go` for raw writes, pinned by `TestPlanRawTierCoversEveryAllowlistedRequest`), an allowlist row in `cli/relay_raw_allow.go` where it is a raw request, confirmation lines in `cli/confirm_strings.*.json`, and skill text. Nothing else by default.
3. **The Relay stays dumb.** It forwards WS as passthrough and bounds `collect_events`; the tier lives in the CLI and the App's gate. The ceiling stays 13,600 lines (`scripts/check-docs.sh`), which leaves almost no room today, so every phase below plans zero Relay lines. A phase that turns out to need Relay code removes as many lines first or is redesigned.
4. **Skill word and route budgets are ratchets** (`tests/skills/skill-word-budget-contract.test.ts`, `route-context-budget-contract.test.ts`). New detail goes into a reference file loaded only on its route (`integration-setup/pairing.md`), registered in the budget contract; a raise needs a reason in the test and the PR.
5. **Every new write path gets the typed-floor review** before its PR: does it unlock, open, or disarm, directly or through an automation, scene, or script it triggers, including the events it fires (typed; an unreadable check is typed); does it delete (typed); can it carry or echo a secret, also in an error or a hash (redacted, echo refused); does an older App's gate rate it lower (it must refuse or keep it at least as strict); does a chat person below "Manage everything" reach it (never). Comfort is the default everywhere else: a write the user clearly asked for that admits nothing they didn't hold is a preview or calm, never typed "to be safe". Typed actions stay typed.
6. **One App bump per train.** Every new WS type needs the App's gate; it rides the train's single App promote, never a bump per item.

## Phases

Each phase is one train with one or two topics. The order is priority, not a start dependency: a phase may start while the one before waits for its train. Every phase adds its rows to the scenario eval (below) before its final.

### Phase 1: Zigbee pairing (ZHA and Zigbee2MQTT)

- **Ask:** "add my new Zigbee bulb and call it Flur Licht in the hallway", "is the network still open?", "close it", "remove the old door sensor".
- **Writes and tiers:** opening per D1 (recommended: preview, explicit duration, closed early once the device joined); Zigbee2MQTT per D5; closing ordinary; name and room as the adoption spec (calm or preview, typed where a place carry reaches an access consumer); the ids offer as the ids spec; every removal typed (`zha.remove` and its siblings since release/0.38). A join-triggered automation with a typed action raises the open to typed. The gate learns these stricter rules in the same train (App bump, `min_relay_version` raised), so an older App never rates them at preview. Details: `2026-11-30-radio-pairing-spec.md`.
- **Reliability bar:** bed scenarios on GitHub Actions with a fake ZHA integration and a Zigbee2MQTT bridge responder: open → join → close early → name and room; open → nothing joins → no device and the closing time stated; a device that joins before the first watch read is still found; a joined lock's unlock stays typed; removal held by the gate until the fake phone taps. Agent-driven bed run of the sentence above. Lane check: the rc agent lane gets the pairing row.
- **Stays out:** groups and bindings, channel and network settings, coordinator firmware.

### Phase 2: Matter by code and Z-Wave SmartStart

- **Ask:** "add the Matter plug, the code is 3497-011-2332", "move my sensor from the app it's in now to Home Assistant", "add this Z-Wave switch" (QR text pasted), "remove the dead Z-Wave switch".
- **Writes and tiers:** commissioning one device by code (network only) and SmartStart provisioning: preview; unprovisioning ordinary; removing one failed Z-Wave device: typed. Codes, DSKs, and QR strings are secrets (pairing spec → Secrets).
- **Reliability bar:** bed scenarios with fake `matter` and `zwave_js` integrations: a code commissioned and its digits found in no log, output, activity row, or gate log, on success and on error; `network_only: false` refused; SmartStart provisioned and joined; an older gate refuses the new types. Lane check: rc agent lane row "add the Matter plug with this code".
- **Stays out:** classic Z-Wave inclusion, exclusion, and S2 PIN entry (D3), Bluetooth commissioning of new Matter devices (the Home Assistant phone app), sharing a device out to another app, Z-Wave configuration parameters.

### Phase 3: Radio health

- **Ask:** "why does my hallway sensor keep going offline", "which Zigbee devices have a weak signal", "fix the routes".
- **Writes and tiers:** reads ordinary (neighbours and signal from the stack's own reads); a topology scan or a route rebuild: preview (they change nothing a person relies on and finish on their own).
- **Reliability bar:** bed scenarios: a weak-signal device named from the fake's neighbour data; a rebuild previewed and sent once. Lane check: the check-up agent run gets one radio question.
- **Stays out:** channel changes, network restore, re-interviewing (own spec).

### Phase 4: Everyday speed

- **Ask:** nothing new; "turn on the lamp" gets faster.
- **Writes and tiers:** unchanged. The tier engine keeps every check; time comes from fewer and batched reads. A cached read may decide a tier only with a proof that it is still fresh.
- **Reliability bar:** the bed's slow-check regression gets a time budget per row on the bed; the maintainer's home timing is his own observation, never a test run against it. No tier may drop to gain time (a wrong-tier row fails the eval).
- **Stays out:** skipping checks for speed.

### Phase 5: Small parity bundle

- **Ask:** "put the garage floor last", "would this condition be true right now?".
- **Writes and tiers:** area and floor order: preview; condition and trigger tests: read.
- **Reliability bar:** one bed scenario each.

### Later, own specs

App repositories (a Supervisor allowlist change, so a Relay change), dashboard screenshots (a renderer is large for a "show me how it looks" answer), longer per-item edit history, sharing a Matter device to another app, classic Z-Wave inclusion (D3 B).

## Reliability made measurable: the scenario eval

Scripted scenarios per capability area, run on the test bed on GitHub Actions (standard runners are free for this public repository), with one pass rate per area per release. Kept small on purpose: a few strong scenarios beat many shallow ones.

- **Shape.** `scripts/e2e/testbed/scenarios/<area>.mjs`, two scenarios per area to start: one representative success and one refusal, abort, or expiry. They drive `ha-nova mcp` over stdio (the tool contract a desktop client sends; no model involved), so they are deterministic and cost nothing; one row per release goes through the chat bridge and the fake phone, where the person's identity and the ask path differ. Each states its oracle: the intended end state read back from Home Assistant, the tier it must plan at, how many times a person answers (from the friction table), named things outside the target that must not change, and that no secret appears in any output. Malformed shapes, chat levels, an older gate, and redaction stay in focused Go and contract tests, not in the eval.
- **Areas.** control, automations and scripts, scenes, helpers, dashboards, organize, devices and integrations, Marketplace, Apps, backups, updates, energy, calendars and to-dos, notifications, and each radio phase as it lands: about 30 scenarios, a few minutes.
- **When.** A step in the existing `testbed-ha-stable.yml` job: weekly, on dispatch, and on the commit being tagged (release evidence next to the disposable-HA run).
- **What is tracked.** Pass rate per area (bar: 100 %; a red scenario blocks the tag), wrong-tier rows (bar: 0; a lower tier than expected is a P1), asks per action against the friction table, and time to done, as counts in the job summary. The release-prep PR body states the pass rate per area.
- **Agent subset.** One sentence per skill that changed in the train, through the existing headless-agent harness (`scripts/e2e/testbed/agent.mjs`) at each release candidate on the maintainer's machine, next to the existing agent runs. Sentences that must wait for a person run three times and must wait every time. Tokens per sentence are recorded, which turns the claim that on-demand skills cost less context into a number. A hosted run needs a test API key with a spend cap (D6).
- **Growth.** Every defect found outside the lanes (a real home, a phone test, a user report) adds the scenario that would have caught it, before the next final.

## Decisions (Markus, 30.11.2026: all option A)

In his words: "Ja, alle Empfehlungen übernehmen."

- **D1 Tier for opening a Zigbee network** (pairing spec): A) preview, explicit duration, closed early, raised to typed by a join-triggered typed consumer (recommended); B) preview, typed while the network holds a lock, alarm panel, or access cover; C) typed always. **Decided: A** (Markus, 30.11.2026).
- **D2 Default join window:** A) 120 s, up to 254 on request (recommended); B) 254 s. **Decided: A** (Markus, 30.11.2026).
- **D3 Z-Wave:** A) SmartStart only, classic inclusion and exclusion in the Home Assistant UI (recommended); B) also classic inclusion after a design that binds the S2 questions to the confirmed request. **Decided: A** (Markus, 30.11.2026).
- **D4 Matter:** A) codes for devices already on the network, new Bluetooth devices via the phone app (recommended); B) wait for a Bluetooth route. **Decided: A** (Markus, 30.11.2026).
- **D5 Zigbee2MQTT tier:** A) the D1 tier under a strict shape and listener check (recommended); B) keep typed. **Decided: A** (Markus, 30.11.2026).
- **D6 Scenario eval:** A) deterministic scenarios on GitHub Actions every release, the agent subset at each release candidate on the maintainer's machine (recommended: no running cost); B) also the agent subset on GitHub Actions with a capped test API key. **Decided: A** (Markus, 30.11.2026).
- **D7 Phase order:** A) 1 Zigbee, 2 Matter and Z-Wave SmartStart, 3 radio health, 4 speed, 5 parity bundle, with the eval's first slice landing on `main` before phase 1's final (recommended); B) speed first, then the radios. **Decided: A** (Markus, 30.11.2026).

## Known limits

- Fakes on the bed prove HA NOVA's side (plan, tier, gate, watch, redaction), not a radio's behaviour; real radios stay a maintainer row on his own hardware.
- A deterministic scenario proves the tools, not whether a model picks the right skill; the agent subset covers that with fewer rows.
- Reach (how people find and install HA NOVA, and which chat clients it supports) is a separate track and not part of this roadmap.
