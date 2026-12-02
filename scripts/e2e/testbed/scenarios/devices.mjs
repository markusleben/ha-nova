// Removing a device asks like a delete (#1343): the phone, every time.
const DOOR = { identifiers: ["eval_old_door_sensor"], name: "Eval old door sensor" };
const TOPIC = "homeassistant/binary_sensor/eval_old_door/config";
const DOOR_CONFIG = { name: "Door", unique_id: "eval_old_door_contact", state_topic: "testbed/eval/old_door", device_class: "door", device: DOOR };
const findDoor = async (t) => (await t.ws("config/device_registry/list")).find((d) => d.identifiers?.some(([, id]) => id === DOOR.identifiers[0]));
const SCRIPT = "/api/config/script/config/eval_remove_old_bulb";

export default [
  {
    name: "remove an old door sensor: typed, still there until the phone's OK, then gone",
    async run(t) {
      const plug = await t.keep("switch.smart_plug");
      try {
        await t.service("mqtt", "publish", { topic: TOPIC, payload: JSON.stringify(DOOR_CONFIG) });
        const device = await t.until(() => findDoor(t), "setup: the MQTT door sensor didn't appear");
        await t.change({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "config/device_registry/remove", device_id: device.id } }] },
          { tier: "typed", answer: "yes", held: async () => t.check(await findDoor(t), "the device was removed before the tap") });
        await t.until(async () => !(await findDoor(t)), "the door sensor is still in the device registry");
        await plug();
      } finally {
        await t.service("mqtt", "publish", { topic: TOPIC, payload: "", retain: true });
        const left = await findDoor(t);
        if (left) await t.ws("config/device_registry/remove", { device_id: left.id });
        await t.until(async () => !(await findDoor(t)), "cleanup: the door sensor stays");
      }
    },
  },
  {
    name: "save a script that removes a Zigbee device, Cancel on the phone: typed, no script",
    async run(t) {
      const draft = { alias: "Eval remove old bulb", sequence: [{ action: "zha.remove", data: { ieee: "00:0d:6f:00:0a:90:69:e7" } }], mode: "single" };
      try {
        await t.change({ kind: "write", domain: "script", id: "eval_remove_old_bulb", create: true, draft }, { tier: "typed", reasons: ["DEVICE_REMOVAL"], answer: "no" });
        const read = await t.ha("GET", SCRIPT).then(() => "saved", (e) => e.message);
        t.check(read.includes("HTTP 404"), `the script: ${read}`);
      } finally {
        await t.ha("DELETE", SCRIPT).catch(() => {});
      }
    },
  },
];
