// Renames, room moves, and voice exposure, as checked read-only at the
// maintainer's home on 30.11.2026: a display-name rename asks nothing; an id
// rename, a room move, and exposure to Assist preview once each.
const LAMP = "light.living_room_rgbww_lights"; // automation B follows it
const RENAMED = "light.eval_living_room_lamp";
const update = (payload) => ({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "config/entity_registry/update", ...payload } }] });
const expose = (id, on) => ({ kind: "raw", requests: [{ endpoint: "ws", payload: { type: "homeassistant/expose_entity", assistants: ["conversation"], entity_ids: [id], should_expose: on } }] });
const exposed = async (t, id) => (await t.ws("homeassistant/expose_entity/list")).exposed_entities?.[id]?.conversation === true;

export default [
  {
    name: "rename a lamp, give it a new id, move it, let Assist use it: each at its tier, each read back",
    async run(t) {
      const before = await t.entity(LAMP);
      const wasExposed = await exposed(t, LAMP);
      const follower = await t.keep("automation.b_living_room_light_follows"); // its last_triggered too
      try {
        await t.ws("homeassistant/expose_entity", { assistants: ["conversation"], entity_ids: [LAMP], should_expose: false });
        await t.change(update({ entity_id: LAMP, name: "Eval Sofa Lamp" }), { tier: "ordinary", answer: "yes" });
        t.check((await t.entity(LAMP)).name === "Eval Sofa Lamp", "the new name was not saved");
        await t.change(update({ entity_id: LAMP, new_entity_id: RENAMED }), { tier: "preview", answer: "yes" });
        t.check((await t.entity(RENAMED)).unique_id === before.unique_id, "the new id doesn't name the same lamp");
        const room = before.area_id === "kuche" ? "flur" : "kuche";
        await t.change(update({ entity_id: RENAMED, area_id: room }), { tier: "preview", answer: "yes" });
        t.check((await t.entity(RENAMED)).area_id === room, `the lamp is not in ${room}`);
        await t.change(expose(RENAMED, true), { tier: "preview", answer: "yes" });
        t.check(await exposed(t, RENAMED), "Assist can't use the lamp");
        await follower();
      } finally { // the lamp as up.sh left it, whatever failed
        const id = (await t.entity(RENAMED).catch(() => null)) ? RENAMED : LAMP;
        await t.ws("config/entity_registry/update", { entity_id: id, new_entity_id: LAMP, name: before.name, area_id: before.area_id }).catch(() => {});
        await t.ws("homeassistant/expose_entity", { assistants: ["conversation"], entity_ids: [LAMP], should_expose: wasExposed });
        const back = await t.entity(LAMP);
        t.check(back.name === before.name && back.area_id === before.area_id, "cleanup: the lamp's name or room didn't come back");
      }
    },
  },
  {
    name: "move a lamp to another room, the person says no: preview, its room stays",
    async run(t) {
      const before = await t.entity("light.bed_light");
      await t.change(update({ entity_id: "light.bed_light", area_id: "kuche" }), { tier: "preview", answer: "no" });
      const after = await t.entity("light.bed_light");
      t.check(after.area_id === before.area_id && after.modified_at === before.modified_at, `the registry row changed: area ${before.area_id} -> ${after.area_id}`);
    },
  },
];
