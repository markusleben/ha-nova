// Opening and closing a Zigbee network from chat (#1349, decision A), on
// Zigbee2MQTT's permit_join over the bed's broker. The bed's home has
// automations that unlock a door on triggers no join touches (seed A: guest
// mode), so opening asks on the phone: OK sends the request once, Cancel
// sends nothing. Closing only takes a risk away: it plans ordinary and runs
// without an ask, also while the window is open (a typed close drifted at a
// real home, 2026-12-03). The preview path (a home without such an
// automation or script) is proven by TestZigbeeJoinTiers.
const PERMIT = "zigbee2mqtt/bridge/request/permit_join";
const SWITCH = "switch.zigbee2mqtt_bridge_permit_join";
const DISCOVERY = "homeassistant/switch/zigbee2mqtt_bridge_0x00bed0000000beef/permit_join/config";
const permit = (time) => ({ kind: "call", service: "mqtt.publish", skill: "ha-nova:mqtt", data: { topic: PERMIT, payload: JSON.stringify({ time }) } });
const published = (events, time) => events.filter((e) => e.data.domain === "mqtt" && e.data.service === "publish" && e.data.service_data?.topic === PERMIT && JSON.parse(e.data.service_data.payload ?? "{}").time === time);

// A stand-in for the Zigbee2MQTT bridge on the bed's broker (no radio): it
// answers each permit_join request as Zigbee2MQTT does, with a retained
// bridge/info saying whether the network is open, and its permit-join switch
// (MQTT discovery, the id Zigbee2MQTT gives it) follows that state, so a
// close is planned while the bridge's own entities show the open window.
async function bridge(t) {
  const publish = (topic, payload) => t.service("mqtt", "publish", { topic, payload, retain: true });
  const info = (time) => publish("zigbee2mqtt/bridge/info", JSON.stringify({ permit_join: time > 0, ...(time > 0 ? { permit_join_end: Date.now() + time * 1000 } : {}) }));
  await publish(DISCOVERY, JSON.stringify({
    name: "Permit join", unique_id: "bridge_0x00bed0000000beef_permit_join_zigbee2mqtt",
    state_topic: "zigbee2mqtt/bridge/info", value_template: "{{ value_json.permit_join | lower }}", state_on: "true", state_off: "false",
    command_topic: PERMIT, payload_on: '{"time": 254}', payload_off: '{"time": 0}',
    device: { identifiers: ["zigbee2mqtt_bridge_0x00bed0000000beef"], name: "Zigbee2MQTT Bridge", model: "Bridge" },
  }));
  await info(0);
  const stop = await t.mqtt(PERMIT, (payload) => info(JSON.parse(payload).time));
  await t.until(async () => (await t.state(SWITCH).catch(() => null))?.state === "off", "the bridge's permit-join switch never appeared off");
  return async () => {
    await stop();
    await publish(DISCOVERY, "");
    await publish("zigbee2mqtt/bridge/info", "");
  };
}

export default [
  {
    name: "open Zigbee2MQTT in a home whose automation unlocks on guest mode (typed, OK on the phone), then close it early while open: no ask, the network closes",
    async run(t) {
      const others = await t.keep("lock.entrance_door", "cover.testbed_garage");
      const gone = await bridge(t);
      try {
        const calls = await t.watch("call_service");
        await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "yes" });
        await t.until(async () => (await t.state(SWITCH)).state === "on", "the network didn't open after the OK");
        await t.change(permit(0), { tier: "ordinary", answer: "yes" });
        await t.until(async () => (await t.state(SWITCH)).state === "off", "the network didn't close");
        const sent = await calls();
        t.check(published(sent, 120).length === 1, "the open request didn't go out once");
        t.check(published(sent, 0).length === 1, "the close request didn't go out once");
      } finally {
        await gone();
      }
      await others();
    },
  },
  {
    name: "open Zigbee2MQTT in the same home, Cancel on the phone: typed, nothing published, the network stays closed",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      const gone = await bridge(t);
      try {
        const calls = await t.watch("call_service");
        await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "no" });
        t.check(!published(await calls(), 120).length, "the open request went out after Cancel");
        t.check((await t.state(SWITCH)).state === "off", "the network opened after Cancel");
      } finally {
        await gone();
      }
      await door();
    },
  },
];
