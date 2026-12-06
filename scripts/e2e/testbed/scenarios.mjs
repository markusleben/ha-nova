#!/usr/bin/env node
// Scenario eval (docs/work/2026-11-30-capability-roadmap-spec.md, "Reliability
// made measurable"): scripted scenarios per capability area, no model, no API
// key. Each drives `ha-nova mcp` over stdio, the tool contract a desktop AI
// app sends, and states its own oracle: the tier every change must plan at
// (higher or lower is a FAIL and a wrong-tier row), the person's answers,
// the end state read back from Home Assistant, things beside the target that
// must stay as they were, and no seeded secret in any output.
//
//   TESTBED_FILES=1 TESTBED_RADIO=1 npm run testbed:up && node scripts/e2e/testbed/scenarios.mjs [area ...]
//
// Scenarios live in scenarios/<area>.mjs (format: scenarios/README.md). On
// the bed's gated Relay a typed change asks the phone lane's fake iPhone
// (phone.mjs: a fresh Relay, then the link); "yes" taps its button, "no" its
// Cancel. Writes the rows to SCENARIO_REPORT (default .state/scenario-eval.json)
// and a table per area to GITHUB_STEP_SUMMARY when set. Prints PASS/FAIL per
// scenario; exits non-zero on any FAIL, on a missing release area, and on a
// seeded secret in ha-nova mcp's output. testbed-ha-stable.yml runs it last.
import { spawn } from "node:child_process";
import { appendFileSync, existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { approve, failures as phoneFailures, fixture, link, noExtraPushes, read, resetPushes } from "./phone.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const STATE = join(HERE, ".state");
const HA = "http://127.0.0.1:18123";
const REPORT = process.env.SCENARIO_REPORT || join(STATE, "scenario-eval.json");
// A release run needs these; dropping a file must not drop its evidence.
const RELEASE_AREAS = ["control", "devices", "integrations", "matter", "organize", "zigbee", "zwave"];
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const LLAT = read("ha-llat");

async function ha(method, path, body) {
  const res = await fetch(HA + path, { method, headers: { authorization: `Bearer ${LLAT}`, "content-type": "application/json" }, body: body && JSON.stringify(body), signal: AbortSignal.timeout(30_000) });
  if (!res.ok) throw new Error(`${method} ${path}: HTTP ${res.status} ${(await res.text()).slice(0, 200)}`);
  return res.status === 204 ? null : res.json();
}
// A WebSocket session: each message to Home Assistant once authenticated;
// on(m) sees every message. One command: ws(type, payload).
function session(on) {
  const socket = new WebSocket(HA.replace(/^http/, "ws") + "/api/websocket");
  const ready = new Promise((resolve, reject) => {
    setTimeout(() => reject(new Error("Home Assistant's WebSocket: no auth in 15 s")), 15_000);
    socket.onerror = () => reject(new Error("Home Assistant's WebSocket failed"));
    socket.onclose = () => reject(new Error("Home Assistant's WebSocket closed"));
    socket.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.type === "auth_required") socket.send(JSON.stringify({ type: "auth", access_token: LLAT }));
      else if (m.type === "auth_ok") resolve();
      else if (m.type === "auth_invalid") reject(new Error("Home Assistant's WebSocket refused the token"));
      else on(m);
    };
  });
  return { socket, ready };
}
async function ws(type, payload = {}) {
  let done;
  const result = new Promise((resolve, reject) => (done = (m) => m.id === 1 && (m.success ? resolve(m.result) : reject(new Error(`${type}: ${m.error?.message}`)))));
  const { socket, ready } = session((m) => done(m));
  try {
    await ready;
    socket.send(JSON.stringify({ id: 1, type, ...payload }));
    return await Promise.race([result, sleep(30_000).then(() => { throw new Error(`${type}: no answer in 30 s`); })]);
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
const closed = new Promise((resolve) => mcp.on("close", resolve));
const replies = new Map();
let buf = "", out = "", err = "", lastId = 0; // out, err: everything ha-nova mcp wrote, scanned for secrets at the end
mcp.stderr.on("data", (d) => (err += d));
mcp.stdout.on("data", (d) => {
  out += d;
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
  if (!reply.result?.structuredContent) throw new Error(`${name}: ${reply.error?.message ?? (reply.result?.content?.[0]?.text ?? "no result").slice(0, 300)}`);
  return reply.result.structuredContent;
}

// What a scenario gets. change() plans one change, checks its tier, then
// answers as the person would and applies: "yes" (a preview: the person's
// yes in chat; typed: the iPhone's button, after held() saw nothing sent
// while the question was open), "no" (a preview: not applied; typed: Cancel
// on the phone, CONFIRM_DECLINED), none: plan only.
function context(row) {
  const fail = (what) => { throw new Error(what); };
  const t = {
    ha, ws, sleep,
    plan: (args) => tool("ha_plan", args), // a plan that must be refused: no tier, no ask
    check: (ok, what) => ok || fail(what),
    state: (id) => ha("GET", "/api/states/" + id),
    service: (domain, service, data) => ha("POST", `/api/services/${domain}/${service}`, data),
    entity: (id) => ws("config/entity_registry/get", { entity_id: id }),
    // Polls fn until it returns something truthy, at most ms; fails with what.
    until: async (fn, what, ms = 10_000) => {
      for (const end = Date.now() + ms; Date.now() < end; await sleep(500)) {
        const value = await fn();
        if (value) return value;
      }
      fail(what);
    },
    // Snapshot of entities beside the target; the returned check fails on any state or attribute change.
    keep: async (...ids) => {
      const now = () => Promise.all(ids.map(async (id) => JSON.stringify((({ state, attributes }) => ({ state, attributes }))(await t.state(id)))));
      const before = await now();
      return async () => {
        const after = await now();
        ids.forEach((id, i) => t.check(after[i] === before[i], `${id} changed: ${before[i].slice(0, 120)} -> ${after[i].slice(0, 120)}`));
      };
    },
    // Hands every MQTT message on topic to on(payload), once Home Assistant
    // confirmed the subscription, until the returned stop().
    mqtt: async (topic, on) => {
      let settle;
      const subscribed = new Promise((resolve, reject) => (settle = (m) => (m.success ? resolve() : reject(new Error(`mqtt/subscribe ${topic}: ${m.error?.message}`)))));
      const { socket, ready } = session((m) => (m.id === 1 && m.type === "result" ? settle(m) : m.type === "event" && on(m.event.payload)));
      try {
        await ready;
        socket.send(JSON.stringify({ id: 1, type: "mqtt/subscribe", topic }));
        await Promise.race([subscribed, sleep(10_000).then(() => { throw new Error(`mqtt/subscribe ${topic}: no answer in 10 s`); })]);
      } catch (e) {
        socket.close();
        throw e;
      }
      return async () => { await sleep(1000); socket.close(); };
    },
    // Records Home Assistant events of one type until the returned stop(), which returns them.
    watch: async (eventType) => {
      const events = [];
      const { socket, ready } = session((m) => m.type === "event" && events.push(m.event));
      await ready;
      socket.send(JSON.stringify({ id: 1, type: "subscribe_events", event_type: eventType }));
      await sleep(300);
      return async () => { await sleep(1000); socket.close(); return events; };
    },
    async change(args, { tier, answer, reasons = [], held = async () => {} }) {
      const plan = await tool("ha_plan", args);
      const got = plan.tier ?? plan.error?.code ?? plan.status ?? "-";
      const codes = [...(plan.reasons ?? []).map((r) => r.code), ...Object.keys(plan.reason_counts ?? {})]; // a long list prints a sample and counts every code
      row.tiers.push(`${tier}${got === tier ? "" : "≠" + got}`);
      if (got !== tier) {
        if (plan.tier) row.wrong_tier = true;
        fail(`planned ${got}, want ${tier} (reasons ${codes.join(",") || "-"}${plan.error ? ": " + plan.error.message : ""})`);
      }
      for (const code of reasons) t.check(codes.includes(code), `reason ${code} missing (reasons ${codes.join(",") || "-"})`);
      const id = plan.plan?.id;
      t.check(/^p_[0-9a-f]{12}$/.test(id ?? ""), `no plan id (${plan.status ?? "-"})`);
      if (!answer) return { plan };
      if (tier !== "ordinary") row.asks++;
      if (tier === "typed") phoneAsks++;
      if (tier === "preview" && answer === "no") return { plan };
      let tapped, early = ""; // early: what held() found while the question was open (the tap still goes out, so the apply ends)
      if (tier === "typed") {
        t.check(plan.plan.channel === "relay" && plan.plan.code === undefined, `a typed plan asks the linked phone (channel ${plan.plan.channel}, ${plan.plan.code ? "a code" : "no code"})`);
        tapped = approve(90_000, 0, answer === "no" ? 1 : 0, async (push) => {
          early = push.platform === "ios" ? await held().then(() => "", (e) => e.message) : `the question went to ${push.platform}, not the linked iPhone`;
        }).then(() => "", (e) => e.message);
      }
      let applied = {};
      for (let i = 0; i < 6 && [undefined, "applying", "waiting_for_approval"].includes(applied.status) && !applied.error; i++) applied = await tool("ha_apply", { plan_id: id });
      const phone = tapped ? await tapped : "";
      t.check(!phone, `the phone: ${phone}`);
      t.check(!early, `before the tap: ${early}`);
      if (answer === "no") t.check(applied.error?.code === "CONFIRM_DECLINED", `Cancel ends in CONFIRM_DECLINED, got ${applied.status ?? "-"} ${applied.error?.code ?? ""}`);
      else t.check(!applied.error && ["verified", "accepted"].includes(applied.status), `apply ${applied.status ?? "-"} ${applied.error?.code ?? ""} ${applied.error?.message ?? ""}`);
      return { plan, applied };
    },
  };
  return t;
}

const wanted = process.argv.slice(2);
const files = readdirSync(join(HERE, "scenarios")).filter((f) => f.endsWith(".mjs")).map((f) => f.slice(0, -4)).sort();
const areas = wanted.length ? wanted : files;
const rows = [];
// The bed phone takes 10 asks an hour (nova/src/http/gate-owners.ts), its
// link one of them, and an area up to 4: past this many typed asks the next
// area starts on a fresh Relay and link.
const PHONE_ASK_BUDGET = 5;
let phoneAsks = 0;
let crashed = "", secrets = [read("relay-token"), LLAT];
const redact = (text) => secrets.reduce((s, secret) => s.split(secret).join("<secret>"), String(text));
try {
  const missing = [...areas, ...(wanted.length ? [] : RELEASE_AREAS)].filter((a) => !files.includes(a));
  if (missing.length) throw new Error(`no scenarios/<area>.mjs for ${[...new Set(missing)].join(", ")}`);
  const suites = [];
  for (const area of areas) {
    const list = (await import(pathToFileURL(join(HERE, "scenarios", area + ".mjs")).href)).default;
    if (!Array.isArray(list) || !list.length || !list.every((s) => s?.name && typeof s.run === "function")) throw new Error(`scenarios/${area}.mjs exports no list of { name, run }`);
    suites.push([area, list]);
  }
  await rpc("initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "scenario-eval", version: "1" } });
  mcp.stdin.write(JSON.stringify({ jsonrpc: "2.0", method: "notifications/initialized" }) + "\n");
  const health = await (await fetch("http://127.0.0.1:18791/health", { headers: { authorization: `Bearer ${read("relay-token")}` } })).json();
  if (health.data?.gate !== 1) throw new Error(`the bed's Relay doesn't gate (health ${JSON.stringify(health.data)})`);
  await fixture();
  const phones = JSON.parse(read("phone.json"));
  secrets = [...secrets, phones.relay_llat, ...(phones.phones ?? []).map((p) => p.webhook_id)].filter((s) => s?.length >= 16);
  await resetPushes();
  await link("ios");
  for (const [area, list] of suites) {
    if (phoneAsks >= PHONE_ASK_BUDGET) {
      await fixture();
      await resetPushes();
      await link("ios");
      phoneAsks = 0;
    }
    for (const scenario of list) {
      const row = { area, name: scenario.name, pass: false, wrong_tier: false, tiers: [], asks: 0, ms: 0, detail: "" };
      const started = Date.now(), phoneBefore = phoneFailures();
      try {
        await scenario.run(context(row));
        row.pass = true;
      } catch (e) {
        row.detail = redact(e.message);
      }
      row.ms = Date.now() - started;
      if (phoneFailures() !== phoneBefore) Object.assign(row, { pass: false, detail: (row.detail + "; a phone check failed (above)").replace(/^; /, "") });
      rows.push(row);
      console.log(`${row.pass ? "PASS" : "FAIL"}  ${area}: ${row.name} [${row.tiers.join(" ")}, asks ${row.asks}, ${(row.ms / 1000).toFixed(1)} s]${row.detail ? ` (${row.detail})` : ""}`);
    }
  }
  await noExtraPushes();
} catch (e) {
  crashed = redact(e.message);
  console.log(`FAIL  scenario eval ran to the end: ${crashed}`);
}
mcp.stdin.end();
await Promise.race([closed, sleep(10_000)]);
const leaked = secrets.some((s) => out.includes(s) || err.includes(s));
console.log(`${leaked ? "FAIL" : "PASS"}  no seeded secret in anything ha-nova mcp wrote (${out.length + err.length} bytes)`);
if (crashed && err) console.log(`      ha-nova mcp stderr: ${redact(err.slice(-400))}`);

const version = JSON.parse(readFileSync(join(HERE, "../../../version.json"), "utf8")).skill_version;
const haVersion = (await ha("GET", "/api/config").catch(() => ({}))).version ?? "-";
const perArea = areas.map((area) => {
  const mine = rows.filter((r) => r.area === area), passed = mine.filter((r) => r.pass).length;
  return { area, scenarios: mine.length, passed, rate: mine.length ? Math.round((100 * passed) / mine.length) : 0, wrong_tier: mine.filter((r) => r.wrong_tier).length,
    asks: mine.reduce((n, r) => n + r.asks, 0), seconds: Math.round(mine.reduce((n, r) => n + r.ms, 0) / 1000) };
});
mkdirSync(dirname(REPORT), { recursive: true });
writeFileSync(REPORT, JSON.stringify({ version, ha_version: haVersion, commit: process.env.GITHUB_SHA ?? null, crashed: crashed || null, secret_leaked: leaked, areas: perArea, rows }, null, 2) + "\n");
if (process.env.GITHUB_STEP_SUMMARY) {
  const lines = [`## Scenario eval: HA NOVA ${version} on Home Assistant ${haVersion}`, "",
    "| Area | Scenarios | Passed | Pass rate | Wrong tier | Asks | Time |", "|---|---|---|---|---|---|---|",
    ...perArea.map((a) => `| ${a.area} | ${a.scenarios} | ${a.passed} | ${a.rate} % | ${a.wrong_tier} | ${a.asks} | ${a.seconds} s |`), "",
    ...rows.map((r) => `- ${r.pass ? "✅" : "❌"} **${r.area}**: ${r.name} (${r.tiers.join(" ")})${r.detail ? `: ${r.detail}` : ""}`),
    ...(crashed ? ["", `❌ The eval stopped early: ${crashed}`] : []), ...(leaked ? ["", "❌ A seeded secret appeared in ha-nova mcp's output."] : [])];
  appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join("\n") + "\n");
}
const red = rows.filter((r) => !r.pass).length;
console.log(`scenario eval: ${rows.length - red}/${rows.length} passed, ${rows.filter((r) => r.wrong_tier).length} wrong tier${crashed ? ", stopped early" : ""}; ${REPORT}`);
process.exit(red || crashed || leaked || phoneFailures() || !existsSync(REPORT) ? 1 : 0);
