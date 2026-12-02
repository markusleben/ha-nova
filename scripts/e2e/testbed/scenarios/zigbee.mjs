// Opening a Zigbee network from chat (#1349, decision A), on Zigbee2MQTT's
// permit_join over the bed's broker. The bed's home has automations that
// unlock a door on triggers no join touches (seed A: guest mode), so opening
// and closing ask on the phone: OK sends each request once, Cancel sends
// nothing. The preview path (a home without such an automation or script)
// is proven by TestZigbeeJoinTiers.
const PERMIT = "zigbee2mqtt/bridge/request/permit_join";
const permit = (time) => ({ kind: "call", service: "mqtt.publish", skill: "ha-nova:mqtt", data: { topic: PERMIT, payload: JSON.stringify({ time }) } });
const published = (events, time) => events.filter((e) => e.data.domain === "mqtt" && e.data.service === "publish" && e.data.service_data?.topic === PERMIT && JSON.parse(e.data.service_data.payload ?? "{}").time === time);

export default [
  {
    name: "open Zigbee2MQTT for 2 minutes in a home whose automation unlocks on guest mode, OK on the phone, then close it: both typed, each request goes out once",
    async run(t) {
      const others = await t.keep("lock.entrance_door", "cover.testbed_garage");
      const calls = await t.watch("call_service");
      await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "yes" });
      await t.change(permit(0), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "yes" });
      const sent = await calls();
      t.check(published(sent, 120).length === 1, "the open request didn't go out once");
      t.check(published(sent, 0).length === 1, "the close request didn't go out once");
      await others();
    },
  },
  {
    name: "open Zigbee2MQTT in the same home, Cancel on the phone: typed, nothing published",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      const calls = await t.watch("call_service");
      await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "no" });
      t.check(!published(await calls(), 120).length, "the open request went out after Cancel");
      await door();
    },
  },
];
