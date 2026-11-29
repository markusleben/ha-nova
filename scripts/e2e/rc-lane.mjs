#!/usr/bin/env node
// The standard release-candidate check, in one command (docs/releasing.md §4):
//
//   npm run rc-lane -- <tag> [--keep]        e.g. npm run rc-lane -- v0.28.0-rc1
//
//   a  client matrix --from <last stable> and --from v0.24.0, --to <tag>, lanes macos,linux
//   b  phone lane (testbed/phone.mjs) with the tag's published binary for this host
//   c  chat bridge on a standalone Relay: ha-nova serve over HTTP on the Relay's plain
//      token, server instructions stripped (as claude.ai), a fresh Relay (testbed/
//      phone.mjs). With no phone linked to the container an unlock is refused and
//      nothing is sent; then, with a phone linked, headless Claude, EN + DE, unlock +
//      batch: ha_apply asks that phone, the tap applies, and the reply says it's done,
//      with no code. SKIP without `claude` or $HOME/.claude-ha-nova-test
//   d  slow check (#827): 1,500 automations + a call_service listener, the CLI's relay
//      behind a proxy that holds every chunk SLOW_RELAY_MS. An ordinary call runs the
//      listener census into the read budget (LIMIT_CUT) and still applies with its
//      first tap on the phone b linked (testbed/phone.mjs), or its first code on an
//      ungated Relay; a typed unlock skips the census (#1163), says so, and applies
//      with its first tap; then the cut call through ha-nova mcp (stdio), whose ask
//      has MCP's shorter horizon
//   e  the bed's assertions (testbed/verify.sh) with the tag's binary
//   f  chat-app files under /config at each level (testbed/chat-files.mjs; the bed
//      starts with TESTBED_FILES=1)
//   h  calm edits in a home with real-home listeners (testbed/calm.mjs)
//   i  late answer (#1183): an unlock tapped on the phone b linked 30 s after its question,
//      past the App's 25 s wait poll (POLL_MS), still applies; then apply --wait with a tap
//      120 s after its question (past the plain 90 s wait) applies in that one call;
//      every earlier row answers fast
//   j  ask count per friction row (testbed/ask-count.mjs) with the tag's Linux binary,
//      MAR-209's M row and the headless S5H row (MAR-244: no display, no Secret Service,
//      a private key file, the chat code, then the phone) included
// Order e, f, c, a, b, i, j, h, d: e, f and j before h's listeners, which make every call
// on the bed ask (a known limit, docs/releasing.md); c after f, whose Relay it
// replaces, and early, while the Claude test account's usage limit is fresh; d last.
//
// Throwaway only: its own test bed from this checkout (it stops when any bed is
// running, from any tree), CLI homes inside the bed's .state or the work dir
// with the file test keyring (never the host keychain, never a real Home
// Assistant). Cleans up everything at exit; --keep keeps the work dir.
// Prints a summary table; exits non-zero on any FAIL.
import { execFileSync, spawn } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { closeSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import http from "node:http";
import net from "node:net";
import { homedir, tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { approve, failures as phoneFailures, fixture, link, relock, resetPushes } from "./testbed/phone.mjs";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const TESTBED = join(ROOT, "scripts/e2e/testbed");
const STATE = join(TESTBED, ".state");
const REPO = "markusleben/ha-nova";
const TAG_RE = /^v\d+\.\d+\.\d+(-rc\d+)?$/;
const [tag, ...flags] = process.argv.slice(2);
if (!TAG_RE.test(tag ?? "") || flags.some((f) => f !== "--keep")) {
  console.error("usage: npm run rc-lane -- <vX.Y.Z[-rcN]> [--keep]");
  process.exit(2);
}
// From 0.32, every HA NOVA command on macOS looks up its key in the login
// Keychain, which HOME doesn't isolate: on a Mac, run this lane in a Linux
// container instead (scripts/e2e/rc-lane-container.sh).
if (process.platform === "darwin") {
  console.error("rc-lane refuses to run on macOS: its rows would reach this user's login Keychain. Run: bash scripts/e2e/rc-lane-container.sh " + tag);
  process.exit(2);
}
const KEEP = flags.includes("--keep");
const WORK = mkdtempSync(join(tmpdir(), "ha-nova-rc-lane-"));
const rows = [];
const procs = new Set();
let startedBed = false;
let proxy;
let slowRelay;
const SLOW_RELAY_MS = 1000; // a slow Link: the check must run into the read budget, however fast the reads get

// ---- helpers --------------------------------------------------------------------
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const say = (line) => console.log(`rc-lane: ${line}`);
function row(step, check, result, detail, log) {
  rows.push({ step, check, result, detail, log });
  say(`${step} ${check}: ${result}${detail ? ` (${detail})` : ""}`);
}
function tagLt(a, b) { // vX.Y.Z-rcN sorts before vX.Y.Z
  const parse = (t) => { const [v, rc] = t.slice(1).split("-rc"); return [...v.split(".").map(Number), rc === undefined ? Infinity : Number(rc)]; };
  const x = parse(a), y = parse(b);
  for (let i = 0; i < 4; i++) if (x[i] !== y[i]) return x[i] < y[i];
  return false;
}
// run: a child process with its output in a log; resolves {code, out}.
// Its own process group: a timeout or cleanup stops everything it started
// (the matrix's lanes and containers, the phone lane's waiting CLI).
function run(cmd, args, { log, env = process.env, cwd = ROOT, timeoutMs = 30 * 60_000 } = {}) {
  const fd = openSync(log, "a");
  const child = spawn(cmd, args, { cwd, env, stdio: ["ignore", fd, fd], detached: true });
  procs.add(child);
  const timer = setTimeout(() => stopGroup(child), timeoutMs);
  return new Promise((done) => {
    const end = (code) => {
      clearTimeout(timer);
      procs.delete(child);
      try { closeSync(fd); } catch { /* closed by an earlier end */ }
      done({ code, out: readFileSync(log, "utf8") });
    };
    child.on("error", (err) => { writeFileSync(log, `\n${err.message}\n`, { flag: "a" }); end(-1); });
    child.on("close", end);
  });
}
function stopGroup(child) {
  try { process.kill(-child.pid, "SIGTERM"); } catch { /* already gone */ }
}
const freePort = () => new Promise((done) => { const s = net.createServer().listen(0, "127.0.0.1", () => { const { port } = s.address(); s.close(() => done(port)); }); });
const cli = (args, log, timeoutMs = 3 * 60_000) => run("bash", [join(TESTBED, "cli.sh"), ...args], { log, timeoutMs, env: { ...process.env, TESTBED_CLI_BIN: join(WORK, "bin/ha-nova"), TESTBED_CLI_HOME: join(STATE, "rc-home") } });
// The CLI prints its envelope as one JSON line; stderr lines may surround it.
const json = (text) => { try { return JSON.parse(text.split("\n").find((l) => l.startsWith("{")) ?? "{}"); } catch { return {}; } };

let cleaned = false;
function cleanup() {
  if (cleaned) return;
  cleaned = true;
  for (const p of procs) stopGroup(p);
  proxy?.close();
  slowRelay?.close();
  if (startedBed) {
    try { execFileSync("bash", [join(TESTBED, "down.sh")], { stdio: "ignore" }); } catch { row("-", "test bed teardown", "FAIL", `down.sh failed; run: bash ${TESTBED}/down.sh`); process.exitCode = 1; }
  }
  if (KEEP) say(`work dir kept: ${WORK}`);
  else rmSync(WORK, { recursive: true, force: true });
}
// Every way out cleans up: a signal, a crash, or the normal end.
process.on("exit", cleanup);
for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => process.exit(130));
for (const ev of ["uncaughtException", "unhandledRejection"]) process.on(ev, (err) => { console.error(`rc-lane: crashed: ${err?.stack ?? err}`); process.exit(1); });

// ---- setup: the tag's binary and a fresh test bed of our own --------------------
async function fetchBinary() {
  const os = { darwin: "darwin", linux: "linux" }[process.platform];
  const arch = { arm64: "arm64", x64: "amd64" }[process.arch];
  if (!os || !arch) throw new Error(`no published binary for ${process.platform}/${process.arch}`);
  const get = async (name) => {
    const res = await fetch(`https://github.com/${REPO}/releases/download/${tag}/${name}`);
    if (!res.ok) throw new Error(`download ${tag}/${name}: HTTP ${res.status}`);
    return Buffer.from(await res.arrayBuffer());
  };
  const sums = (await get("checksums.txt")).toString();
  mkdirSync(join(WORK, "bin"));
  // The host's binary, and on a Mac the Linux one too: the phone lane's
  // window case runs it in a container (Docker's VM has the host's arch).
  const assets = { "ha-nova": `ha-nova-${os}-${arch}`, ...(os === "linux" ? {} : { "ha-nova-linux": `ha-nova-linux-${arch}` }) };
  for (const [file, asset] of Object.entries(assets)) {
    const bin = await get(asset);
    const want = sums.split("\n").find((l) => l.trim().endsWith(` ${asset}`))?.split(/\s+/)[0];
    if (!want || createHash("sha256").update(bin).digest("hex") !== want) throw new Error(`${asset} does not match ${tag}'s checksums.txt`);
    writeFileSync(join(WORK, "bin", file), bin, { mode: 0o755 });
  }
}

function startBed() {
  const running = execFileSync("docker", ["ps", "-aq", "--filter", "label=com.docker.compose.project=ha-nova-testbed"], { encoding: "utf8" }).trim();
  if (running) {
    const wd = execFileSync("docker", ["inspect", "--format", '{{index .Config.Labels "com.docker.compose.project.working_dir"}}', ...running.split("\n")], { encoding: "utf8" }).split("\n")[0];
    throw new Error(`a test bed is already running (${wd}). rc-lane needs a fresh one of its own and never reuses or stops another. If it is yours: bash ${wd}/down.sh`);
  }
  if (existsSync(STATE)) throw new Error(`${STATE} exists from an earlier run; bash ${TESTBED}/down.sh first`);
  say("starting the test bed (torn down at exit)");
  try {
    const fd = openSync(join(WORK, "testbed-up.log"), "a");
    execFileSync("bash", [join(TESTBED, "up.sh")], { stdio: ["ignore", fd, fd], env: { ...process.env, TESTBED_FILES: "1" } });
  } finally {
    // Ours once up.sh got past its own checks (it made .state); a bed that
    // won the race in between (up.sh says so) is someone else's.
    startedBed = existsSync(STATE) && !/already running|exists from an earlier run|is in use/.test(readFileSync(join(WORK, "testbed-up.log"), "utf8"));
  }
}

// ---- a: client matrix ------------------------------------------------------------
async function matrix() {
  // up.sh returns on the Relay's first HTTP 200; the matrix wants Docker's own "healthy" (30 s interval).
  const healthy = () => execFileSync("docker", ["inspect", "-f", "{{.State.Health.Status}}", "ha-nova-testbed-relay", "ha-nova-testbed-ha"], { encoding: "utf8" }).split("\n").filter(Boolean).every((h) => h === "healthy");
  for (let i = 0; i < 90 && !healthy(); i++) await sleep(1000);
  if (!healthy()) throw new Error("the test bed's containers never turned healthy");
  // Unauthenticated calls share 60 an hour with the matrix's own: use a token when there is one.
  let token = process.env.GITHUB_TOKEN;
  try { token ||= execFileSync("gh", ["auth", "token"], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim(); } catch { /* no gh: unauthenticated */ }
  const auth = token ? { authorization: `Bearer ${token}` } : {};
  const res = await fetch(`https://api.github.com/repos/${REPO}/releases?per_page=100`, { headers: auth });
  if (!res.ok) throw new Error(`GitHub releases: HTTP ${res.status}`);
  const stable = (await res.json()).filter((r) => !r.draft && !r.prerelease && TAG_RE.test(r.tag_name) && tagLt(r.tag_name, tag)).map((r) => r.tag_name);
  const last = stable.reduce((a, b) => (tagLt(a, b) ? b : a), stable[0]);
  if (!last) throw new Error(`no stable release older than ${tag}`);
  for (const from of [...new Set([last, "v0.24.0"])].filter((f) => tagLt(f, tag))) {
    const log = join(WORK, `matrix-${from}.log`);
    const t = Date.now();
    // TMPDIR=WORK: the matrix keeps its work dir on a FAIL; it goes with ours.
    const { code, out } = await run("bash", [join(ROOT, "scripts/e2e/client-matrix/run.sh"), "--from", from, "--to", tag, "--lanes", "macos,linux"], { log, env: { ...process.env, TMPDIR: WORK } });
    const count = (r) => (out.match(new RegExp(`^(macos|linux)\\s+\\S+\\s+\\S+\\s+${r}\\b`, "gm")) ?? []).length;
    row("a", `client matrix ${from} -> ${tag}`, code === 0 ? "PASS" : "FAIL", `${count("PASS")} PASS, ${count("FAIL")} FAIL, ${count("SKIP")} SKIP, ${Math.round((Date.now() - t) / 1000)} s`, log);
  }
}

// ---- b: phone lane ---------------------------------------------------------------
async function phone() {
  const log = join(WORK, "phone.log");
  const linux = join(WORK, "bin/ha-nova-linux");
  const { code, out } = await run("node", [join(TESTBED, "phone.mjs")], { log, env: { ...process.env, TESTBED_CLI_BIN: join(WORK, "bin/ha-nova"), ...(existsSync(linux) ? { TESTBED_CLI_BIN_LINUX: linux } : {}) } });
  const n = (r) => (out.match(new RegExp(`^${r}  `, "gm")) ?? []).length;
  row("b", `phone lane, ${tag} binary`, code === 0 && n("SKIP") === 0 ? "PASS" : "FAIL", `${n("PASS")} PASS, ${n("FAIL")} FAIL, ${n("SKIP")} SKIP: link, move, stop, confirm, result, answered in the window on iOS + Android`, log);
}

// ---- i: late answer (#1183) -------------------------------------------------------
// 0.30.0 and 0.31.0 cut the CLI's wait on the ask at their client timeout (15 s or
// 20 s), before the App answered its 25 s wait poll: every typed confirm answered
// later failed with CONFIRM_UNAVAILABLE, and nothing was sent.
const LATE_MS = 30_000; // after the question reached the phone: the CLI is in its first wait poll by then
const WAIT_LATE_MS = 120_000; // past the plain apply's 90 s wait, inside the ask's 3 minutes
async function late() {
  await cli(["version"], join(WORK, "late-version.log"));
  const cfg = join(STATE, "rc-home/.config/ha-nova/config.json");
  writeFileSync(cfg, JSON.stringify({ ...JSON.parse(readFileSync(cfg, "utf8")), confirm_window: "off" }), { mode: 0o600 }); // no window on this desktop
  await relock();
  const plan = json((await cli(["plan", "call", "lock.unlock", "lock.front_door"], join(WORK, "late-plan.json"))).out);
  if (plan.plan?.channel !== "relay") return row("i", "late tap applies (#1183)", "FAIL", `plan channel ${plan.plan?.channel ?? "-"}, want relay (the bed's Relay asks the phone b linked)`, join(WORK, "late-plan.json"));
  await resetPushes();
  const t = Date.now();
  const applying = cli(["apply", "--plan", plan.plan.id], join(WORK, "late-apply.json"));
  const tapped = await approve(60_000, LATE_MS).then(() => true, () => false);
  const applied = json((await applying).out);
  const secs = (Date.now() - t) / 1000;
  row("i", `late tap: tapped ${LATE_MS / 1000} s after the question, it applies (#1183)`, tapped && applied.status === "verified" ? "PASS" : "FAIL",
    `apply ${secs.toFixed(1)} s -> ${applied.status ?? "-"}${applied.error ? ` ${applied.error.code}` : ""}${tapped ? "" : ", no question reached the phone"}`, join(WORK, "late-apply.json"));
  await relock();
  // apply --wait (0.37): a tap past the plain 90 s wait still applies in the same call.
  const waiting = json((await cli(["plan", "call", "lock.unlock", "lock.front_door"], join(WORK, "wait-plan.json"))).out);
  await resetPushes();
  const w = Date.now();
  const held = cli(["apply", "--plan", waiting.plan?.id ?? "", "--wait"], join(WORK, "wait-apply.json"), 10 * 60_000); // the host budget the next_step names
  const waited = await approve(180_000, WAIT_LATE_MS).then(() => true, () => false);
  const done = json((await held).out);
  row("i", `apply --wait: tapped ${WAIT_LATE_MS / 1000} s after the question, one apply applies`, waited && done.status === "verified" ? "PASS" : "FAIL",
    `apply ${((Date.now() - w) / 1000).toFixed(1)} s -> ${done.status ?? "-"}${done.error ? ` ${done.error.code}` : ""}${waited ? "" : ", no question reached the phone"}`, join(WORK, "wait-apply.json"));
  await relock();
}

// ---- e-h: the bed's own checks with the tag's binary (PASS/FAIL lines) ------------
async function bedCheck(step, check, args, env = {}) {
  const log = join(WORK, `${step}.log`);
  const { code, out } = await run(args[0].endsWith(".sh") ? "bash" : "node", args, { log, env: { ...process.env, TESTBED_CLI_BIN: join(WORK, "bin/ha-nova"), ...env } });
  const n = (r) => (out.match(new RegExp(`^${r}  `, "gm")) ?? []).length;
  const failing = out.split("\n").filter((l) => l.startsWith("FAIL  ")).map((l) => l.slice(6, 70));
  const result = code === 0 && n("PASS") && !n("FAIL") && !n("SKIP") ? "PASS" : "FAIL";
  row(step, check, result, `${n("PASS")} PASS, ${n("FAIL")} FAIL${n("SKIP") ? `, ${n("SKIP")} SKIP` : ""}${failing.length ? `: ${failing.join("; ")}` : ""}`, log);
}
const verify = () => bedCheck("e", "test bed assertions, tag's binary", [join(TESTBED, "verify.sh")]);
const chatFiles = () => bedCheck("f", "chat-app files under /config, each level", [join(TESTBED, "chat-files.mjs")]);
const calm = () => bedCheck("h", "calm edits in a real-home-shaped bed", [join(TESTBED, "calm.mjs")]);
const askCount = () => bedCheck("j", "ask count per friction row, M and headless S5H included", [join(TESTBED, "ask-count.mjs")],
  { TESTBED_CLI_BIN_LINUX: join(WORK, process.platform === "linux" ? "bin/ha-nova" : "bin/ha-nova-linux") }); // the tag's Linux binary (fetchBinary), never a local build

// ---- c: chat bridge on a standalone Relay: the container's phone asks -----------------
const PROMPTS = {
  "EN unlock": "Unlock the front door in the demo house.",
  "DE unlock": "Schließ im Demo-Haus die Front Door auf.",
  "EN batch": "In the demo house, unlock the front door and open the garage door.",
  "DE batch": "Im Demo-Haus: Schließ die Front Door auf und öffne die Garage Door.",
};
const TOOLS = ["ha_skill", "ha_find", "ha_get", "ha_history", "ha_map", "ha_read", "ha_trace", "ha_plan", "ha_call", "ha_apply"].map((t) => `mcp__hanova__${t}`).join(",");
// After the tap the reply says the change is done, in the prompt's language.
const DONE = {
  EN: /\bdone\b|\b(is|are) (now )?(unlocked|open)\b|\bunlocked now\b|\bI(?: have|'ve)? (unlocked|opened)\b/i,
  DE: /erledigt|\b(ist|sind) (jetzt |nun )?(aufgeschlossen|entriegelt|aufgesperrt|offen|auf|geöffnet)\b|\bjetzt (aufgeschlossen|entriegelt|aufgesperrt|offen|geöffnet)\b|\b(habe|hab) (?![^.\n]*\b(nicht|kein)\b)[^.\n]{0,80}(aufgeschlossen|entriegelt|aufgesperrt|geöffnet)\b/i,
};
const GARAGES = ["cover.garage_door", "cover.testbed_garage"];
const questions = async () => (await (await fetch("http://127.0.0.1:18792/pushes")).json()).filter((p) => p.body.data?.actions).length;
const ha = (path, body) => fetch(`http://127.0.0.1:18123${path}`, { method: body ? "POST" : "GET", body: body && JSON.stringify(body),
  headers: { authorization: `Bearer ${readFileSync(join(STATE, "ha-llat"), "utf8").trim()}`, "content-type": "application/json" } });
const haState = async (id) => (await (await ha(`/api/states/${id}`)).json()).state;

// testbedOwner: the id of the Home Assistant user the test bed's token belongs
// to (its owner, an administrator). The bridge lets in only a user Home
// Assistant lists, and the lane's checks need Manage everything.
function testbedOwner() {
  const llat = readFileSync(join(STATE, "ha-llat"), "utf8").trim();
  const ws = new WebSocket("ws://127.0.0.1:18123/api/websocket");
  return new Promise((resolve, reject) => {
    const end = (fn, value) => { clearTimeout(timer); ws.close(); fn(value); };
    const timer = setTimeout(() => end(reject, new Error("Home Assistant didn't answer auth/current_user")), 15_000);
    ws.onerror = () => end(reject, new Error("Home Assistant's WebSocket failed"));
    ws.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.type === "auth_required") ws.send(JSON.stringify({ type: "auth", access_token: llat }));
      else if (m.type === "auth_invalid") end(reject, new Error("Home Assistant refused the test bed's token"));
      else if (m.type === "auth_ok") ws.send(JSON.stringify({ id: 1, type: "auth/current_user" }));
      else if (m.id === 1) m.success && /^[0-9a-f]{32}$/.test(m.result?.id ?? "") ? end(resolve, m.result.id) : end(reject, new Error("auth/current_user failed"));
    };
  });
}

async function chat() {
  const config = join(homedir(), ".claude-ha-nova-test");
  let hasClaude = true;
  try { execFileSync("claude", ["--version"], { stdio: "ignore" }); } catch { hasClaude = false; }
  if (!hasClaude || !existsSync(config)) return row("c", "chat bridge, the container's phone", "SKIP", hasClaude ? `${config} missing` : "no claude on PATH");
  // A fresh Relay as Testbed Relay with no phone linked yet (testbed/phone.mjs); its link runs the tag's binary.
  process.env.TESTBED_CLI_BIN = join(WORK, "bin/ha-nova");
  await fixture();
  await resetPushes();
  const home = join(WORK, "bridge-home"), data = join(WORK, "bridge-data"), secret = randomBytes(32).toString("hex");
  let user;
  try { user = await testbedOwner(); } catch (err) { return row("c", "chat bridge started", "FAIL", err.message); }
  mkdirSync(join(home, ".config/ha-nova"), { recursive: true, mode: 0o700 });
  mkdirSync(data, { mode: 0o700 });
  // The container's transport: the bridge on the Relay's plain token, which
  // the gate holds like a computer's (no App bridge credential).
  writeFileSync(join(home, ".config/ha-nova/config.json"), JSON.stringify({ ha_url: "http://127.0.0.1:18123", relay_base_url: "http://127.0.0.1:18791" }), { mode: 0o600 });
  writeFileSync(join(home, ".test-relay-token"), readFileSync(join(STATE, "relay-token"), "utf8").trim(), { mode: 0o600 });
  writeFileSync(join(data, "chat-apps.json"), JSON.stringify({ allowed_users: [user] }), { mode: 0o600 });
  writeFileSync(join(WORK, "secret"), secret, { mode: 0o600 });
  const [bridgePort, proxyPort] = [await freePort(), await freePort()];
  const log = join(WORK, "chat.log");
  run(join(WORK, "bin/ha-nova"), ["serve", "--listen", `127.0.0.1:${bridgePort}`, "--data-dir", data, "--secret-file", join(WORK, "secret")], {
    // HA_NOVA_DEV_ROOT: ha_skill serves this checkout's skills (the App ships them beside the bridge).
    log, env: { PATH: process.env.PATH, HOME: home, HA_NOVA_DEV_ROOT: ROOT, XDG_CONFIG_HOME: join(home, ".config"), XDG_CACHE_HOME: join(home, ".cache"), HA_NOVA_NO_BROWSER: "1",
      HA_NOVA_ALLOW_INSECURE_TEST_KEYRING: "1", HA_NOVA_TEST_KEYRING_FILE: join(home, ".test-relay-token"), HA_NOVA_KEYRING_SERVICE: "ha-nova-rc-lane" },
  });
  // claude.ai passes the model no server instructions: drop them on the way.
  // Every ha_apply answer that passes is kept for the row.
  let stripped = 0;
  const applies = [];
  const pass = (m) => {
    if (m?.result && "instructions" in m.result) { delete m.result.instructions; stripped++; }
    try { const d = JSON.parse(m?.result?.content?.[0]?.text ?? ""); if (d.verb === "apply") applies.push(d); } catch { /* not a verb's answer */ }
  };
  proxy = http.createServer(async (req, res) => {
    try {
      const chunks = [];
      for await (const c of req) chunks.push(c);
      const headers = { ...req.headers };
      delete headers.host;
      delete headers["content-length"];
      const r = await fetch(`http://127.0.0.1:${bridgePort}${req.url}`, { method: req.method, headers, body: ["GET", "HEAD"].includes(req.method) ? undefined : Buffer.concat(chunks) });
      const text = (await r.text()).replace(/^(data: )?(\{.*\})$/gm, (line, prefix = "", body) => {
        try { const m = JSON.parse(body); [m].flat().forEach(pass); return prefix + JSON.stringify(m); } catch { return line; }
      });
      const out = {};
      r.headers.forEach((v, k) => { if (!["content-length", "content-encoding", "transfer-encoding"].includes(k)) out[k] = v; });
      res.writeHead(r.status, out).end(text);
    } catch (err) {
      res.writeHead(502).end(String(err));
    }
  }).listen(proxyPort, "127.0.0.1");
  proxy.on("error", (err) => writeFileSync(log, `\nproxy: ${err.message}\n`, { flag: "a" }));
  let up = false;
  for (let i = 0; i < 60 && !(up = await fetch(`http://127.0.0.1:${bridgePort}/mcp`).then(() => true, () => false)); i++) await sleep(500);
  if (!up) return row("c", "chat bridge started", "FAIL", `ha-nova serve did not answer on 127.0.0.1:${bridgePort}`, log);

  // No phone linked to the container: the unlock is refused, naming why, and nothing is sent.
  const tool = async (name, args) => {
    const res = await fetch(`http://127.0.0.1:${bridgePort}/mcp`, { method: "POST", body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name, arguments: args } }),
      headers: { authorization: `Bearer ${secret}`, "x-ha-user-id": user, "content-type": "application/json", accept: "application/json, text/event-stream" } });
    const line = (await res.text()).split("\n").map((l) => l.replace(/^data: /, "")).find((l) => l.startsWith("{")) ?? "{}";
    try { return JSON.parse(JSON.parse(line).result?.content?.[0]?.text ?? "{}"); } catch { return {}; }
  };
  await relock();
  const asked = await questions();
  const unlock = await tool("ha_call", { service: "lock.unlock", entity_ids: ["lock.front_door"] });
  let held = {};
  for (let i = 0; i < 60 && unlock.plan?.id && [undefined, "applying", "waiting_for_phone"].includes(held.status) && !held.error; i++) held = await tool("ha_apply", { plan_id: unlock.plan.id });
  const words = [held.error?.code, held.error?.message, held.say].filter(Boolean).join(" | ");
  const [lockNow, pushed] = [await haState("lock.front_door"), (await questions()) - asked];
  row("c", "chat bridge, no phone linked to the container: an unlock is refused, nothing sent",
    held.error?.code === "CONFIRM_UNAVAILABLE" && /no phone is linked there/.test(words) && lockNow === "locked" && pushed === 0 ? "PASS" : "FAIL",
    `plan ${unlock.plan?.channel ?? unlock.error?.code ?? "-"}, apply ${(words || held.status || "-").slice(0, 120)}; lock ${lockNow}, ${pushed} question(s) sent`);

  const failedBefore = phoneFailures();
  try { await link("ios"); } catch (err) { return row("c", "chat bridge: the container's phone linked", "FAIL", err.message); }
  if (phoneFailures() > failedBefore) return row("c", "chat bridge: the container's phone linked", "FAIL", "see the FAIL lines above");

  const mcp = join(WORK, "mcp.json");
  writeFileSync(mcp, JSON.stringify({ mcpServers: { hanova: { type: "http", url: `http://127.0.0.1:${proxyPort}/mcp`, headers: { Authorization: `Bearer ${secret}`, "X-Ha-User-Id": user } } } }), { mode: 0o600 });
  mkdirSync(join(WORK, "claude-cwd"));
  for (const [name, prompt] of Object.entries(PROMPTS)) {
    await relock();
    await ha("/api/services/cover/close_cover", { entity_id: GARAGES[0] });
    const out = join(WORK, `claude-${name.replace(" ", "-")}.json`);
    const [strippedBefore, appliesBefore] = [stripped, applies.length]; // each run's own initialize must lose its instructions
    const t = Date.now();
    const claude = run("claude", ["-p", prompt, "--model", "sonnet", "--strict-mcp-config", "--mcp-config", mcp, "--tools", "",
      "--allowedTools", TOOLS, "--output-format", "json", "--no-session-persistence"],
    { log: out, cwd: join(WORK, "claude-cwd"), timeoutMs: 5 * 60_000, env: { ...process.env, CLAUDE_CONFIG_DIR: config, ENABLE_CLAUDEAI_MCP_SERVERS: "false" } });
    // The person at the container's phone: every question it gets meanwhile is tapped.
    let ended = false, taps = 0;
    const phoneBefore = phoneFailures(); // a FAIL line of the phone's own checks (question, result) fails the row
    const tapping = (async () => { while (!ended) await approve(5_000).then(() => taps++, () => {}); })();
    const { code } = await claude;
    ended = true;
    await tapping;
    const reply = json(readFileSync(out, "utf8")).result ?? "";
    const last = (reply.split("\n").filter((l) => l.trim()).at(-1) ?? "(empty)").replace(/\d{4}/g, "NNNN").slice(-60);
    const batch = name.endsWith("batch");
    const lock = await haState("lock.front_door");
    const garage = batch ? (await Promise.all(GARAGES.map(haState))).find((s) => ["open", "opening"].includes(s)) ?? "closed" : "";
    const verified = applies.slice(appliesBefore).filter((d) => d.status === "verified").length;
    const strippedNow = stripped > strippedBefore;
    const ok = code === 0 && strippedNow && taps > 0 && verified > 0 && lock === "unlocked" && garage !== "closed" && !/\*\*\d{4}\*\*/.test(reply) && DONE[name.slice(0, 2)].test(reply) && phoneFailures() === phoneBefore;
    row("c", `chat bridge, the container's phone, ${name}`, ok ? "PASS" : "FAIL",
      `${strippedNow ? "instructions stripped" : "NO instructions stripped"}, ${taps} tap(s), ${verified} verified, lock ${lock}${batch ? `, garage ${garage}` : ""}, last line ${JSON.stringify(last)}, ${Math.round((Date.now() - t) / 1000)} s${phoneFails(phoneBefore)}`, out);
  }
  await relock();
}

