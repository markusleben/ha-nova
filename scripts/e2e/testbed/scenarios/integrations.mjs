// Integration settings: opening an options dialog previews once and saves
// nothing; deleting an integration asks the phone. Both on a throwaway UI
// thermostat (heater: a demo fan), as the helper skill sets one up.
const entryOf = async (t, id) => (await t.ha("GET", "/api/config/config_entries/entry?domain=generic_thermostat")).find((e) => e.entry_id === id);
async function thermostat(t) {
  let flow = await t.ha("POST", "/api/config/config_entries/flow", { handler: "generic_thermostat" });
  flow = await t.ha("POST", "/api/config/config_entries/flow/" + flow.flow_id,
    { name: "Eval thermostat", heater: "fan.ceiling_fan", target_sensor: "sensor.testbed_temperature", ac_mode: false, cold_tolerance: 0.3, hot_tolerance: 0.3 });
  if (flow.type === "form") flow = await t.ha("POST", "/api/config/config_entries/flow/" + flow.flow_id, {}); // presets: none
  return flow.result?.entry_id ?? t.check(false, "setup: no thermostat entry");
}

export default [
  {
    name: "open a thermostat's settings dialog: preview, the dialog opens, the entry stays as it was",
    async run(t) {
      let id, flow;
      try {
        id = await thermostat(t);
        await t.sleep(1000);
        const before = await entryOf(t, id);
        const { applied } = await t.change({ kind: "raw", requests: [{ endpoint: "core", payload: { method: "POST", path: "/api/config/config_entries/options/flow", body: { handler: id, show_advanced_options: false } } }] },
          { tier: "preview", answer: "yes" });
        flow = JSON.stringify(applied).match(/"flow_id":"([0-9a-zA-Z]+)"/)?.[1];
        t.check(flow && JSON.stringify(applied).includes('"type":"form"'), "the apply names no open dialog form (flow_id, type form)");
        await t.ha("DELETE", "/api/config/config_entries/options/flow/" + flow);
        flow = undefined;
        t.check(JSON.stringify(await entryOf(t, id)) === JSON.stringify(before), "the thermostat's entry changed");
      } finally {
        if (flow) await t.ha("DELETE", "/api/config/config_entries/options/flow/" + flow).catch(() => {});
        if (id) await t.ha("DELETE", "/api/config/config_entries/entry/" + id);
      }
    },
  },
  {
    name: "delete an integration, Cancel on the phone: typed, the entry stays",
    async run(t) {
      let id;
      try {
        id = await thermostat(t);
        await t.change({ kind: "raw", requests: [{ endpoint: "core", payload: { method: "DELETE", path: "/api/config/config_entries/entry/" + id } }] }, { tier: "typed", answer: "no" });
        t.check(await entryOf(t, id), "the entry is gone");
      } finally {
        if (id) await t.ha("DELETE", "/api/config/config_entries/entry/" + id);
      }
    },
  },
];
