// Puts the HACS stand-in (hacs/) into the running bed's Home Assistant
// and restarts it through Home Assistant itself (the owner's token) to load
// it; does nothing when it is there already. Shared by then-restart.mjs and
// agent-updates.mjs.
import { execFileSync, spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const STATE = join(HERE, "../.state");
const BOX = "ha-nova-testbed-ha";
const HA = "http://127.0.0.1:18123";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export const haState = async (id) => {
  const token = readFileSync(join(STATE, "ha-llat"), "utf8").trim();
  return (await fetch(`${HA}/api/states/${id}`, { headers: { authorization: `Bearer ${token}` } })).json();
};

// How often Home Assistant started since the stand-in came in.
export const starts = () => JSON.parse(execFileSync("docker", ["exec", BOX, "cat", "/config/.testbed_hacs.json"], { encoding: "utf8" })).starts;

export async function standIn() {
  if (spawnSync("docker", ["exec", BOX, "test", "-d", "/config/custom_components/hacs"]).status !== 0) {
    execFileSync("docker", ["exec", BOX, "mkdir", "-p", "/config/custom_components"]);
    execFileSync("docker", ["cp", join(HERE, "hacs"), `${BOX}:/config/custom_components/hacs`]);
    execFileSync("docker", ["exec", BOX, "sh", "-c", "grep -qx 'hacs:' /config/configuration.yaml || printf '\\nhacs:\\n' >> /config/configuration.yaml"]);
    const token = readFileSync(join(STATE, "ha-llat"), "utf8").trim();
    await fetch(`${HA}/api/services/homeassistant/restart`, { method: "POST", headers: { authorization: `Bearer ${token}`, "content-type": "application/json" }, body: "{}" }).catch(() => null);
    await sleep(5000);
  }
  for (const end = Date.now() + 240_000; Date.now() < end; await sleep(1000)) {
    if ((await haState("update.bed_frigate_update").catch(() => ({}))).entity_id) return;
  }
  throw new Error("the HACS stand-in's updates never appeared");
}