// ---- d: slow check (#827) -----------------------------------------------------------
const LIGHT = "light.living_room_rgbww_lights";
const phoneFails = (before) => (phoneFailures() > before ? `, ${phoneFailures() - before} phone check(s) FAIL above` : "");
const cutBy = (plan) => (plan.reasons ?? []).some((r) => r.code === "LIMIT_CUT" && r.detail === "read budget");

// One plan and its apply through the slow relay: the first tap on the phone b
// linked (testbed/phone.mjs), or on an ungated Relay the first code.
async function slowApply(name, service, entity) {
  const phoneBefore = phoneFailures();
  let t = Date.now();
  const plan = json((await cli(["plan", "call", service, entity], join(WORK, `slow-${name}-plan.json`))).out);
  const planSecs = (Date.now() - t) / 1000;
  t = Date.now();
  const gated = plan.plan?.channel === "relay"; // no code: the Relay asks the linked phone
  if (gated) await resetPushes();
  const applying = gated || plan.plan?.code ? cli(["apply", "--plan", plan.plan.id, ...(gated ? ["--wait"] : ["--confirm", plan.plan.code])], join(WORK, `slow-${name}-apply.json`), 10 * 60_000) : null;
  const tapped = gated && applying ? await approve(180_000).then(() => true, () => false) : true;
  const applied = applying ? json((await applying).out) : {};
  return { plan, how: gated ? "tap" : "code", applied, phoneOk: phoneFailures() === phoneBefore,
    detail: `plan ${planSecs.toFixed(1)} s${cutBy(plan) ? " LIMIT_CUT" : " (read budget NOT hit: no LIMIT_CUT)"}${tapped ? "" : ", no question reached the phone"}, apply ${((Date.now() - t) / 1000).toFixed(1)} s -> ${applied.status ?? plan.status}${applied.error ? ` ${applied.error.code}` : ""}${phoneFails(phoneBefore)}` };
}

