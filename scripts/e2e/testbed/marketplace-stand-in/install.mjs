// Puts the Marketplace stand-in (marketplace/) into the bed's Home Assistant
// and restarts it through Home Assistant itself (the owner's token) to load
// it; does nothing when it is there already. Only on this tree's own bed:
// it checks before it writes anything. Shared by then-restart.mjs and
// agent-updates.mjs.
import { execFileSync } from "node:child_process";
import { appendFileSync, cpSync, existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const BED = join(HERE, "..");
const STATE = join(BED, ".state");
const CONFIG = join(STATE, "config"); // the bed's Home Assistant /config (a bind mount)
const STORE = join(CONFIG, ".testbed_marketplace.json");
const HA = "http://127.0.0.1:18123";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export const haState = async (id) => {
  const token = readFileSync(join(STATE, "ha-llat"), "utf8").trim();
  return (await fetch(`${HA}/api/states/${id}`, { headers: { authorization: `Bearer ${token}` } })).json();
};

// How often Home Assistant started since the stand-in came in.
export const starts = () => JSON.parse(readFileSync(STORE, "utf8")).starts;

// How often an install of the stand-in's update key was sent to it.
export const attempts = (key) => JSON.parse(readFileSync(STORE, "utf8")).attempts?.[key] ?? 0;

export async function standIn() {
  const wd = execFileSync("docker", ["inspect", "--format", '{{index .Config.Labels "com.docker.compose.project.working_dir"}}', "ha-nova-testbed-ha"], { encoding: "utf8" }).trim();
  if (wd !== BED) throw new Error(`the running test bed is not this tree's (${wd}); nothing changed`);
  if (!existsSync(STORE)) {
    cpSync(join(HERE, "marketplace"), join(CONFIG, "custom_components/marketplace"), { recursive: true, filter: (src) => !src.includes("__pycache__") });
    if (!/^marketplace:$/m.test(readFileSync(join(CONFIG, "configuration.yaml"), "utf8"))) appendFileSync(join(CONFIG, "configuration.yaml"), "\nmarketplace:\n");
    const token = readFileSync(join(STATE, "ha-llat"), "utf8").trim();
    await fetch(`${HA}/api/services/homeassistant/restart`, { method: "POST", headers: { authorization: `Bearer ${token}`, "content-type": "application/json" }, body: "{}" }).catch(() => null);
    await sleep(5000);
  }
  for (const end = Date.now() + 240_000; Date.now() < end; await sleep(1000)) {
    if ((await haState("update.bed_frigate_update").catch(() => ({}))).entity_id) return;
  }
  throw new Error("the Marketplace stand-in's updates never appeared");
}
