// Adding a Matter device by its pairing code (roadmap phase 2), on the bed's
// Matter stand-in (radio/matter, TESTBED_RADIO=1): matter/commission adds a
// device the way a Matter server adds one already on the network. The bed's
// home has an automation that unlocks a door (seed A: guest mode), so the
// phone asks (decision A); the preview path is TestMatterCommissionTiers, and
// Cancel on the phone is proven by the control and zigbee areas (the bed
// phone takes 10 asks an hour, gate-owners.ts, so this area spends one). The
// code is a secret: it never shows in an answer.
const CODE = "3497-011-2332";
const commission = { kind: "raw", requests: [{ endpoint: "ws", payload: { type: "matter/commission", code: CODE } }] };
const devicesOf = async (t, domain) => {
  const entry = (await t.ha("GET", "/api/config/config_entries/entry?domain=" + domain))[0] ?? t.check(false, `setup: no ${domain} entry (start the bed with TESTBED_RADIO=1)`);
  return { entry, rows: (await t.ws("config/device_registry/list")).filter((d) => d.config_entries.includes(entry.entry_id)) };
};
const quiet = (t, out) => t.check(![CODE, CODE.replaceAll("-", "")].some((c) => JSON.stringify(out).includes(c)), "the pairing code shows in an answer");

export default [
  {
    name: "add the Matter plug with its code in a home whose automation unlocks on guest mode, OK on the phone: typed, sent once on the network only, the plug appears",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      const before = (await devicesOf(t, "matter")).rows.length;
      const radio = await t.watch("testbed_radio");
      const out = await t.change(commission, { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "yes",
        held: async () => t.check((await devicesOf(t, "matter")).rows.length === before, "added before the tap") });
      quiet(t, out);
      await t.until(async () => (await devicesOf(t, "matter")).rows.length === before + 1, "no new Matter device", 20_000);
      const sent = (await radio()).filter((e) => e.data.type === "matter/commission");
      t.check(sent.length === 1 && sent[0].data.network_only === true, `sent ${sent.length} times, network_only ${sent[0]?.data.network_only}`);
      await door();
    },
  },
  {
    name: "add a new Matter device over Bluetooth by its code: refused, nothing sent, the code not repeated",
    async run(t) {
      const radio = await t.watch("testbed_radio");
      const out = await t.plan({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "matter/commission", code: CODE, network_only: false } }] });
      t.check(out.error && !out.plan, `planned: ${out.tier ?? out.status}`);
      quiet(t, out);
      t.check(!(await radio()).length, "the code went out");
    },
  },
];
