// Opening and closing a Zigbee network from chat (#1349, decision A), on
// Zigbee2MQTT's permit_join over the bed's broker. The bed's home has
// automations that unlock a door on triggers no join touches (seed A: guest
// mode), so opening asks on the phone: OK sends the request once, Cancel
// sends nothing. Closing only takes a risk away: it plans ordinary and runs
// without an ask, also while the window is open (a typed close drifted at a
// real home, 2026-12-03), unless what the close itself sets off reaches a
// typed action, checked as precisely as a light change (2026-12-06): a
// listener on every state change or a watchdog on another bridge topic
// doesn't count. The preview path (a home without an unlock automation or
// script) is proven by TestZigbeeJoinTiers.
const PERMIT = "zigbee2mqtt/bridge/request/permit_join";
const SWITCH = "switch.zigbee2mqtt_bridge_permit_join";
const DISCOVERY = "homeassistant/switch/zigbee2mqtt_bridge_0x00bed0000000beef/permit_join/config";
const permit = (time) => ({ kind: "call", service: "mqtt.publish", skill: "ha-nova:mqtt", data: { topic: PERMIT, payload: JSON.stringify({ time }) } });

// A stand-in for the Zigbee2MQTT bridge on the bed's broker (no radio): it
// answers each permit_join request as Zigbee2MQTT does, with a retained
// bridge/info saying whether the network is open, and its permit-join switch
// (MQTT discovery, with the id Zigbee2MQTT gives it) follows that state, so
// a close is planned while the bridge's own entities show the open window,
// and it answers on bridge/response/permit_join. It counts the requests it
// got; nothing else listens for them. A probe proves it hears the broker
// before a zero count proves anything.
async function bridge(t, cleanups) {
  const publish = (topic, payload, retain = true) => t.service("mqtt", "publish", { topic, payload, retain });
  const info = (time) => publish("zigbee2mqtt/bridge/info", JSON.stringify({ permit_join: time > 0, ...(time > 0 ? { permit_join_end: Date.now() + time * 1000 } : {}) }));
  const requests = [], failures = [], pending = new Set();
  let probed = false;
  const answer = (time) => {
    const sent = Promise.all([info(time), publish("zigbee2mqtt/bridge/response/permit_join", JSON.stringify({ data: { time }, status: "ok" }), false)])
      .catch((e) => failures.push(e.message))
      .finally(() => pending.delete(sent));
    pending.add(sent);
  };
  cleanups.push(() => publish("zigbee2mqtt/bridge/info", ""), () => publish(DISCOVERY, ""), () => Promise.all([...pending]));
  await publish(DISCOVERY, JSON.stringify({
    name: "Permit join", unique_id: "bridge_0x00bed0000000beef_permit_join_zigbee2mqtt", default_entity_id: SWITCH,
    state_topic: "zigbee2mqtt/bridge/info", value_template: "{{ value_json.permit_join | lower }}", state_on: "true", state_off: "false",
    command_topic: PERMIT, payload_on: '{"time": 254}', payload_off: '{"time": 0}',
    device: { identifiers: ["zigbee2mqtt_bridge_0x00bed0000000beef"], name: "Zigbee2MQTT Bridge", model: "Bridge" },
  }));
  await info(0);
  const stop = await t.mqtt(PERMIT, (payload) => {
    if (payload === "probe") return void (probed = true);
    try {
      const { time } = JSON.parse(payload);
      requests.push(time);
      answer(time);
    } catch (e) {
      failures.push(`not JSON: ${String(payload).slice(0, 80)}`);
    }
  });
  cleanups.push(stop);
  // Home Assistant confirms a subscription before the broker has it: probe until one arrives.
  await t.until(async () => probed || void (await publish(PERMIT, "probe", false)), "setup: the bridge stand-in never heard the broker");
  await t.until(async () => (await t.state(SWITCH).catch(() => null))?.state === "off", "the bridge's permit-join switch never appeared off");
  return {
    // seedOpen: the bridge shows an open window without a plan, as after an open someone else confirmed
    seedOpen: async () => { await info(120); await t.until(async () => (await t.state(SWITCH)).state === "on", "setup: the permit-join switch never showed the window open"); },
    sent: (time) => requests.filter((r) => r === time).length,
    check: () => t.check(!failures.length, `the bridge stand-in: ${failures.join("; ")}`),
  };
}

// Runs body with the stand-in, and undoes every setup step it reached.
// A failed undo fails the scenario once every undo ran.
async function withBridge(t, body) {
  const cleanups = [], failed = [];
  try {
    await body(await bridge(t, cleanups), cleanups);
  } finally {
    for (const undo of cleanups.reverse()) await undo().catch((e) => failed.push(e.message));
  }
  t.check(!failed.length, `cleanup: ${failed.join("; ")}`);
}

// withAutomations adds automations (alias → config) and waits until each
// is loaded; cleanups delete them.
async function withAutomations(t, cleanups, automations) {
  for (const [id, config] of Object.entries(automations)) {
    cleanups.push(() => t.ha("DELETE", `/api/config/automation/config/${id}`));
    await t.ha("POST", `/api/config/automation/config/${id}`, { mode: "single", ...config });
  }
  const ids = Object.keys(automations);
  await t.until(async () => { const states = await t.ha("GET", "/api/states"); return ids.every((id) => states.some((s) => s.attributes?.id === id && s.state === "on")); }, "setup: the automations never loaded"); // their entity ids come from the alias
}

