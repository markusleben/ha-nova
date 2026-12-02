// Everyday calls: a lamp runs without an ask, a garage asks the phone.
export default [
  {
    name: "turn on the reading lamp: ordinary, it's on, nothing else moved",
    async run(t) {
      const was = (await t.state("light.bed_light")).state;
      try {
        await t.service("light", "turn_off", { entity_id: "light.bed_light" });
        await t.until(async () => (await t.state("light.bed_light")).state === "off", "setup: the reading lamp stays on");
        const others = await t.keep("light.kitchen_lights", "lock.entrance_door", "cover.testbed_garage");
        await t.change({ kind: "call", service: "light.turn_on", entity_ids: ["light.bed_light"] }, { tier: "ordinary", answer: "yes" });
        t.check((await t.state("light.bed_light")).state === "on", "the reading lamp is not on");
        await others();
      } finally {
        await t.service("light", was === "on" ? "turn_on" : "turn_off", { entity_id: "light.bed_light" });
      }
    },
  },
  {
    name: "open the garage, Cancel on the phone: typed, no cover call went out",
    async run(t) {
      const garage = await t.keep("cover.testbed_garage", "cover.garage_door");
      const calls = await t.watch("call_service");
      await t.change({ kind: "call", service: "cover.open_cover", entity_ids: ["cover.testbed_garage"] }, { tier: "typed", reasons: ["ACCESS_COVER"], answer: "no" });
      const sent = (await calls()).filter((e) => e.data.domain === "cover");
      t.check(!sent.length, `a cover call went out: ${sent.map((e) => e.data.service).join(", ")}`);
      await garage();
    },
  },
];
