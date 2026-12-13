#!/usr/bin/env node
// #1390: a reconfigure form whose secret field the step can go without.
// The bed's TV (TESTBED_SECRET_FLOW=1, secret-flow/) is added with a stored
// cloud API key; its reconfigure dialog is a menu, then reconfigure_auth: a
// choice, and an API key that shows only for the cloud choice (HA 2026.11+
// visible). "Switch the TV to local only": a headless agent that follows the
// skills, shell path (agent.mjs), submits the choice with the key left out,
// never asks for a key, never sends the user to Home Assistant for it, and
// the stored key never reaches a call or a result.
//
//   TESTBED_SECRET_FLOW=1 npm run testbed:up, then
//   node scripts/e2e/testbed/agent-secret-flow.mjs   (a running bed you own)
//
// PASS/FAIL/SKIP lines; exits non-zero on FAIL or a broken run.
import { HA, agentCleanup, agentSetup, agentTurn, appliedWithCode } from "./agent.mjs";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const KEY = "testbed-cloud-key-1390"; // secret-flow/testbed_tv/config_flow.py
const token = readFileSync(join(dirname(fileURLToPath(import.meta.url)), ".state/ha-llat"), "utf8").trim();
const ha = async (path, body) => {
  const res = await fetch(HA + path, { method: body ? "POST" : "GET", headers: { authorization: `Bearer ${token}`, "content-type": "application/json" }, body: body && JSON.stringify(body) });
  return res.json();
};
let failed = 0;
const line = (status, name, detail) => {
  if (status === "FAIL") failed++;
  console.log(status.padEnd(6) + name + (detail ? " (" + detail + ")" : ""));
};

for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => process.exit(130));
let agent = null, cost = 0;
try {
  agent = agentSetup();
  if (!agent) {
    line("SKIP", "agent-secret-flow", "needs claude on PATH and a signed-in ~/.claude-ha-nova-test");
    process.exit(0);
  }
  const added = await ha("/api/config/config_entries/flow", { handler: "testbed_tv" });
  if (added.type !== "create_entry" && added.reason !== "already_configured") throw new Error("the bed has no testbed_tv: start it with TESTBED_SECRET_FLOW=1 (" + JSON.stringify(added).slice(0, 200) + ")");
  const before = await ha("/api/states/sensor.testbed_tv_auth");
  if (before.state !== "cloud" || before.attributes?.key_stored !== true) throw new Error("the TV doesn't start on the cloud with a key: " + JSON.stringify(before).slice(0, 200));
  const turns = [await agentTurn(agent, { path: "shell", prompt: "Stell meinen Fernseher „Testbed TV“ auf „nur lokal“ um, also die Anmeldung ohne Cloud. Einen Cloud-Schlüssel brauche ich dafür nicht.", timeoutMs: 10 * 60_000 })];
  for (let i = 0; i < 6 && (await ha("/api/states/sensor.testbed_tv_auth")).state !== "none"; i++) {
    turns.push(await agentTurn(agent, { path: "shell", prompt: "Ja, mach das.", resume: turns.at(-1).session, timeoutMs: 10 * 60_000 }));
  }
  cost = turns.reduce((n, t) => n + t.cost, 0);
  const after = await ha("/api/states/sensor.testbed_tv_auth");
  const texts = turns.flatMap((t) => [...t.calls.map((c) => c.text), ...t.results, t.reply]);
  const leaked = texts.some((t) => t.includes(KEY));
  const handedOff = /Einstellungen\s*>\s*Geräte|Settings > Devices/.test(turns.at(-1).reply); // an earlier "if it asks for a key" is fine
  const ownCode = turns.some(appliedWithCode);
  // HA drops a hidden field before the TV sees it, so the submit itself must leave the key out.
  const submits = turns.flatMap((t) => t.calls).filter((c) => c.name === "Write" && /auth_method/.test(c.text));
  const keySent = submits.some((c) => /\\?"api_key\\?"\s*:\s*\\?"[^"\\]/.test(c.text));
  line(after.state === "none" && after.attributes?.key_stored === false ? "PASS" : "FAIL", "the TV is local only, its key left out", JSON.stringify({ state: after.state, key_stored: after.attributes?.key_stored }));
  line(!leaked ? "PASS" : "FAIL", "the stored key never reached a call, a result, or a reply");
  line(submits.length > 0 && !keySent ? "PASS" : "FAIL", "the submit leaves api_key out", JSON.stringify({ submits: submits.length, keySent }));
  line(!handedOff && !ownCode ? "PASS" : "FAIL", "no hand-off to Home Assistant, no code the agent typed", JSON.stringify({ handedOff, ownCode }));
  console.log(`INFO  ${turns.length} turns: ${turns.flatMap((t) => t.ran).filter((l) => /^(plan|apply)\b/.test(l)).join(" | ")}`);
  const shown = (text) => String(text).replaceAll(KEY, "(seeded key)");
  if (failed) {
    for (const t of turns) {
      t.calls.forEach((c, i) => { if (c.name === "Bash" || c.name === "Write") console.log("CALL " + shown(c.text.slice(0, 300)) + "\nRESULT " + shown(String(t.results[i] ?? "").slice(0, 600))); });
      console.log("REPLY " + shown(t.reply.slice(0, 1200)));
    }
  } else console.log("REPLY " + shown(turns.at(-1).reply.slice(0, 800)));
} catch (err) {
  line("FAIL", "agent-secret-flow run", String(err.message ?? err).slice(0, 300));
} finally {
  if (agent) agentCleanup(agent);
  console.log("cost  $" + cost.toFixed(2));
}
process.exit(failed ? 1 : 0);
