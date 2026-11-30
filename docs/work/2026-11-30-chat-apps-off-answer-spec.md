# A clear answer when chat apps are off

Status: active

Date: 2026-11-30. Issue MAR-354. Target: 0.39 candidate. Owner: `docs/reference/chat-apps.md`, the NOVA page's chat-apps text (`nova/`), and the Home Assistant integration's 404 text (`nova/integration/ha_nova/__init__.py`) for the recommended scope; the App ↔ integration contract only under D1 C.

## Problem

A chat app pointed at a home whose chat apps are off signs in to Home Assistant without trouble (Home Assistant's own sign-in works for any user), then gets a 404 on `/api/ha_nova/mcp`. ChatGPT shows only "could not update this app". Nothing tells the user that this home has chat apps off, or that the address belongs to another home.

Today:

- **Turned off:** the App stops the bridge, revokes the bridge's access, deletes its Supervisor discovery message (Home Assistant removes the `ha_nova` entry with it), and deletes the integration folder. The integration's code stays loaded until Home Assistant restarts, so until then the view answers `404 {"message": "Not found"}`; after a restart there is no view and Home Assistant answers its own 404.
- **Never turned on:** Home Assistant has no HA NOVA code at all; only its own 404 can answer. No change inside HA NOVA reaches this case.

## Recommended for 0.39 (D1 A): say it where people look, change no contract

1. **Docs** (`docs/reference/chat-apps.md` → troubleshooting): "Claude or ChatGPT signed in, then shows an error or 'could not update this app': the address belongs to a home whose chat apps are off, or to another home. Open NOVA in the home you want, then Chat apps, and use the address shown there."
2. **NOVA page, chat apps off:** one line under the switch: "Claude or ChatGPT can't reach this home while chat apps are off. If one still has this home's address, remove it there or turn chat apps on."
3. **The view's 404 until the next restart:** the text becomes "HA NOVA chat apps are off in this Home Assistant. To use them, open NOVA in Home Assistant, then Chat apps, and turn them on." Status stays 404, the integration still never reads a body, and the order of checks stays (no entry → this answer; then sign-in, `authSig`, and system-user checks as today).

No new write, no confirmation change, and no new contract: MCP tool text, `chat-apps.json`, `phone-links.json`, `min_relay_version`, and App ↔ CLI routes don't change. A rollback shows the old texts.

## A persistent sign after off (D1 C): why not now

The idea was to keep the integration loaded while chat apps are off and answer every request with that text. The review found three problems that make it bigger and riskier than its gain:

- **It weakens the restore guard.** On start-up the App treats "`/data` says on, but Home Assistant has no HA NOVA folder" as a restore that rewound `/data`, and turns chat apps off (`boot` in `chat-apps.ts`). A kept folder hides that signal: a backup restored with chat apps on would start the bridge and publish its secret again, although the owner turned them off. An App rolled back to today's version, which only checks that the folder exists, would do the same. It would need an off marker that every App version honours, so a separate folder or domain, and that brings two views on one path.
- **It breaks older CLIs.** CLI 0.38 and older count any `ha_nova` entry as chat apps being held: `chat-apps off` would end with "Home Assistant still has HA NOVA for chat apps. Run ha-nova chat-apps off again." every time, and `status` would print the "add to Claude" lines while chat apps are off. That changes behavior already in `main`.
- **The first upgrade can't use it.** Rewriting the folder doesn't replace the code Home Assistant already runs; the running config flow refuses an off message until the next restart. A reused discovery uuid takes Home Assistant's update path, which merges data, so an off entry could keep the old secret unless the data is fully replaced.

And nobody knows yet whether Claude or ChatGPT show a server's error text at all; ChatGPT showed only its own text for Markus's 404.

If D1 C is chosen later, its spec must cover: an off marker that wins over a restored `enabled: true` in every App version (rollback included), full data replacement in both directions, the older-CLI behavior decided by Markus, the `authSig` and system-user checks before the off answer, an explicit status signal instead of the entry title (titles can be renamed), and a host check first.

## CLI, App, integration, and Relay split (D1 A)

- **Docs:** the troubleshooting line.
- **App (NOVA page):** the off line, from the page's own text catalog.
- **Integration:** the 404 text only.
- **CLI, Relay core, skills:** nothing.

## Tests and lane checks

- `tests/ha_integration/test_ha_nova.py`: with no entry, POST, GET, and DELETE answer 404 with the new text; a signed-in request with an entry is forwarded as today; `authSig` and system users are refused as today.
- NOVA page test (`tests/http/nova-page-*.test.ts`): the off line shows only while chat apps are off.
- Lane check (this escaped to a real home): the bed's chat-apps row turns chat apps off and checks that a signed-in POST to `/api/ha_nova/mcp` gets 404 with the text, as a GitHub dispatch (`testbed-ha-stable.yml`, no agent needed).
- Host check (maintainer, before deciding D1 C): point Claude and ChatGPT at a home whose chat apps were just turned off (before a restart) and note what each shows.

## Decisions (Markus, 30.11.2026: all option A)

In his words: "Ja, alle Empfehlungen übernehmen."

- **D1 What changes.** A) Docs, NOVA page line, and the clearer 404 text until the next restart (recommended: small, no contract change, no rollback risk). B) Docs and NOVA page only. C) The persistent sign after off, with the constraints above, as its own spec after the host check (not recommended now: it weakens the restore guard and breaks CLI 0.38 and older). **Decided: A** (Markus, 30.11.2026).
- **D2 Host check.** A) Markus runs the check above once on a throwaway or his own home after turning chat apps off there (recommended; it decides whether a server text is worth anything). B) Skip it and stay with D1 A or B. **Decided: A** (Markus, 30.11.2026).

## Known limits

- A home that never had chat apps on still answers Home Assistant's own 404; only the docs line helps there.
- After a restart, a turned-off home answers Home Assistant's own 404 too (D1 A covers only the time until then).
- A host may show its own generic error instead of any server text.
- The App writes the integration folder only when chat apps are turned on, so the new 404 text reaches a home after its next turn-on with the updated App.
