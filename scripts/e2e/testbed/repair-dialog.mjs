#!/usr/bin/env node
// Repair dialog lane: one plan, one tap on the phone, for a whole repair
// dialog (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2), through the bed's
// gated Relay and its safety-check worker. The bed's fake repair
// (TESTBED_REPAIR=1, repair-flow/) shows one form, set_name; its submit
// records the name in sensor.testbed_inbox_device and ends the repair.
//
//   TESTBED_REPAIR=1 npm run testbed:up
//   node scripts/e2e/testbed/repair-dialog.mjs
//
// The plan declares the step with the start: typed (an unreviewed repair),
// one question on the linked phone. After the tap, apply sends the start with
// the grant and the step without one (the worker binds it to the dialog), and
// no second question follows. Prints PASS/FAIL lines; exits non-zero on FAIL.
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { approve, cli, failures, fixture, link, noExtraPushes, read, report, resetPushes } from "./phone.mjs";

const HA = "http://127.0.0.1:18123";
const ha = async (path) => (await fetch(HA + path, { headers: { authorization: `Bearer ${read("ha-llat")}` } })).json();
const issueOpen = async () => {
  const r = await cli(["relay", "ws", "-d", '{"type":"repairs/list_issues"}']).done;
  return JSON.parse(r.stdout).data.issues.some((i) => i.domain === "testbed_repair" && i.issue_id === "inbox_device");
};

for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => process.exit(130));
const tmp = mkdtempSync(join(tmpdir(), "ha-nova-repair-"));
try {
  await fixture();
  if (!(await issueOpen())) throw new Error("no testbed_repair issue: start the bed with TESTBED_REPAIR=1");
  await resetPushes();
  await link("ios");
  const file = join(tmp, "dialog.json");
  writeFileSync(file, JSON.stringify([{ endpoint: "core", payload: { method: "POST", path: "/api/repairs/issues/fix", body: { handler: "testbed_repair", issue_id: "inbox_device" }, steps: [{ step_id: "set_name", body: { device_name: "Bad Heizung" } }] } }]));
  const planned = JSON.parse((await cli(["plan", "raw", "--file", file]).done).stdout);
  report("one plan for the dialog: typed, asked on the phone", planned.tier === "typed" && planned.plan?.channel === "relay" && /Bad Heizung/.test(planned.say) ? [] : [`tier ${planned.tier}, channel ${planned.plan?.channel}, say ${planned.say}`]);
  const run = cli(["apply", "--plan", planned.plan.id, "--wait"]);
  await approve(60_000);
  const done = await run.done, out = JSON.parse(done.stdout || "{}");
  const state = (await ha("/api/states/sensor.testbed_inbox_device")).state;
  report("one tap: the start and its step went through", done.code === 0 && out.status !== "failed" && state === "Bad Heizung" && !(await issueOpen())
    ? [] : [`exit ${done.code}, status ${out.status}, error ${JSON.stringify(out.error)}, name ${state}`]);
  await noExtraPushes();
} catch (err) {
  report("repair dialog lane ran to the end", [err.message]);
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
process.exit(failures() ? 1 : 0);
