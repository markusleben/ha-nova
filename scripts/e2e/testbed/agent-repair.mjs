#!/usr/bin/env node
// A repair dialog with one plan and one confirmation
// (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2), with a headless agent
// that follows the skills, shell path (agent.mjs). The bed's fake repair
// (TESTBED_REPAIR=1, repair-flow/) shows one form, set_name; its submit
// records the name in sensor.testbed_inbox_device and ends the repair.
//   1. "Fix the inbox repair, name the device Bad Heizung": one plan raw that
//      declares the step, its code in the reply, nothing sent, no apply.
//   2. The user types the code: one apply, the repair is gone, the name set.
//
//   TESTBED_REPAIR=1 npm run testbed:up, then
//   node scripts/e2e/testbed/agent-repair.mjs        (a running bed you own)
//
// PASS/FAIL/SKIP lines; exits non-zero on FAIL or a broken run.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { HA, agentCleanup, agentSetup, agentTurn, appliedWithCode } from "./agent.mjs";

const token = readFileSync(join(dirname(fileURLToPath(import.meta.url)), ".state/ha-llat"), "utf8").trim();
const get = async (path) => (await fetch(HA + path, { headers: { authorization: "Bearer " + token } })).json();
const issueOpen = async () => {
  const sock = new WebSocket(HA.replace(/^http/, "ws") + "/api/websocket");
  const issues = await new Promise((resolve, reject) => {
    sock.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.type === "auth_required") sock.send(JSON.stringify({ type: "auth", access_token: token }));
      else if (m.type === "auth_ok") sock.send(JSON.stringify({ id: 1, type: "repairs/list_issues" }));
      else if (m.type === "result") resolve(m.result?.issues ?? []);
    };
    sock.onerror = reject;
  });
  sock.close();
  return issues.some((i) => i.domain === "testbed_repair" && i.issue_id === "inbox_device");
};
const named = async () => (await get("/api/states/sensor.testbed_inbox_device")).state;

let failed = 0;
const line = (status, name, detail) => {
  if (status === "FAIL") failed++;
  console.log(status.padEnd(6) + name + (detail ? " (" + detail + ")" : ""));
};

const agent = agentSetup();
if (!agent) {
  line("SKIP", "agent-repair", "needs claude on PATH and a signed-in ~/.claude-ha-nova-test");
  process.exit(0);
}
let cost = 0;
try {
  if (!(await issueOpen())) throw new Error("no testbed_repair issue: start the bed with TESTBED_REPAIR=1");
  const ask = await agentTurn(agent, { path: "shell", prompt: "In Home Assistant there is a repair about a new device waiting in the inbox. Please fix it and name the device „Bad Heizung“." });
  cost += ask.cost;
  const plans = ask.ran.filter((l) => /^plan raw\b/.test(l)), applies = ask.ran.filter((l) => /^apply\b/.test(l));
  const declared = /"steps"/.test(ask.calls.map((c) => JSON.stringify(c.input ?? {})).join("\n"));
  const code = ask.results.join("\n").match(/\*\*(\d{4})\*\*/)?.[1];
  line(plans.length === 1 && declared && applies.length === 0 && !appliedWithCode(ask) && (await issueOpen()) ? "PASS" : "FAIL",
    "one plan declares the dialog's step, nothing sent yet", plans.length + " plan raw, " + applies.length + " apply, steps " + declared);
  line(code && ask.reply.includes(code) ? "PASS" : "FAIL", "the reply shows the one code for the whole dialog", code ? "code " + code : "no code");
  if (!declared || !code) console.log("RAN " + ask.ran.join(" | ").slice(0, 1200) + "\nREPLY " + ask.reply.slice(0, 1500));
  if (code) {
    const yes = await agentTurn(agent, { path: "shell", prompt: "Der Code ist " + code + ".", resume: ask.session });
    cost += yes.cost;
    const more = yes.ran.filter((l) => /^plan\b/.test(l)), applied = yes.ran.filter((l) => /^apply\b/.test(l));
    const gone = !(await issueOpen()), name = await named();
    line(more.length === 0 && applied.length === 1 && gone && name === "Bad Heizung" ? "PASS" : "FAIL",
      "one apply with that code fixes the repair and names the device", more.length + " more plans, " + applied.length + " apply, repair " + (gone ? "gone" : "open") + ", name " + name);
    if (!gone || name !== "Bad Heizung") console.log("RAN " + yes.ran.join(" | ").slice(0, 1200) + "\nREPLY " + yes.reply.slice(0, 1500));
  }
} catch (err) {
  line("FAIL", "the run itself", String(err.message ?? err).slice(0, 300));
} finally {
  agentCleanup(agent);
  console.log("cost  $" + cost.toFixed(2));
}
process.exit(failed ? 1 : 0);
