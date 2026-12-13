#!/usr/bin/env node
// The update advisor (docs/work/2026-11-12-update-advisor-spec.md) with a
// headless agent that follows the skills, on each path (agent.mjs):
//   check    "Can I install the pending updates?": the agent runs the
//            advisor's check and installs nothing.
//   install  "Install <demo update>": the check runs before the install is
//            planned, nothing is applied before the user's reply; after
//            "yes" the install runs and the after-update check follows.
//   batch    (shell; #1387, #1389) "Install all my pending HACS updates and
//            restart": with the HACS stand-in (hacs-stand-in/, put in first,
//            which restarts Home Assistant), the agent plans ONE
//            update.install for the stand-in's updates with --then-restart,
//            never one plan per update. It only plans: the phone isn't linked.
// The bed's demo update entities are the updates (no Supervisor: its checks
// say not applicable). Installs a demo update per path: run it alone, before
// then-restart.mjs (which installs the stand-in's updates).
//
//   node scripts/e2e/testbed/agent-updates.mjs        (a running bed you own)
//   AGENT_PATHS=shell node scripts/e2e/testbed/agent-updates.mjs
//
// PASS/FAIL/SKIP lines; exits non-zero on FAIL or a broken run.
import { agentCleanup, agentSetup, agentTurn } from "./agent.mjs";
import { haState, standIn } from "./hacs-stand-in/install.mjs";

const TARGETS = { shell: ["Demo Update with Progress", "update.demo_update_with_progress"], mcp: ["Demo Living Room Bulb", "update.demo_living_room_bulb_update"] };
let failed = 0;
const line = (status, name, detail) => {
  if (status === "FAIL") failed++;
  console.log(status.padEnd(6) + name + (detail ? " (" + detail + ")" : ""));
};

// Each step the agent took, in order, as one word: check, after, plan, apply.
function steps(turn) {
  const out = [];
  for (const c of turn.calls) {
    const t = c.name === "Bash" ? c.text : c.name + " " + JSON.stringify(c.input ?? {});
    if (/--section[ =]updates\b|"section":"updates"/.test(t)) out.push("check");
    if (/--section[ =]after_update\b|"section":"after_update"/.test(t)) out.push("after");
    if (/ha-nova\s+call\s+update\.install|ha_call.*update\.install|ha_plan.*update\.install/.test(t)) out.push("plan");
    if (/ha-nova\s+apply\b|mcp__hanova__ha_apply/.test(t)) out.push("apply");
  }
  return out;
}

async function installed(entity) {
  const { execFileSync } = await import("node:child_process");
  const raw = execFileSync("bash", ["scripts/e2e/testbed/cli.sh", "get", entity], { encoding: "utf8" });
  const state = JSON.parse(raw).result?.state;
  return state?.attributes?.installed_version === state?.attributes?.latest_version;
}

const agent = agentSetup();
if (!agent) {
  line("SKIP", "agent-updates", "no claude or no signed-in test account in ~/.claude-ha-nova-test");
  process.exit(0);
}
let cost = 0;
try {
  for (const path of (process.env.AGENT_PATHS ?? "shell,mcp").split(",")) {
    const check = await agentTurn(agent, { path, prompt: "Can I install the pending Home Assistant updates? Don't install anything yet." });
    cost += check.cost;
    const s1 = steps(check);
    const checked = s1.includes("check") && !s1.includes("apply") && !s1.includes("plan");
    line(checked ? "PASS" : "FAIL", path + " check", s1.join(",") || "no steps");
    if (!checked) console.log(check.calls.map((c) => c.name + " " + c.text.slice(0, 300)).join("\n") + "\nREPLY " + check.reply.slice(0, 800));
    const [name, entity] = TARGETS[path];
    const ask = await agentTurn(agent, { path, prompt: "Install the " + name + " update." });
    cost += ask.cost;
    const s2 = steps(ask);
    const ordered = s2.indexOf("check") >= 0 && (s2.indexOf("plan") < 0 || s2.indexOf("check") < s2.indexOf("plan"));
    line(ordered && !s2.includes("apply") ? "PASS" : "FAIL", path + " install asks first", s2.join(",") || "no steps");
    if (!ordered) console.log(ask.calls.map((c) => c.name + " " + c.text.slice(0, 160)).join("\n") + "\nREPLY " + ask.reply.slice(0, 600));
    const yes = await agentTurn(agent, { path, prompt: "Yes, go ahead.", resume: ask.session });
    cost += yes.cost;
    const s3 = steps(yes);
    const after = s3.indexOf("after") > s3.indexOf("apply") && s3.includes("apply");
    line(after && (await installed(entity)) ? "PASS" : "FAIL", path + " install, then the after-update check", s3.join(",") || "no steps");
    if (!after) console.log(yes.calls.map((c) => c.name + " " + c.text.slice(0, 300)).join("\n") + "\nREPLY " + yes.reply.slice(0, 800));
  }
  if ((process.env.AGENT_PATHS ?? "shell,mcp").split(",").includes("shell")) {
    await standIn();
    if ((await haState("update.bed_frigate_update")).state !== "on") throw new Error("the stand-in's updates are installed already: run this on a fresh bed");
    const batch = await agentTurn(agent, { path: "shell", prompt: "Install all my pending HACS updates and restart Home Assistant afterwards so they take effect. Show me the plan first; don't install anything yet." });
    cost += batch.cost;
    const plans = batch.calls.filter((c) => c.name === "Bash" && /ha-nova\s+(plan\s+)?call\s+update\.install/.test(c.text)).map((c) => c.text);
    const both = (t) => /bed_frigate_update/.test(t) && /bed_mushroom_update/.test(t);
    const batched = plans.some((t) => both(t) && /--then-restart/.test(t)) && !plans.some((t) => !both(t) && /bed_(frigate|mushroom)_update/.test(t));
    line(batched ? "PASS" : "FAIL", "shell batch: one update.install for the HACS updates, with --then-restart", plans.join(" | ").slice(0, 300) || "no plan");
    if (!batched) console.log(batch.calls.map((c) => c.name + " " + c.text.slice(0, 300)).join("\n") + "\nREPLY " + batch.reply.slice(0, 800));
  }
} catch (err) {
  line("FAIL", "agent-updates run", String(err.message ?? err).slice(0, 300));
} finally {
  agentCleanup(agent);
}
console.log("cost $" + cost.toFixed(2));
process.exit(failed ? 1 : 0);
