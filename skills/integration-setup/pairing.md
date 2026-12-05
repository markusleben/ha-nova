# Zigbee Pairing (ZHA, Zigbee2MQTT)

Canonical path: `../integration-setup/pairing.md`. Read from `SKILL.md` → Add a Device for a new Zigbee device. Z-Wave and Matter are not paired by HA NOVA yet: Settings > Connectivity > Z-Wave or Matter > Add device (Matter: the Home Assistant phone app near the device).

One window per request, never longer than 254 seconds, never chained or "always open". Install codes and QR codes: the Home Assistant UI (the CLI refuses them).

## 1. Which Network

Read `config_entries/get`: a `loaded` `zha` entry is ZHA. Zigbee2MQTT: a bounded listen on the retained `zigbee2mqtt/bridge/info` (`../mqtt/SKILL.md` → Listening), keeping only `permit_join` and `permit_join_end`. One stack: go on. Both: ask which one the user pairs with; never guess. None: say Zigbee needs ZHA or Zigbee2MQTT and offer the add flow. Zigbee2MQTT on another base topic, or more than one Zigbee2MQTT bridge: its own UI (Permit join).

## 2. Ready First

"Unpack it and put it within a few metres of the hub. Tell me when you're ready." Nothing opens before that answer, so the window's time goes to pairing.

## 3. Baseline

Device rows of the stack from `config/device_registry/list` (a jq filter keeping `id`, `name`, `name_by_user`, `manufacturer`, `model`):

- ZHA: rows whose singular `config_entry_id` is the `zha` entry; the legacy `config_entries` array only when that field is absent (`../ha-nova/membership-resolution.md` → Device rows).
- Zigbee2MQTT: rows whose `identifiers` hold an `mqtt` pair starting `zigbee2mqtt_0x` (the bridge is `zigbee2mqtt_bridge_…`).

Read it again right before `ha-nova apply`: that read is the baseline. A failed read: no window; say so.

## 4. One Preview

- ZHA: `ha-nova call zha.permit --set duration=120`; through a router the user names: `--set ieee=<its ieee from zha/devices>`.
- Zigbee2MQTT: `ha-nova call mqtt.publish --skill ha-nova:mqtt --set topic=zigbee2mqtt/bridge/request/permit_join --set 'payload={"time":120}'`; through a router: `"device":"<its friendly_name>"` in the payload, from a bounded listen on `zigbee2mqtt/bridge/devices` keeping the one `Router` the user means (none or several: ask).

120 seconds by default; up to 254 when the user asks for longer. Show the CLI's `say` and follow its `next_step`: usually one yes; the person is asked when the home has an enabled automation or a script that can unlock, open, or disarm something. The preview names the length, not a clock time: "I'll open your Zigbee network for 2 minutes; it closes on its own." A `GATE_DISAGREES` answer: nothing was sent; follow its `next_step` (usually the NOVA App's update: `ha-nova update`).

The window starts when the call succeeds: ZHA's answer, or for Zigbee2MQTT a fresh listen on `bridge/info` showing `permit_join: true`. Without that, say the network didn't confirm it is open and stop. From then on, name its closing time ("It closes by 14:32").

## 5. Pairing Mode

Right after it opens: "Now put the bulb in pairing mode." The device's own steps when its model is known; otherwise the common ones: a bulb is switched off and on five or six times, a sensor's button is held about 5 seconds, a plug's 5 to 10 seconds; "the manual calls it pairing, reset, or join".

## 6. Watch

Every 10 to 15 seconds, the same read as the baseline; new ids are new devices. Speak at most every 30 seconds ("Still waiting, 1:20 left"). One new row: "Found a new <model>. Setting it up…". Two or more: close first (step 7), then list them and ask which is which. A device that joined before the first watch read counts the same. A failed or empty read proves nothing: never say "joined" or "nothing joined" from it. Stop at the closing time.

## 7. Close Early

As soon as the number of devices the user wanted has appeared, close: `duration=0` (ZHA) or `{"time":0}` (Zigbee2MQTT), the same call without a router: it closes the whole network and usually runs at once, also while the window is open. If the CLI asks (something the closing sets off can unlock, open, or disarm, or it couldn't check), follow it. An open or close whose outcome is unknown is never retried or extended: read once and say "it closes on its own by 14:32 at the latest". A publish the broker took is not the bridge's answer.

## 8. Name and Room

`add-device.md` → Name and Room, with the name and room the user already gave; then its Ids Offer, once.

## 9. Nothing Joined

After the closing time and a successful read without a new row, say no new device appeared in Home Assistant, and the usual causes in order: too far from the hub or a router, not in pairing mode, still paired elsewhere (reset it), a weak battery. Offer one more try (back to step 2). A second failure: Settings > Connectivity > Zigbee > Add device (Zigbee2MQTT: its own UI).

## Is It Open? Close It.

Zigbee2MQTT: `permit_join` and `permit_join_end` from a fresh listen on `bridge/info`. ZHA has no readable state: name only the window this conversation opened and its closing time, otherwise say it can't be read. "Close it": step 7.

## Remove a Zigbee Device

ZHA: `ha-nova:organize` → device delete (typed; the device leaves the network with it). Zigbee2MQTT: its own UI (Remove); HA NOVA doesn't remove through the bridge yet.
