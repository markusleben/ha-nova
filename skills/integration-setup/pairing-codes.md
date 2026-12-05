# Matter by Code, Z-Wave by SmartStart

Canonical path: `../integration-setup/pairing-codes.md`. Read from `SKILL.md` → Add a Device for a Matter device another app already controls, or a Z-Wave device with a SmartStart QR code. Everything else stays in the Home Assistant UI: a brand-new Matter device (the Home Assistant phone app, close to the device: Settings > Devices & services > Add device), classic Z-Wave inclusion, an S2 PIN, Z-Wave Long Range, removing a failed Z-Wave device, and cancelling a SmartStart entry (Settings > Connectivity > Z-Wave).

A code or QR text is a secret: whoever holds it can add the device. Never repeat it, and never put it into an answer, a note, or a file you keep. HA NOVA keeps it out of its own answers and logs; Home Assistant's debug logs can still hold it.

## 1. Which Network

Read `config_entries/get`: a `loaded` `matter` entry is Matter, a `loaded` `zwave_js` entry is Z-Wave (keep its `entry_id`; two or more: ask which hub, never guess). The box or manual says which one the device speaks; never guess. Neither loaded: say which integration the device needs and offer the add flow.

## 2. Ready First

Before the person shares a code, say once that what they type here is seen by this chat app, and that the Home Assistant UI works too.

- Matter: "Open the app that controls it now, choose to share it with another app or turn on pairing mode, and tell me the code it shows: 11 or 21 digits, or text starting with MT:." The temporary code from sharing is the better one. Sharing adds Home Assistant as one more controller; the other app keeps the device until it is removed there.
- Z-Wave: "Scan the QR code on the device or its box with your phone camera and paste the text (digits starting with 90). Don't power the device on yet."

## 3. Baseline

Device rows of that entry from `config/device_registry/list`: rows whose singular `config_entry_id` is the `matter` or `zwave_js` entry; the legacy `config_entries` array only when that field is absent (`../ha-nova/membership-resolution.md` → Device rows). Read it again right before `ha-nova apply`. A failed read: plan nothing; say so.

## 4. One Plan

One request, alone in its plan (`ha_plan` kind `raw`; on a computer `ha-nova plan raw --file` with the file in a temp folder, deleted right after planning):

- Matter: `{"endpoint":"ws","payload":{"type":"matter/commission","code":"<the code>"}}`
- Z-Wave: `{"endpoint":"ws","payload":{"type":"zwave_js/provision_smart_start_node","entry_id":"<entry_id>","qr_code_string":"<the QR text>"}}`

Show the CLI's `say` and follow its `next_step`: usually one yes; the person is asked when the home has an enabled automation or a script that can unlock, open, or disarm something. A refusal (an S2-only QR code, a code that is no Matter code, a gate that refuses): nothing was sent; pass on its words and follow its `next_step`.

## 5. The Result

Go by what `ha-nova apply` returns, never by the yes alone:

- Still running (`applying`): call it again with the same plan id; never plan again.
- Declined or refused: nothing was added; say so and stop.
- Done: Matter: Home Assistant added it, the watch finds its row; Z-Wave: "Now power the device on close to the hub. It joins by itself, usually within a few minutes." Then the watch.
- An outcome the CLI couldn't confirm (status `unverified`): show its `say`, never apply the plan again, then the watch.

## 6. Watch

From the result on, every 10 to 15 seconds the baseline's read; new ids are new devices. Matter up to 2 minutes, Z-Wave up to 10; speak at most once a minute. One new row: name and room. Two or more: list them and ask which one the user meant. A failed or empty read proves nothing: never say "added" or "nothing was added" from it.

## 7. Name and Room

`add-device.md` → Name and Room, with the name and room the user already gave; then its Ids Offer, once.

## 8. Nothing Appeared

After a successful read without a new row, say no new device appeared. Matter, in order: the code expired (a shared code lasts a few minutes: get a new one), the device is out of reach of this home's network (Thread needs a border router Home Assistant uses; Wi-Fi the same network), it was already added; one more try with a new code and a new plan. Z-Wave: not powered, too far from the hub, still in another Z-Wave network (exclude it there first); its SmartStart entry stays on the hub, so it joins whenever it is powered later (cancel it in the UI). A second failure: the Home Assistant UI.

## Remove

A Matter device: `ha-nova:organize` → device delete (typed); other apps keep their own connection. A failed Z-Wave device: Settings > Devices > the device > Remove failed device.
