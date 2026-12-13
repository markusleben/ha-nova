#!/usr/bin/env node
// --then-restart lane (#1389; docs/work/2026-12-13-updates-one-confirmation-spec.md)
// on a running bed, through its gated Relay and the phone fixture (phone.mjs):
//
//   npm run testbed:up
//   node scripts/e2e/testbed/then-restart.mjs
//
// Installs the HACS stand-in first (hacs-stand-in/: update entities on
// platform hacs; one of them never finishes), which restarts Home Assistant
// once to load it; on a fresh bed only (its updates must still be pending).
// Then two plans, each confirmed with ONE tap:
//   - the update that never finishes: the CLI stops before the restart
//     (FOLLOW_UP_STOPPED) and Home Assistant is not restarted;
//   - two updates: both arrive, check_config is valid, and Home Assistant
//     restarts exactly once; no second question on the phone.
// Restarts the bed's Home Assistant: run it last. PASS/FAIL lines; exits
// non-zero on any FAIL.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { haState as state, standIn, starts } from "./hacs-stand-in/install.mjs";
import { approve, cli, failures, fixture, link, noExtraPushes, report, resetPushes } from "./phone.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const STRINGS = JSON.parse(readFileSync(join(HERE, "../../../cli/confirm_strings.en.json"), "utf8"));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function waitFor(what, check, ms) {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(1000)) {
    if (await check().catch(() => false)) return;
  }
  throw new Error(`timed out waiting for ${what}`);
}

async function planAndTap(name, ids) {
  const planned = JSON.parse((await cli(["plan", "call", "update.install", ...ids, "--skill", "ha-nova:updates", "--then-restart"]).done).stdout || "{}");
  report(`${name}: one typed plan through the Relay, naming the check and the restart`,
    planned.tier === "typed" && planned.plan?.channel === "relay" && planned.say?.includes(STRINGS["reason.then_restart"]) ? [] : [`tier ${planned.tier}, channel ${planned.plan?.channel}, error ${JSON.stringify(planned.error)}, say ${planned.say}`]);
  const run = cli(["apply", "--plan", planned.plan.id, "--wait"]);
  const asked = await approve(60_000);
  report(`${name}: the one question names the restart`, /restart/i.test(JSON.stringify(asked.body)) ? [] : [JSON.stringify(asked.body)]);
  const done = await run.done;
  return { code: done.code, out: JSON.parse(done.stdout || "{}") };
}

for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => process.exit(130));
try {
  await standIn();
  if ((await state("update.bed_frigate_update")).state !== "on") throw new Error("the stand-in's updates are installed already: run this lane on a fresh bed");
  await fixture();
  await resetPushes();
  await link("ios");

  let before = starts();
  const stuck = await planAndTap("an update that never finishes", ["update.bed_broken_update"]);
  await sleep(3000);
  report("an update that never finishes: stopped before the restart, Home Assistant not restarted",
    stuck.code === 6 && stuck.out.error?.code === "FOLLOW_UP_STOPPED" && starts() === before && (await state("update.bed_broken_update")).state === "on"
      ? [] : [`exit ${stuck.code}, error ${JSON.stringify(stuck.out.error)}, starts ${starts()} (was ${before})`]);

  before = starts();
  const both = await planAndTap("two updates", ["update.bed_frigate_update", "update.bed_mushroom_update"]);
  report("two updates: both verified, then the restart", both.code === 0 && both.out.status === "verified" && both.out.verification?.length === 2 && both.out.verification.every((r) => r.outcome === "verified")
    ? [] : [`exit ${both.code}, status ${both.out.status}, error ${JSON.stringify(both.out.error)}, rows ${JSON.stringify(both.out.verification)}`]);
  await waitFor("Home Assistant back after the restart", async () => starts() === before + 1 && (await state("update.bed_mushroom_update")).state === "off", 240_000).catch(() => null);
  const frigate = await state("update.bed_frigate_update"), mushroom = await state("update.bed_mushroom_update");
  report("Home Assistant restarted exactly once and kept both updates", starts() === before + 1 && frigate.state === "off" && mushroom.state === "off"
    ? [] : [`starts ${starts()} (was ${before}), frigate ${frigate.state}, mushroom ${mushroom.state}`]);
  await noExtraPushes();
} catch (err) {
  report("then-restart lane ran to the end", [err.message]);
}
process.exit(failures() ? 1 : 0);