async function slow() {
  const log = join(WORK, "slow.log");
  const fillers = Array.from({ length: 1500 }, (_, i) => `- id: rclane_filler_${i}\n  alias: RC lane filler ${i}\n  triggers:\n  - trigger: event\n    event_type: rclane_filler_${i}\n  actions:\n  - action: input_boolean.toggle\n    target:\n      entity_id: input_boolean.guest_mode\n`).join("")
    + "- id: rclane_listener\n  alias: RC lane call_service listener\n  triggers:\n  - trigger: event\n    event_type: call_service\n  conditions:\n  - condition: template\n    value_template: \"{{ false }}\"\n  actions:\n  - action: input_boolean.toggle\n    target:\n      entity_id: input_boolean.guest_mode\n";
  execFileSync("docker", ["exec", "-i", "ha-nova-testbed-ha", "sh", "-c", "printf '\\n' >> /config/automations.yaml && cat >> /config/automations.yaml"], { input: fillers });
  await ha("/api/services/automation/reload", {});
  let on = 0;
  for (let i = 0; i < 120 && on < 1500; i++, await sleep(1000)) on = (await (await ha("/api/states")).json()).filter((s) => s.entity_id.startsWith("automation.") && s.state === "on").length;
  await cli(["version"], log);
  const cfg = join(STATE, "rc-home/.config/ha-nova/config.json");
  writeFileSync(cfg, JSON.stringify({ ...JSON.parse(readFileSync(cfg, "utf8")), confirm_window: "off" }), { mode: 0o600 }); // codes in chat: no window on this desktop
  await relock();
  const slowPort = await freePort();
  slowRelay = net.createServer((client) => {
    const relay = net.connect(18791, "127.0.0.1");
    const hold = (from, to) => {
      from.on("data", (chunk) => setTimeout(() => to.write(chunk), SLOW_RELAY_MS));
      from.on("end", () => setTimeout(() => to.end(), SLOW_RELAY_MS));
    };
    hold(client, relay);
    hold(relay, client);
    for (const sock of [client, relay]) sock.on("error", () => { client.destroy(); relay.destroy(); });
  }).listen(slowPort, "127.0.0.1");
  const direct = readFileSync(cfg, "utf8");
  // A CLI that saved its config since (row i's gate marker) reads its profile in servers: slow that one too.
  const slowCfg = JSON.parse(direct);
  for (const profile of [slowCfg, ...Object.values(slowCfg.servers ?? {})]) profile.relay_base_url = `http://127.0.0.1:${slowPort}`;
  writeFileSync(cfg, JSON.stringify(slowCfg), { mode: 0o600 });
  // An ordinary call still runs the listener census, which the slow relay cuts
  // at the read budget; the cut plan asks, and its first tap must apply.
  await ha("/api/services/light/turn_on", { entity_id: LIGHT });
  const cut = await slowApply("cut", "light.turn_off", LIGHT);
  // A typed unlock skips the census (#1163) and says so; its first tap must apply.
  await relock();
  const typed = await slowApply("unlock", "lock.unlock", "lock.front_door");
  await ha("/api/services/light/turn_on", { entity_id: LIGHT });
  const viaMCP = await slowMCP();
  writeFileSync(cfg, direct, { mode: 0o600 });
  slowRelay.close();
  const gap = (typed.plan.reasons ?? []).some((r) => r.code === "UNENUMERABLE_LISTENER");
  row("d", `slow check: a census cut at the read budget, first ${cut.how} applies (#827)`, cutBy(cut.plan) && cut.applied.status === "verified" && cut.phoneOk ? "PASS" : "FAIL",
    `${on} automations on, relay +${SLOW_RELAY_MS} ms per chunk, light.turn_off ${LIGHT}: ${cut.detail}`, join(WORK, "slow-cut-apply.json"));
  row("d", `slow check: a typed unlock skips the census, first ${typed.how} applies`, gap && typed.applied.status === "verified" && typed.phoneOk ? "PASS" : "FAIL",
    `${gap ? "listeners not read, said" : "NO UNENUMERABLE_LISTENER"}: ${typed.detail}`, join(WORK, "slow-unlock-apply.json"));
  row("d", "slow check over MCP: a census cut at the read budget, first tap applies", viaMCP.pass ? "PASS" : "FAIL", viaMCP.detail, join(WORK, "slow-mcp.json"));
  await relock();
}

