#!/usr/bin/env node
// Scenario eval (docs/work/2026-11-30-capability-roadmap-spec.md, "Reliability
// made measurable"): scripted scenarios per capability area, no model, no API
// key. Each drives `ha-nova mcp` over stdio, the tool contract a desktop AI
// app sends, and states its own oracle: the tier every change must plan at
// (higher or lower is a FAIL and a wrong-tier row), the person's answers,
// the end state read back from Home Assistant, things beside the target that
// must stay as they were, and no seeded secret in any output.
//
//   TESTBED_FILES=1 npm run testbed:up && node scripts/e2e/testbed/scenarios.mjs [area ...]
//
// Scenarios live in scenarios/<area>.mjs (format: scenarios/README.md). On
// the bed's gated Relay a typed change asks the phone lane's fake iPhone
// (phone.mjs: a fresh Relay, then the link); "yes" taps its button, "no" its
// Cancel. Writes the rows to SCENARIO_REPORT (default .state/scenario-eval.json)
// and a table per area to GITHUB_STEP_SUMMARY when set. Prints PASS/FAIL per
// scenario; exits non-zero on any FAIL. testbed-ha-stable.yml runs it last.
import { spawn } from "node:child_process";
import { appendFileSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { approve, failures as phoneFailures, fixture, link, noExtraPushes, read, resetPushes } from "./phone.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const STATE = join(HERE, ".state");
const HA = "http://127.0.0.1:18123";
const REPORT = process.env.SCENARIO_REPORT || join(STATE, "scenario-eval.json");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const LLAT = read("ha-llat");

async function ha(method, path, body) {
  const res = await fetch(HA + path, { method, headers: { authorization: `Bearer ${LLAT}`, "content-type": "application/json" }, body: body && JSON.stringify(body) });
  if (!res.ok) throw new Error(`${method} ${path}: HTTP ${res.status} ${(await res.text()).slice(0, 200)}`);
  return res.status === 204 ? null : res.json();
}
// One WebSocket command (registries and helpers have no REST API).
async function ws(type, payload = {}) {
  const socket = new WebSocket(HA.replace(/^http/, "ws") + "/api/websocket");
  try {
    return await new Promise((resolve, reject) => {
      socket.onerror = () => reject(new Error("Home Assistant's WebSocket failed"));
      socket.onmessage = (event) => {
        const m = JSON.parse(event.data);
        if (m.type === "auth_required") socket.send(JSON.stringify({ type: "auth", access_token: LLAT }));
        else if (m.type === "auth_ok") socket.send(JSON.stringify({ id: 1, type, ...payload }));
        else if (m.id === 1) m.success ? resolve(m.result) : reject(new Error(`${type}: ${m.error?.message}`));
      };
    });
  } finally {
    socket.close();
  }
}

// ha-nova mcp in its own home (testbed:down removes it), windows off.
const HOME = join(STATE, `eval-home-${Date.now()}`);
mkdirSync(join(HOME, ".config/ha-nova"), { recursive: true, mode: 0o700 });
writeFileSync(join(HOME, ".config/ha-nova/config.json"), JSON.stringify({ ha_url: HA, relay_base_url: "http://127.0.0.1:18791", confirm_window: "off" }), { mode: 0o600 });
writeFileSync(join(HOME, ".test-relay-token"), read("relay-token"), { mode: 0o600 });
const mcp = spawn("bash", [join(HERE, "cli.sh"), "mcp"], { env: { ...process.env, TESTBED_CLI_HOME: HOME }, stdio: ["pipe", "pipe", "pipe"] });
const replies = new Map();
let buf = "", stderr = "", lastId = 0, said = []; // said: every MCP reply text and stderr of the running scenario
mcp.stderr.on("data", (d) => { stderr += d; said.push(String(d)); });
mcp.stdout.on("data", (d) => {
  for (buf += d; buf.includes("\n"); buf = buf.slice(buf.indexOf("\n") + 1)) {
    try { const m = JSON.parse(buf.slice(0, buf.indexOf("\n"))); replies.get(m.id)?.(m); } catch { /* not a reply */ }
  }
});
const rpc = (method, params) => new Promise((done) => {
  const id = ++lastId;
  replies.set(id, done);
  setTimeout(() => done({ error: { message: "no answer from ha-nova mcp in 3 min" } }), 180_000);
  mcp.stdin.write(JSON.stringify({ jsonrpc: "2.0", id, method, params }) + "\n");
});
async function tool(name, args) {
  const reply = await rpc("tools/call", { name, arguments: args });
  said.push(JSON.stringify(reply));
  if (!reply.result?.structuredContent) throw new Error(`${name}: ${reply.error?.message ?? (reply.result?.content?.[0]?.text ?? "no result").slice(0, 300)}`);
  return reply.result.structuredContent;
}

// What a scenario gets. change() plans one change, checks its tier, then
// answers as the person would and applies: "yes" (a preview: the person's
// yes in chat; typed: the phone's button), "no" (a preview: not applied;
// typed: Cancel on the phone, CONFIRM_DECLINED), none: plan only.
function context(row) {
  const fail = (what) => { throw new Error(what); };
  const t = {
    ha, ws, sleep,
    check: (ok, what) => ok || fail(what),
    state: (id) => ha("GET", "/api/states/" + id),
    service: (domain, service, data) => ha("POST", `/api/services/${domain}/${service}`, data),
    entity: (id) => ws("config/entity_registry/get", { entity_id: id }),
    // Snapshot of entities beside the target; the returned check fails on any state or attribute change.
    keep: async (...ids) => {
      const now = () => Promise.all(ids.map(async (id) => JSON.stringify((({ state, attributes }) => ({ state, attributes }))(await t.state(id)))));
      const before = await now();
      return async () => {
        const after = await now();
        ids.forEach((id, i) => t.check(after[i] === before[i], `${id} changed: ${before[i].slice(0, 120)} -> ${after[i].slice(0, 120)}`));
      };
    },
    async change(args, { tier, answer, reasons = [] }) {
      const plan = await tool("ha_plan", args);
      const got = plan.tier ?? plan.error?.code ?? plan.status ?? "-";
      const codes = (plan.reasons ?? []).map((r) => r.code);
      row.tiers.push(`${tier}${got === tier ? "" : "≠" + got}`);
      if (got !== tier) {
        if (plan.tier) row.wrong_tier = true;
        fail(`planned ${got}, want ${tier} (reasons ${codes.join(",") || "-"}${plan.error ? ": " + plan.error.message : ""})`);
      }
      for (const code of reasons) t.check(codes.includes(code), `reason ${code} missing (reasons ${codes.join(",") || "-"})`);
      if (!answer) return { plan };
      if (tier !== "ordinary") row.asks++;
      if (tier === "preview" && answer === "no") return { plan };
      const id = plan.plan?.id ?? t.check(false, "no plan id");
      let tapped;
      if (tier === "typed") {
        t.check(plan.plan.channel === "relay" && plan.plan.code === undefined, `a typed plan asks the linked phone (channel ${plan.plan.channel}, ${plan.plan.code ? "a code" : "no code"})`);
        tapped = approve(90_000, 0, answer === "no" ? 1 : 0).then(() => "", (err) => err.message);
      }
      let applied = {};
      for (let i = 0; i < 6 && [undefined, "applying", "waiting_for_approval"].includes(applied.status) && !applied.error; i++) applied = await tool("ha_apply", { plan_id: id });
      const phone = tapped ? await tapped : "";
      t.check(!phone, `the phone: ${phone}`);
      if (answer === "no") t.check(applied.error?.code === "CONFIRM_DECLINED", `Cancel ends in CONFIRM_DECLINED, got ${applied.status ?? "-"} ${applied.error?.code ?? ""}`);
      else t.check(!applied.error && !["failed", "applying", "waiting_for_approval"].includes(applied.status), `apply ${applied.status ?? "-"} ${applied.error?.code ?? ""} ${applied.error?.message ?? ""}`);
      return { plan, applied };
    },
  };
  return t;
}

const wanted = process.argv.slice(2);
const areas = readdirSync(join(HERE, "scenarios")).filter((f) => f.endsWith(".mjs")).map((f) => f.slice(0, -4)).filter((a) => !wanted.length || wanted.includes(a)).sort();
const rows = [];
let crashed = "";
try {
  await rpc("initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "scenario-eval", version: "1" } });
  mcp.stdin.write(JSON.stringify({ jsonrpc: "2.0", method: "notifications/initialized" }) + "\n");
  const health = await (await fetch("http://127.0.0.1:18791/health", { headers: { authorization: `Bearer ${read("relay-token")}` } })).json();
  if (health.data?.gate !== 1) throw new Error(`the bed's Relay doesn't gate (health ${JSON.stringify(health.data)})`);
  await fixture();
  await resetPushes();
  await link("ios");
  const secrets = [read("relay-token"), LLAT, JSON.parse(read("phone.json")).relay_llat].filter((s) => s?.length >= 16);
  for (const area of areas) {
    for (const scenario of (await import(pathToFileURL(join(HERE, "scenarios", area + ".mjs")).href)).default) {
      const row = { area, name: scenario.name, pass: false, wrong_tier: false, tiers: [], asks: 0, ms: 0, detail: "" };
      const started = Date.now(), phoneBefore = phoneFailures();
      said = [];
      try {
        await scenario.run(context(row));
        row.pass = true;
      } catch (err) {
        row.detail = err.message;
      }
      row.ms = Date.now() - started;
      if (secrets.some((s) => said.some((text) => text.includes(s)))) Object.assign(row, { pass: false, detail: (row.detail + "; a seeded secret appeared in an MCP output").replace(/^; /, "") });
      if (phoneFailures() !== phoneBefore) Object.assign(row, { pass: false, detail: (row.detail + "; a phone check failed (above)").replace(/^; /, "") });
      rows.push(row);
      console.log(`${row.pass ? "PASS" : "FAIL"}  ${area}: ${row.name} [${row.tiers.join(" ")}, asks ${row.asks}, ${(row.ms / 1000).toFixed(1)} s]${row.detail ? ` (${row.detail})` : ""}`);
    }
  }
  await noExtraPushes();
} catch (err) {
  crashed = err.message;
  console.log(`FAIL  scenario eval ran to the end: ${crashed}${stderr ? ` (ha-nova mcp: ${stderr.slice(-300)})` : ""}`);
} finally {
  mcp.stdin.end();
}

const version = JSON.parse(readFileSync(join(HERE, "../../../version.json"), "utf8")).skill_version;
const haVersion = (await ha("GET", "/api/config").catch(() => ({}))).version ?? "-";
const perArea = areas.map((area) => {
  const mine = rows.filter((r) => r.area === area), passed = mine.filter((r) => r.pass).length;
  return { area, scenarios: mine.length, passed, rate: mine.length ? Math.round((100 * passed) / mine.length) : 0, wrong_tier: mine.filter((r) => r.wrong_tier).length,
    asks: mine.reduce((n, r) => n + r.asks, 0), seconds: Math.round(mine.reduce((n, r) => n + r.ms, 0) / 1000) };
});
mkdirSync(dirname(REPORT), { recursive: true });
writeFileSync(REPORT, JSON.stringify({ version, ha_version: haVersion, commit: process.env.GITHUB_SHA ?? null, crashed: crashed || null, areas: perArea, rows }, null, 2) + "\n");
if (process.env.GITHUB_STEP_SUMMARY) {
  const lines = [`## Scenario eval: HA NOVA ${version} on Home Assistant ${haVersion}`, "",
    "| Area | Scenarios | Passed | Pass rate | Wrong tier | Asks | Time |", "|---|---|---|---|---|---|---|",
    ...perArea.map((a) => `| ${a.area} | ${a.scenarios} | ${a.passed} | ${a.rate} % | ${a.wrong_tier} | ${a.asks} | ${a.seconds} s |`), "",
    ...rows.map((r) => `- ${r.pass ? "✅" : "❌"} **${r.area}**: ${r.name} (${r.tiers.join(" ")})${r.detail ? `: ${r.detail}` : ""}`),
    ...(crashed ? ["", `❌ The eval stopped early: ${crashed}`] : [])];
  appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join("\n") + "\n");
}
const red = rows.filter((r) => !r.pass).length;
console.log(`scenario eval: ${rows.length - red}/${rows.length} passed, ${rows.filter((r) => r.wrong_tier).length} wrong tier${crashed ? ", stopped early" : ""}; ${REPORT}`);
process.exit(red || crashed || phoneFailures() ? 1 : 0);
