import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

// Roadmap phase 1 (docs/work/2026-11-30-radio-pairing-spec.md), adopt with a
// name (MAR-329) and ids that follow the name (MAR-330).
const flat = (file: string) => readFileSync(file, "utf8").replace(/\s+/g, " ");

describe("Zigbee pairing (pairing.md)", () => {
  const pairing = flat("skills/integration-setup/pairing.md");
  const setup = flat("skills/integration-setup/SKILL.md");

  it("is routed from Add a Device, Zigbee here and codes in pairing-codes.md", () => {
    expect(setup).toContain("- Zigbee (ZHA, Zigbee2MQTT): `pairing.md`;");
    expect(setup).toContain("Z-Wave by SmartStart QR code: `pairing-codes.md`");
    expect(pairing).toContain("Install codes and QR codes: the Home Assistant UI (the CLI refuses them).");
  });

  it("never guesses the stack", () => {
    expect(pairing).toContain("Both: ask which one the user pairs with; never guess.");
  });

  it("opens only when the device is ready, after a fresh baseline", () => {
    expect(pairing).toContain("Nothing opens before that answer");
    expect(pairing).toContain("Read it again right before `ha-nova apply`: that read is the baseline. A failed read: no window; say so.");
    expect(pairing).toContain("the legacy `config_entries` array only when that field is absent");
  });

  it("opens one bounded window through the CLI's own ask", () => {
    expect(pairing).toContain("`ha-nova call zha.permit --set duration=120`");
    expect(pairing).toContain("--set topic=zigbee2mqtt/bridge/request/permit_join --set 'payload={\"time\":120}'");
    expect(pairing).toContain("120 seconds by default; up to 254 when the user asks for longer.");
    expect(pairing).toContain("never longer than 254 seconds, never chained or \"always open\"");
    expect(pairing).toContain("Show the CLI's `say` and follow its `next_step`");
    expect(pairing).toContain("The preview names the length, not a clock time");
    expect(pairing).toContain("A `GATE_DISAGREES` answer: nothing was sent; follow its `next_step` (usually the NOVA App's update: `ha-nova update`).");
    expect(pairing).toContain("the person is asked when the home has an enabled automation or a script that can unlock, open, or disarm something.");
    expect(pairing).toContain("The window starts when the call succeeds: ZHA's answer, or for Zigbee2MQTT a fresh listen on `bridge/info` showing `permit_join: true`. Without that, say the network didn't confirm it is open and stop.");
  });

  it("finds a new device only from a successful read and asks when two joined", () => {
    expect(pairing).toContain("A failed or empty read proves nothing: never say \"joined\" or \"nothing joined\" from it.");
    expect(pairing).toContain("A device that joined before the first watch read counts the same.");
    expect(pairing).toContain("Two or more: close first (step 7), then list them and ask which is which.");
    expect(pairing).toContain("Speak at most every 30 seconds");
  });

  it("closes early and never retries an unknown outcome", () => {
    expect(pairing).toContain("As soon as the number of devices the user wanted has appeared, close");
    expect(pairing).toContain("the same call without a router: it closes the whole network and usually runs at once, also while the window is open. If the CLI asks (something the closing sets off can unlock, open, or disarm, or it couldn't check), follow it.");
    expect(pairing).not.toContain("for opening and for closing");
    expect(pairing).toContain("An open or close whose outcome is unknown is never retried or extended");
    expect(pairing).toContain("A publish the broker took is not the bridge's answer.");
  });

  it("names the device with the name and room already given", () => {
    expect(pairing).toContain("`add-device.md` → Name and Room, with the name and room the user already gave; then its Ids Offer, once.");
  });

  it("says when nothing joined and offers one more try", () => {
    expect(pairing).toContain("too far from the hub or a router, not in pairing mode, still paired elsewhere (reset it), a weak battery");
    expect(pairing).toContain("Offer one more try");
    expect(pairing).toContain("say no new device appeared in Home Assistant");
  });

  it("removes only where the protected-device guard runs", () => {
    expect(pairing).toContain("ZHA: `ha-nova:organize` → device delete");
    expect(pairing).toContain("Zigbee2MQTT: its own UI (Remove); HA NOVA doesn't remove through the bridge yet.");
  });

  it("answers whether it is open only from the bridge or this conversation", () => {
    expect(pairing).toContain("ZHA has no readable state: name only the window this conversation opened and its closing time");
  });
});

describe("adopt, name, and ids (add-device.md)", () => {
  const add = flat("skills/integration-setup/add-device.md");

  it("adopts an inbox device as one repair plan", () => {
    expect(add).toContain("An integration's inbox device is a Repairs issue");
    expect(add).toContain('`"steps":[{"step_id":"set_name","body":{"device_name":"<name>"}}]` beside the repair start\'s `body`; one confirmation');
    expect(flat("skills/organize/SKILL.md")).toContain("A Zigbee device: `../integration-setup/pairing.md` → Remove.");
    expect(flat("skills/fallback/SKILL.md")).toContain("| Zigbee pairing: open, close, status, remove | Covered | integration-setup |");
  });

  it("continues a discovery instead of starting a second flow", () => {
    expect(add).toContain("Continue its `flow_id`; never start a second `{\"handler\": …}` flow");
    expect(add).toContain("Every step: `SKILL.md` → Iterate live steps, one preview per form");
    expect(add).toContain("matches the device the user means, even when only one is there");
  });

  it("finds the adopted device by its singular entry first (#1338 review)", () => {
    expect(add).toContain("rows whose singular `config_entry_id` is the new `entry_id`; the legacy `config_entries` array only when that field is absent");
    expect(add).toContain("None or several: list them and ask which gets the name, or skip.");
    expect(add).toContain("Verify: the entry is `loaded`");
  });

  it("names and places in one item at the CLI's tier", () => {
    expect(add).toContain("\"name_by_user\":\"<name>\",\"area_id\":\"<area_id>\"");
    expect(add).toContain("A name and room the user already gave are used, never asked again.");
    expect(add).toContain("with only what the user asked for: name, room, or both");
    expect(flat("skills/organize/SKILL.md")).toContain("rename (ids offer: `../integration-setup/add-device.md`)");
    expect(add).toContain("Promise no second ask the CLI didn't show.");
  });

  it("offers ids once, only from Home Assistant's own read", () => {
    expect(add).toContain("\"type\":\"config/entity_registry/get_automatic_entity_ids\"");
    expect(add).toContain("No rows, `unknown_command`, or a refused read: no offer.");
    expect(add).toContain("Rename Scheme steps 3 to 8 with these rows (no second read, at most 19 per pass)");
    expect(add).toContain("Never rename ids without that yes.");
    expect(flat("skills/ha-nova/safe-refactoring.md")).toContain("Ids that follow a renamed device's name come from Home Assistant's own read");
  });
});
