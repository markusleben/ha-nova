# Scenario eval

Scripted scenarios per capability area, the deterministic half of the
scenario eval in `docs/work/2026-11-30-capability-roadmap-spec.md`.
`../scenarios.mjs` runs every `<area>.mjs` here against the test bed through
`ha-nova mcp` (stdio, no model, no API key) and reports a pass rate per area.
`testbed-ha-stable.yml` runs it after the gate lane; a red row fails the run,
and a release needs that run green on the commit it tags.

```bash
TESTBED_FILES=1 TESTBED_RADIO=1 npm run testbed:up   # RADIO: the Matter and Z-Wave stand-ins (../radio)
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
    name: "remove an old door sensor: typed, still there until the phone's OK, then gone", // what a person asked, then the outcome
    async run(t) {
      const plug = await t.keep("switch.smart_plug");                                  // beside the target: must not change
      const device = await t.until(() => findDoor(t), "setup: no door sensor");         // setup, with a deadline
      await t.change({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "config/device_registry/remove", device_id: device.id } }] },
        { tier: "typed", answer: "yes",                                                 // the ha_plan arguments, the tier, the person's answer
          held: async () => t.check(await findDoor(t), "removed before the tap") });   // nothing sent while the phone asks
      await t.until(async () => !(await findDoor(t)), "still there");                   // the end state, read back
      await plug();
    },
  },
];
```

(From `devices.mjs`, which also undoes its setup in `finally`.)

- `t.change(ha_plan arguments, { tier, answer, reasons })` plans one change
  and fails unless it plans at exactly `tier` (`ordinary`, `preview`,
  `typed`): too high or too low is a wrong-tier row and blocks the release.
  `reasons` lists codes that must be among the plan's reasons. `answer`:
  `"yes"` applies (a preview: the person's yes in chat; typed: OK on the
  linked fake iPhone), `"no"` declines (a preview is not applied; typed:
  Cancel on the phone, which must end in `CONFIRM_DECLINED`), none plans
  only; a "yes" passes only on `verified` or `accepted`. `held` runs
  while the phone's question is still open, before the tap. It returns
  `{ plan, applied }` (the MCP envelopes).
- `t.check(ok, what)` fails the scenario with `what`. `t.keep(...ids)`
  snapshots entity states and returns a check that fails if any changed.
  `t.until(fn, what, ms)` polls until `fn` returns something truthy (a
  device that joins, a window that closes; start from a baseline taken before
  the change so an early join isn't missed). `t.watch(eventType)` records
  Home Assistant events until the returned stop, for "nothing was sent".
- Reads and setup: `t.state(id)`, `t.entity(id)` (registry row),
  `t.ha(method, path, body)` (REST), `t.ws(type, payload)` (one WebSocket
  command), `t.service(domain, service, data)`, `t.sleep(ms)`.
- The bed's linked phone takes at most 10 asks an hour (`nova/src/http/gate-owners.ts`), and every typed `answer` is one. Over it, the ask never reaches the phone and the row times out. A new area proves its decline without the phone where it can (`t.plan(args)` for a plan that must be refused).
- An area in `RELEASE_AREAS` (`../scenarios.mjs`) must keep its file; a
  run without arguments fails without it. Add a new area there once it
  counts for releases.
- Leave the bed as `up.sh` left it: undo setup in `finally`, and check the
  undo where a later lane would trip over it. Scenarios run one after another,
  last in the job, on the phone lane's fresh Relay with the iPhone linked.
- Take the expected tier from the spec or a read-only check at a real home,
  never from what the code does today; a defect found outside the lanes adds
  the scenario that would have caught it.

A row also fails when a phone check fails, and the run fails when a seeded
secret (the Relay token, a Home Assistant token, a fake phone's webhook id)
appears anywhere in `ha-nova mcp`'s output; printed details are redacted. The rows go to `SCENARIO_REPORT` (default
`.state/scenario-eval.json`; the workflow uploads it as
`scenario-eval-<version>-<run>`) and, on GitHub, a table per area into the
job summary: scenarios, passed, pass rate, wrong tier, asks (a person's
answers: a preview's yes or no, a phone tap), and time.