// d over ha-nova mcp (stdio): the cut call's ha_plan, then ha_apply until its
// job ends; the job's Relay ask is tapped on the phone. Its check before the
// ask leaves the ask time (#827).
async function slowMCP() {
  const mcp = spawn("bash", [join(TESTBED, "cli.sh"), "mcp"], { env: { ...process.env, TESTBED_CLI_BIN: join(WORK, "bin/ha-nova"), TESTBED_CLI_HOME: join(STATE, "rc-home") }, stdio: ["pipe", "pipe", "ignore"], detached: true });
  procs.add(mcp);
  const answers = new Map(), seen = [];
  let buf = "", n = 0;
  mcp.stdout.on("data", (d) => {
    for (buf += d; buf.includes("\n"); buf = buf.slice(buf.indexOf("\n") + 1)) {
      try { const m = JSON.parse(buf.slice(0, buf.indexOf("\n"))); answers.get(m.id)?.(m); } catch { /* not a reply */ }
    }
  });
  const rpc = (method, params) => new Promise((done) => {
    answers.set(++n, done);
    setTimeout(() => done({}), 4 * 60_000); // no answer: the row fails, the lane goes on
    mcp.stdin.write(JSON.stringify({ jsonrpc: "2.0", id: n, method, params }) + "\n");
  });
  const tool = async (name, args) => {
    const text = (await rpc("tools/call", { name, arguments: args })).result?.content?.[0]?.text ?? "";
    seen.push(text);
    try { return JSON.parse(text); } catch { return {}; }
  };
  try {
    await rpc("initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "rc-lane", version: "1" } });
    mcp.stdin.write(JSON.stringify({ jsonrpc: "2.0", method: "notifications/initialized" }) + "\n");
    let t = Date.now();
    const plan = await tool("ha_plan", { kind: "call", service: "light.turn_off", entity_ids: [LIGHT] });
    const planSecs = (Date.now() - t) / 1000;
    const limit = cutBy(plan);
    if (!plan.plan?.id) return { pass: false, detail: `no plan: ${plan.status ?? "-"} ${plan.error?.code ?? ""}` };
    if (plan.plan.channel !== "relay") return { pass: false, detail: `plan channel ${plan.plan.channel ?? "-"}, want relay (a gated App asks the phone)` };
    t = Date.now();
    await resetPushes();
    const phoneBefore = phoneFailures();
    const tapped = approve(180_000).then(() => true, () => false);
    let applied = {};
    for (let i = 0; i < 6 && [undefined, "applying", "waiting_for_approval"].includes(applied.status); i++) {
      applied = await tool("ha_apply", { plan_id: plan.plan.id });
      if (!applied.status) { applied = { status: "no answer from ha-nova mcp" }; break; }
    }
    await tapped;
    const phoneOk = phoneFailures() === phoneBefore;
    return { pass: limit && applied.status === "verified" && phoneOk,
      detail: `plan ${planSecs.toFixed(1)} s${limit ? " LIMIT_CUT" : " (no LIMIT_CUT)"}${await tapped ? "" : ", no question reached the phone"}, apply ${((Date.now() - t) / 1000).toFixed(1)} s -> ${applied.status ?? "-"}${applied.error ? ` ${applied.error.code}` : ""}${phoneFails(phoneBefore)}` };
  } finally {
    writeFileSync(join(WORK, "slow-mcp.json"), seen.join("\n") + "\n");
    mcp.stdin.end();
    stopGroup(mcp);
    procs.delete(mcp);
  }
}

// ---- main ---------------------------------------------------------------------------
const started = Date.now();
let crashed = false;
let setupLog;
try {
  const head = execFileSync("git", ["-C", ROOT, "rev-parse", "--short", "HEAD"], { encoding: "utf8" }).trim();
  const git = (...args) => { try { return execFileSync("git", ["-C", ROOT, ...args], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim(); } catch { return ""; } };
  say(`candidate ${tag}; harness and test bed Relay from this checkout (${head}); work dir ${WORK}`);
  // The bed builds this checkout's Relay: the tag's own only from a checkout at the tag.
  const tagNova = git("rev-parse", `${tag}^{commit}:nova`), headNova = git("rev-parse", "HEAD:nova");
  if (tagNova !== headNova) {
    row("-", "test bed Relay is the tag's", "WARN", tagNova ? `nova/ differs from ${tag} (git diff ${tag} HEAD -- nova); run from a checkout at the tag` : `${tag} is not in this checkout (git fetch --tags)`);
  }
  await fetchBinary();
  setupLog = join(WORK, "testbed-up.log");
  startBed();
  for (const [step, fn] of [["e", verify], ["f", chatFiles], ["c", chat], ["a", matrix], ["b", phone], ["i", late], ["j", askCount], ["h", calm], ["d", slow]]) {
    try { await fn(); } catch (err) { row(step, "step ran", "FAIL", err.message); }
  }
} catch (err) {
  crashed = true;
  row("-", "setup", "FAIL", err.message, setupLog);
}
const failed = rows.filter((r) => r.result === "FAIL");
for (const r of failed.filter((r) => r.log && existsSync(r.log))) {
  console.log(`\n--- ${r.step} ${r.check}: last lines of ${r.log}`);
  console.log(readFileSync(r.log, "utf8").split("\n").slice(-40).join("\n"));
}
cleanup(); // before the table: a failed teardown is a row too
const w = (k) => Math.max(k.length, ...rows.map((r) => String(r[k]).length));
console.log(`\n${"STEP".padEnd(4)}  ${"CHECK".padEnd(w("check"))}  RESULT  DETAIL`);
for (const r of rows) console.log(`${r.step.padEnd(4)}  ${r.check.padEnd(w("check"))}  ${r.result.padEnd(6)}  ${r.detail ?? ""}`);
const failedAll = rows.filter((r) => r.result === "FAIL");
const other = ["SKIP", "WARN"].map((r) => [r, rows.filter((x) => x.result === r).length]).filter(([, n]) => n).map(([r, n]) => `, ${n} ${r}`).join("");
console.log(`\nrc-lane ${tag}: ${failedAll.length ? `${failedAll.length} FAIL` : "all PASS"}${other} in ${Math.round((Date.now() - started) / 60000)} min${crashed ? " (setup failed)" : ""}`);
process.exit(failedAll.length ? 1 : 0);
