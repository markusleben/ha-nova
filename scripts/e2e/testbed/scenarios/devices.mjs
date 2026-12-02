// Removing a device asks like a delete (#1343): the phone, every time.
const DOOR = { identifiers: ["eval_old_door_sensor"], name: "Eval old door sensor" };
const TOPIC = "homeassistant/binary_sensor/eval_old_door/config";
const DOOR_CONFIG = { name: "Door", unique_id: "eval_old_door_contact", state_topic: "testbed/eval/old_door", device_class: "door", device: DOOR };
const findDoor = async (t) => (await t.ws("config/device_registry/list")).find((d) => d.identifiers?.some(([, id]) => id === DOOR.identifiers[0]));

export default [
  {
    name: "remove an old door sensor: typed, the phone's OK, the device is gone",
    async run(t) {
      const plug = await t.keep("switch.smart_plug");
      try {
        await t.service("mqtt", "publish", { topic: TOPIC, payload: JSON.stringify(DOOR_CONFIG) });
        let device;
        for (let i = 0; i < 20 && !(device = await findDoor(t)); i++) await t.sleep(500);
        t.check(device, "setup: the MQTT door sensor didn't appear");
        await t.change({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "config/device_registry/remove", device_id: device.id } }] }, { tier: "typed", answer: "yes" });
        t.check(!(await findDoor(t)), "the door sensor is still in the device registry");
        await plug();
      } finally {
        await t.service("mqtt", "publish", { topic: TOPIC, payload: "", retain: true });
        const left = await findDoor(t);
        if (left) await t.ws("config/device_registry/remove_config_entry", { device_id: left.id, config_entry_id: left.config_entries[0] }).catch(() => {});
      }
    },
  },
  {
    name: "save a script that removes a Zigbee device, Cancel on the phone: typed, no script",
    async run(t) {
      const draft = { alias: "Eval remove old bulb", sequence: [{ action: "zha.remove", data: { ieee: "00:0d:6f:00:0a:90:69:e7" } }], mode: "single" };
      await t.change({ kind: "write", domain: "script", id: "eval_remove_old_bulb", create: true, draft }, { tier: "typed", reasons: ["DEVICE_REMOVAL"], answer: "no" });
      const saved = await t.ha("GET", "/api/config/script/config/eval_remove_old_bulb").then(() => true, () => false);
      t.check(!saved, "the script was saved");
    },
  },
];
