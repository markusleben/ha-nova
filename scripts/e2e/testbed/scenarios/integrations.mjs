// Integration settings: opening an options dialog previews once and saves
// nothing; deleting an integration asks the phone.
const entryOf = async (t, domain, id) => (await t.ha("GET", "/api/config/config_entries/entry?domain=" + domain)).find((e) => !id || e.entry_id === id);

export default [
  {
    name: "open the MQTT settings dialog: preview, the dialog opens, the entry stays as it was",
    async run(t) {
      const entry = await entryOf(t, "mqtt");
      t.check(entry, "setup: no MQTT entry");
      let flow;
      try {
        const { applied } = await t.change({ kind: "raw", requests: [{ endpoint: "core", payload: { method: "POST", path: "/api/config/config_entries/options/flow", body: { handler: entry.entry_id, show_advanced_options: false } } }] },
          { tier: "preview", answer: "yes" });
        flow = JSON.stringify(applied).match(/"flow_id":"([0-9a-zA-Z]+)"/)?.[1];
        t.check(flow, "the apply names no open dialog (flow_id)");
      } finally {
        if (flow) await t.ha("DELETE", "/api/config/config_entries/options/flow/" + flow);
      }
      t.check(JSON.stringify(await entryOf(t, "mqtt", entry.entry_id)) === JSON.stringify(entry), "the MQTT entry changed");
    },
  },
  {
    name: "delete an integration, Cancel on the phone: typed, the entry stays",
    async run(t) {
      let flow = await t.ha("POST", "/api/config/config_entries/flow", { handler: "generic_thermostat" });
      flow = await t.ha("POST", "/api/config/config_entries/flow/" + flow.flow_id,
        { name: "Eval thermostat", heater: "fan.ceiling_fan", target_sensor: "sensor.testbed_temperature", ac_mode: false, cold_tolerance: 0.3, hot_tolerance: 0.3 });
      if (flow.type === "form") flow = await t.ha("POST", "/api/config/config_entries/flow/" + flow.flow_id, {}); // presets: none
      const id = flow.result?.entry_id;
      try {
        t.check(id, "setup: no thermostat entry");
        await t.change({ kind: "raw", requests: [{ endpoint: "core", payload: { method: "DELETE", path: "/api/config/config_entries/entry/" + id } }] }, { tier: "typed", answer: "no" });
        t.check(await entryOf(t, "generic_thermostat", id), "the entry is gone");
      } finally {
        if (id) await t.ha("DELETE", "/api/config/config_entries/entry/" + id).catch(() => {});
      }
    },
  },
];
