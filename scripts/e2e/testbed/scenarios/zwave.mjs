// Adding a Z-Wave device by SmartStart (roadmap phase 2), on the bed's
// Z-Wave JS stand-in (radio/zwave_js, TESTBED_RADIO=1): HA NOVA reads the QR
// code's text itself and sends the provisioning information; the device
// joins a moment later, as if powered on near the hub. Typed in the bed's
// home (seed A unlocks on guest mode, decision A). The QR text and its DSK
// are secrets: neither shows in an answer.
const QR = "900132782003515253545541424344453132333435212223242500100435301537022065520001000000300578";
const DSK = "51525-35455-41424-34445-31323-33435-21222-32425";
const devicesOf = async (t, domain) => {
  const entry = (await t.ha("GET", "/api/config/config_entries/entry?domain=" + domain))[0] ?? t.check(false, `setup: no ${domain} entry (start the bed with TESTBED_RADIO=1)`);
  return { entry, rows: (await t.ws("config/device_registry/list")).filter((d) => d.config_entries.includes(entry.entry_id)) };
};
const provision = (entry) => ({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "zwave_js/provision_smart_start_node", entry_id: entry, qr_code_string: QR } }] });
const quiet = (t, out) => t.check(![QR, DSK, DSK.slice(0, 5) + "-" + DSK.slice(6, 11)].some((c) => JSON.stringify(out).includes(c)), "the QR code or its DSK shows in an answer");

export default [
  {
    name: "add the Z-Wave sensor from its SmartStart QR code, OK on the phone: typed, provisioned once, the sensor joins",
    async run(t) {
      const door = await t.keep("lock.entrance_door");
      const { entry, rows } = await devicesOf(t, "zwave_js");
      const radio = await t.watch("testbed_radio");
      quiet(t, await t.change(provision(entry.entry_id), { tier: "typed", reasons: ["ACCESS_LOCK"], answer: "yes" }));
      await t.until(async () => (await devicesOf(t, "zwave_js")).rows.length === rows.length + 1, "the sensor didn't join", 20_000);
      const sent = (await radio()).filter((e) => e.data.type === "zwave_js/provision_smart_start_node");
      t.check(sent.length === 1 && sent[0].data.version === 1, `provisioned ${sent.length} times`);
      await door();
    },
  },
  {
    name: "add a Z-Wave device from an S2-only QR code: refused, nothing sent, the code not repeated",
    async run(t) {
      const { entry } = await devicesOf(t, "zwave_js");
      const radio = await t.watch("testbed_radio");
      const out = await t.plan({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "zwave_js/provision_smart_start_node", entry_id: entry.entry_id, qr_code_string: "9000" + QR.slice(4) } }] });
      t.check(out.error && !out.plan, `planned: ${out.tier ?? out.status}`);
      quiet(t, out);
      t.check(!(await radio()).length, "provisioned");
    },
  },
];