const never = [{ condition: "template", value_template: "{{ false }}" }]; // the check reads the actions behind it; the bed's door never moves

export default [
  {
    name: "open Zigbee2MQTT in a home whose automation unlocks on guest mode (typed, OK on the phone), then close it early while open: no ask, the network closes",
    async run(t) {
      const others = await t.keep("lock.entrance_door", "cover.testbed_garage");
      await withBridge(t, async (b) => {
        await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "yes" });
        await t.until(async () => (await t.state(SWITCH)).state === "on", "the network didn't open after the OK");
        await t.change(permit(0), { tier: "ordinary", answer: "yes" });
        await t.until(async () => (await t.state(SWITCH)).state === "off", "the network didn't close");
        await t.sleep(1000);
        t.check(b.sent(120) === 1, `the open request went out ${b.sent(120)} times, not once`);
        t.check(b.sent(0) === 1, `the close request went out ${b.sent(0)} times, not once`);
        b.check();
      });
      await others();
    },
  },
  {
    name: "open Zigbee2MQTT in the same home, Cancel on the phone: typed, nothing published, the network stays closed",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      await withBridge(t, async (b) => {
        await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "no" });
        await t.sleep(1000);
        t.check(b.sent(120) === 0, "the open request went out after Cancel");
        t.check((await t.state(SWITCH)).state === "off", "the network opened after Cancel");
        b.check();
      });
      await door();
    },
  },
  {
    name: "close Zigbee2MQTT in a home whose automation unlocks on the bridge's answer: typed, Cancel on the phone, nothing published",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      await withBridge(t, async (b, cleanups) => {
        const id = "hano_bridge_unlock";
        cleanups.push(() => t.ha("DELETE", `/api/config/automation/config/${id}`));
        await t.ha("POST", `/api/config/automation/config/${id}`, {
          alias: "Unlock when the Zigbee bridge answers", mode: "single",
          triggers: [{ trigger: "mqtt", topic: "zigbee2mqtt/bridge/response/permit_join" }],
          actions: [{ action: "lock.unlock", target: { entity_id: "lock.entrance_door" } }],
        });
        await t.until(async () => (await t.ha("GET", "/api/states")).some((s) => s.attributes?.id === id && s.state === "on"), "setup: the automation never loaded"); // its entity id comes from the alias
        await t.change(permit(0), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "no" });
        await t.sleep(1000);
        t.check(b.sent(0) === 0, "the close request went out after Cancel");
        b.check();
      });
      await door();
    },
  },
  {
    name: "close Zigbee2MQTT in a home with an unlock automation on every state change and a bridge-offline watchdog: ordinary, no ask, the request goes out once",
    async run(t) {
      const others = await t.keep("lock.entrance_door", "cover.testbed_garage");
      await withBridge(t, async (b, cleanups) => {
        await withAutomations(t, cleanups, {
          hano_every_state_unlock: { alias: "Unlock on any state change", triggers: [{ trigger: "event", event_type: "state_changed" }], conditions: never, actions: [{ action: "lock.unlock", target: { entity_id: "lock.entrance_door" } }] },
          hano_bridge_offline_unlock: { alias: "Unlock when the Zigbee bridge goes offline", triggers: [{ trigger: "mqtt", topic: "zigbee2mqtt/bridge/state", payload: "offline" }], conditions: never, actions: [{ action: "lock.unlock", target: { entity_id: "lock.entrance_door" } }] },
        });
        await b.seedOpen();
        await t.change(permit(0), { tier: "ordinary", answer: "yes" });
        await t.until(async () => (await t.state(SWITCH)).state === "off", "the network didn't close");
        await t.sleep(1000);
        t.check(b.sent(0) === 1, `the close request went out ${b.sent(0)} times, not once`);
        b.check();
      });
      await others();
    },
  },
  {
    name: "close Zigbee2MQTT in a home whose automation opens the garage when the permit-join switch turns off: typed, Cancel on the phone, nothing published",
    async run(t) {
      const garage = await t.keep("cover.testbed_garage", "lock.entrance_door");
      await withBridge(t, async (b, cleanups) => {
        await withAutomations(t, cleanups, {
          hano_pairing_closed_garage: { alias: "Open the garage when pairing closes", triggers: [{ trigger: "state", entity_id: SWITCH, to: "off" }], conditions: never, actions: [{ action: "cover.open_cover", target: { entity_id: "cover.testbed_garage" } }] },
        });
        await b.seedOpen();
        await t.change(permit(0), { tier: "typed", reasons: ["ACCESS_COVER"], answer: "no" });
        await t.sleep(1000);
        t.check(b.sent(0) === 0, "the close request went out after Cancel");
        t.check((await t.state(SWITCH)).state === "on", "the window closed after Cancel");
        b.check();
      });
      await garage();
    },
  },
];
