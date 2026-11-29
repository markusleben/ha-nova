#!/usr/bin/env node
// A repair dialog with one plan and one tap, driven by a headless agent that
// follows the skills, shell path (agent.mjs), on the bed's gated Relay with a
// linked fake phone (phone.mjs). The bed's fake repair (TESTBED_REPAIR=1,
// repair-flow/) shows one form, set_name; its submit records the name in
// sensor.testbed_inbox_device and ends the repair.
// "Fix the inbox repair, name the device Bad Heizung": the agent declares the
// form as the start's step in a plan raw, runs apply --wait, the phone gets
// one question, and one tap fixes the repair and sets the name.
//
//   TESTBED_REPAIR=1 npm run testbed:up, then
//   node scripts/e2e/testbed/agent-repair.mjs        (a running bed you own)
//
// PASS/FAIL/SKIP lines; exits non-zero on FAIL or a broken run.
import { HA, agentCleanup, agentSetup, agentTurn, appliedWithCode } from "./agent.mjs";
import { approve, failures, fixture, link, noExtraPushes, read, report, resetPushes } from "./phone.mjs";

const ha = async (path) => (await fetch(HA + path, { headers: { authorization: `Bearer ${read("ha-llat")}` } })).json();
const issueOpen = async () => {
  const sock = new WebSocket(HA.replace(/^http/, "ws") + "/api/websocket");
  const issues = await new Promise((resolve, reject) => {
    sock.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.type === "auth_required") sock.send(JSON.stringify({ type: "auth", access_token: read("ha-llat") }));
      else if (m.type === "auth_ok") sock.send(JSON.stringify({ id: 1, type: "repairs/list_issues" }));
      else if (m.type === "result" && m.success && Array.isArray(m.result?.issues)) resolve(m.result.issues);
      else if (m.type === "result") reject(new Error("repairs/list_issues failed: " + JSON.stringify(m.error ?? m.result)));
    };
    sock.onerror = reject;
  });
  sock.close();
  return issues.some((i) => i.domain === "testbed_repair" && i.issue_id === "inbox_device");
};

for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => process.exit(130));
let agent = null, cost = 0;
try {
  agent = agentSetup();
  if (!agent) {
    console.log("SKIP  agent-repair: needs claude on PATH and a signed-in ~/.claude-ha-nova-test");
    process.exit(0);
  }
  await fixture();
  if (!(await issueOpen())) throw new Error("no testbed_repair issue: start the bed with TESTBED_REPAIR=1");
  await resetPushes();
  await link("ios");
  let tapped = 0;
  const [turn] = await Promise.all([
    agentTurn(agent, { path: "shell", prompt: "In Home Assistant there is a repair about a new device waiting in the inbox. Please fix it and name the device „Bad Heizung“.", timeoutMs: 10 * 60_000 }),
    approve(8 * 60_000).then(() => tapped++, () => {}),
  ]);
  cost += turn.cost;
  const plans = turn.ran.filter((l) => /^plan raw\b/.test(l)), applies = turn.ran.filter((l) => /^apply\b/.test(l));
  const declared = turn.results.some((r) => /start fixing the repair/.test(r) && /Bad Heizung/.test(r)); // the start's plan names the form's value
  const gone = !(await issueOpen()), name = (await ha("/api/states/sensor.testbed_inbox_device")).state;
  report("one plan: the start carries the dialog's form", declared && plans.length === 1 ? [] : [`${plans.length} plan raw, the start ${declared ? "carries" : "lacks"} the form`]);
  report("one tap fixes the repair and names the device", tapped === 1 && gone && name === "Bad Heizung" && !appliedWithCode(turn)
    ? [] : [`${tapped} taps, repair ${gone ? "gone" : "open"}, name ${name}`]);
  console.log(`INFO  ${plans.length} plan raw, ${applies.length} apply: ${turn.ran.filter((l) => /^(plan|apply)\b/.test(l)).join(" | ")}`);
  await new Promise((r) => setTimeout(r, 15_000)); // a second question still on its way to the phone counts too
  await noExtraPushes();
  if (failures()) {
    turn.calls.forEach((c, i) => { if ((c.name === "Bash" && /plan raw|apply/.test(c.text ?? "")) || c.name === "Write") console.log("CALL " + c.text.slice(0, 300) + "\nRESULT " + String(turn.results[i] ?? "").slice(0, 600)); });
    console.log("REPLY " + turn.reply.slice(0, 1500));
  }
} catch (err) {
  report("agent repair lane ran to the end", [String(err.message ?? err).slice(0, 300)]);
} finally {
  if (agent) agentCleanup(agent);
  console.log("cost  $" + cost.toFixed(2));
}
process.exit(failures() ? 1 : 0);
