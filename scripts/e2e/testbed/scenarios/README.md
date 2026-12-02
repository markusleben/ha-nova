# Scenario eval

Scripted scenarios per capability area, the deterministic half of the
scenario eval in `docs/work/2026-11-30-capability-roadmap-spec.md`.
`../scenarios.mjs` runs every `<area>.mjs` here against the test bed through
`ha-nova mcp` (stdio, no model, no API key) and reports a pass rate per area.
`testbed-ha-stable.yml` runs it after the gate lane; a red row fails the run,
and a release needs that run green on the commit it tags.

```bash
TESTBED_FILES=1 npm run testbed:up
node scripts/e2e/testbed/scenarios.mjs            # every area
node scripts/e2e/testbed/scenarios.mjs devices    # one area
```

## Adding a scenario

Add an object to an area file, or a new `<area>.mjs` that default-exports
an array of them. Each area starts with one success and one refusal, abort,
or decline.

```js
export default [
  {
    name: "open the network for a new bulb: preview, closes on its own", // what a person asked, then the outcome
    async run(t) {
      const others = await t.keep("light.bed_light");                    // must not change
      await t.change({ kind: "call", service: "zha.permit", data: { duration: 120 } },
        { tier: "preview", answer: "yes" });                             // the ha_plan arguments, the tier, the person's answer
      t.check(/* read the end state back from Home Assistant */ true, "what went wrong");
      await others();
    },
  },
];
```

- `t.change(ha_plan arguments, { tier, answer, reasons })` plans one change
  and fails unless it plans at exactly `tier` (`ordinary`, `preview`,
  `typed`): too high or too low is a wrong-tier row and blocks the release.
  `reasons` lists codes that must be among the plan's reasons. `answer`:
  `"yes"` applies (a preview: the person's yes in chat; typed: OK on the
  linked fake iPhone), `"no"` declines (a preview is not applied; typed:
  Cancel on the phone, which must end in `CONFIRM_DECLINED`), none plans
  only. It returns `{ plan, applied }` (the MCP envelopes).
- `t.check(ok, what)` fails the scenario with `what`. `t.keep(...ids)`
  snapshots entity states and returns a check that fails if any changed.
- Reads and setup: `t.state(id)`, `t.entity(id)` (registry row),
  `t.ha(method, path, body)` (REST), `t.ws(type, payload)` (one WebSocket
  command), `t.service(domain, service, data)`, `t.sleep(ms)`.
- Leave the bed as `up.sh` left it: undo setup in `finally`, and check the
  undo where a later lane would trip over it. Scenarios run one after another,
  last in the job, on the phone lane's fresh Relay with the iPhone linked.
- Take the expected tier from the spec or a read-only check at a real home,
  never from what the code does today; a defect found outside the lanes adds
  the scenario that would have caught it.

Every row also fails when a seeded secret (the Relay token, a Home Assistant
token) appears in any MCP reply or in `ha-nova mcp`'s stderr, or when a
phone check fails. The rows go to `SCENARIO_REPORT` (default
`.state/scenario-eval.json`; the workflow uploads it as
`scenario-eval-<version>-<run>`) and, on GitHub, a table per area into the
job summary: scenarios, passed, pass rate, wrong tier, asks (a person's
answers: a preview's yes or no, a phone tap), and time.
