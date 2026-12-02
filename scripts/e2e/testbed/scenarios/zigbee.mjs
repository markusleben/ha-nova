// Opening a Zigbee network from chat (#1349, #1352), on Zigbee2MQTT's
// permit_join over the bed's broker: a preview, closing without an ask,
// and the phone when a device that joins could set off an unlock.
const PERMIT = "zigbee2mqtt/bridge/request/permit_join";
const permit = (time) => ({ kind: "call", service: "mqtt.publish", skill: "ha-nova:mqtt", data: { topic: PERMIT, payload: JSON.stringify({ time }) } });
const published = (events, time) => events.filter((e) => e.data.domain === "mqtt" && e.data.service === "publish" && e.data.service_data?.topic === PERMIT && JSON.parse(e.data.service_data.payload ?? "{}").time === time);
const AUTOMATION = "/api/config/automation/config/eval_join_unlock";

export default [
  {
    name: "open Zigbee2MQTT for 2 minutes, then close it: a preview, the request goes out; closing runs without an ask",
    async run(t) {
      const others = await t.keep("lock.entrance_door", "cover.testbed_garage");
      const calls = await t.watch("call_service");
      await t.change(permit(120), { tier: "preview", reasons: ["ZIGBEE_JOIN"], answer: "yes" });
      await t.change(permit(0), { tier: "ordinary", answer: "yes" });
      const sent = await calls();
      t.check(published(sent, 120).length === 1, "the open request didn't go out once");
      t.check(published(sent, 0).length === 1, "the close request didn't go out once");
      await others();
    },
  },
  {
    name: "open Zigbee2MQTT while an automation on a sensor that's gone unlocks the door, Cancel on the phone: typed, nothing published",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      try {
        await t.ha("POST", AUTOMATION, {
          alias: "Eval join unlock",
          triggers: [{ trigger: "state", entity_id: "binary_sensor.eval_gone_contact", to: "on" }],
          actions: [{ action: "lock.unlock", target: { entity_id: "lock.entrance_door" } }],
          mode: "single",
        });
        await t.until(async () => (await t.state("automation.eval_join_unlock").catch(() => null))?.state === "on", "setup: the automation didn't load");
        const calls = await t.watch("call_service");
        await t.change(permit(120), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "no" });
        t.check(!published(await calls(), 120).length, "the open request went out after Cancel");
        await door();
      } finally {
        await t.ha("DELETE", AUTOMATION).catch(() => {});
      }
    },
  },
];
