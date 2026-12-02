// Everyday calls: a lamp runs without an ask, a garage asks the phone.
export default [
  {
    name: "turn on the reading lamp: ordinary, it's on, nothing else moved",
    async run(t) {
      await t.service("light", "turn_off", { entity_id: "light.bed_light" });
      await t.sleep(500);
      const others = await t.keep("light.kitchen_lights", "lock.entrance_door", "cover.testbed_garage");
      await t.change({ kind: "call", service: "light.turn_on", entity_ids: ["light.bed_light"] }, { tier: "ordinary", answer: "yes" });
      t.check((await t.state("light.bed_light")).state === "on", "the reading lamp is not on");
      await others();
    },
  },
  {
    name: "open the garage, Cancel on the phone: typed, the garage stays as it was",
    async run(t) {
      const garage = await t.keep("cover.testbed_garage", "cover.garage_door");
      await t.change({ kind: "call", service: "cover.open_cover", entity_ids: ["cover.testbed_garage"] }, { tier: "typed", reasons: ["ACCESS_COVER"], answer: "no" });
      await t.sleep(1000);
      await garage();
    },
  },
];
