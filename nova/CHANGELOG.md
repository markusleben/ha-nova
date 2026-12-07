# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/) and [Semantic Versioning](https://semver.org/).

## [Relay 0.13.41] - 2026-12-07

### Changed
- Chat apps get HA NOVA 0.42.0: in Claude, a card under the answer follows a phone confirmation until it ends, and a preview approved in the chat gets one button named for the action. The bridge serves the card and a new read-only tool, `ha_status` ("Check a change"). Unlocks, the alarm, and deletes get no button; they still wait for the phone or a code.
- Cards show on claude.ai and in the Claude phone app; the Claude desktop app's chat shows the same answers as text.

### Upgrade notes
- Computers on HA NOVA 0.42.0 ask you to update this App. Update this App first, then each computer.
- ChatGPT keeps the old tool list until you choose Refresh once (chatgpt.com/plugins → HA NOVA → Refresh); Claude may ask once to allow "Check a change".
- Going back to App 0.13.40: its bridge serves no card and refuses `ha_status`, so new answers are text and an open card can't show how a change ended. A preview's change is claimed once, so it never runs twice. Everything else keeps working.

## [Relay 0.13.40] - 2026-12-06

### Changed
- Chat apps get HA NOVA 0.41.0: add a Matter device another app already controls by its pairing code, and a Z-Wave device by its SmartStart QR code, from the chat. Codes, QR text, and DSKs never appear in answers.
- This App's safety check rates the two new requests (`matter/commission` on the network only, `zwave_js/provision_smart_start_node`) with HA NOVA 0.41's rules: a preview, or a person's OK when the home has an enabled automation, or a script, that can unlock, open, or disarm something, or when that can't be checked.
- It rates closing a Zigbee2MQTT network with HA NOVA 0.41's rules too: only what the close really sets off counts, as for an everyday light change, plus the exact topics the close publishes.
- The Relay waits up to 120 seconds for `matter/commission`, which can take that long while the Matter server looks for the device; every other request keeps its usual wait.

### Upgrade notes
- Computers on HA NOVA 0.41.0 ask you to update this App. Update this App first, then each computer.
- Going back to App 0.13.39: its safety check doesn't know the Matter and Z-Wave requests and refuses them with nothing sent, and it may hold a Zigbee2MQTT close for a person's OK (stricter, never looser). Everything else keeps working.

## [Relay 0.13.39] - 2026-12-05

### Changed
- Chat apps get HA NOVA 0.40.0: shorter plan output (at most 8 reasons plus a count per kind), dropped reads retried one at a time, and an honest answer when ChatGPT itself stops a step, with the Home Assistant list link for a blocked automation or script delete.
- This App's safety check rates closing a Zigbee network with HA NOVA 0.40's rules: a ZHA close is ordinary, and a Zigbee2MQTT close is ordinary unless the close itself could set off an unlock, opening, or disarm, or can't be checked.

### Upgrade notes
- Computers on HA NOVA 0.40.0 ask you to update this App. Update this App first, then each computer.
- ChatGPT users Refresh HA NOVA once under chatgpt.com/plugins after this update; the chat asks once.
- Going back to App 0.13.38: its safety check may rate a Zigbee close typed and holds it for a person's OK on the phone or the NOVA page (stricter, never looser). Everything else keeps working.

## [Relay 0.13.38] - 2026-12-02

### Changed
- Chat apps get HA NOVA 0.39.0: pair a Zigbee device with ZHA or Zigbee2MQTT from the chat, then name it and put it in a room.
- This App's safety check rates opening and closing a Zigbee network with HA NOVA 0.39's rules (`ZIGBEE_JOIN`): a preview, or a person's confirmation when the home has an enabled automation, or a script, that unlocks, opens, or disarms something. A Zigbee2MQTT `permit_join` request in its strict shape is no longer held for every open.

### Upgrade notes
- Computers on HA NOVA 0.39.0 ask you to update this App. Update this App first, then each computer.
- Going back to an older App: a 0.39 computer refuses a ZHA pairing that needs a confirmation before anything is sent (`GATE_DISAGREES`), because the older safety check doesn't ask for it. A Zigbee2MQTT pairing asks on the phone or the NOVA page, as before. Everything else keeps working.

## [Relay 0.13.37] - 2026-12-01

### Changed
- Chat apps get HA NOVA 0.38.0: removing or unpairing a device through its integration (for example `zha.remove` or `homekit.unpair`) asks like a delete, and requests that use the 2026-07-28 connection rules get error statuses and header checks.
- This App's safety check rates removing or unpairing a device with HA NOVA 0.38's rules (`DEVICE_REMOVAL`), so it needs a person's confirmation.
- Raw reads are cleaned of secrets row by row: only rows that may hold one go through the full redaction, so large answers such as the entity registry reach the safety check sooner. The answers are the same as before.

### Upgrade notes
- Computers on HA NOVA 0.38.0 ask you to update this App. Update this App first, then each computer.
- Going back to an older App: a 0.38 computer refuses to remove or unpair a device before anything is sent (`GATE_DISAGREES`), because the older safety check doesn't ask for it. Everything else keeps working.

## [Relay 0.13.36] - 2026-11-30

### Added
- A repair or setup dialog can take one confirmation. A computer may send a flow start together with the forms it fills in (`steps`); this App's safety check rates the start and every declared form together, so one approval covers the dialog. `/health` advertises `flows: 1`.

### Changed
- Chat apps get HA NOVA 0.37.0: the known forms of a repair or setup dialog share one OK, and naming a waiting Homematic(IP) Local device shows only a preview. An update plan checks again, after the OK, which device its update belongs to.

### Fixed
- Chat apps: the first call right after this App restarts no longer stops on a passing read failure. HA NOVA reads once more when time allows; if that read fails too, the call still stops and says why.

### Security
- A declared form passes without its own approval only when the computer (or the standalone container's token) that started the dialog sends it, it is the next declared form for the form Home Assistant shows, its body is exactly the declared one, and no other form of that dialog is still waiting for its answer. Any other request on the dialog ends that binding, and so does a restart; each such case asks again. The bindings live in memory only, at most 64 starts and 64 dialogs.

### Upgrade notes
- Computers on HA NOVA 0.37.0 ask you to update this App. Update this App first, then each computer.
- Going back to an older App: a computer then refuses a plan with declared forms before anything is sent (`FLOW_STEPS_NEED_APP_UPDATE`), and each form asks on its own again.

## [Relay 0.13.34] - 2026-11-26

### Changed
- Chat apps get HA NOVA 0.36.0. Its safety check sends a plan's reads together, so planning a light call on a slow connection takes less than half the time, and an empty or malformed answer from Home Assistant now counts as unread, so the change asks instead of running right away.
- In chat apps, a plan that renames several entities checks each one right before its write.

### Fixed
- In chat apps, the first call right after this App restarts, for example after an update, no longer stops because Home Assistant's list of services went unread. A read sent ahead of the plan that gets no answer is read again by the step that needs it.

### Security
- A computer connected with a code that an administrator other than the owner made works only while that person is still an active administrator. Each of its requests reads Home Assistant's users: a demoted, deactivated, or deleted maker gets `401 UNAUTHORIZED` ("connect it again"), and an unreadable users list gets `503 ROLE_UNKNOWN`. If the role comes back, the computer works again. The owner's codes, sign-in pairing, and this App's own devices are not affected.
- In chat apps, a change uses the person's Home Assistant role as read right before it runs, under the same lock as the change.

### Upgrade notes
- Computers on HA NOVA 0.36.0 ask you to update this App. Update this App first, then each computer.
- Computers an administrator connected before this version keep their access: revoke them on the NOVA page and connect them again to get the check.
- Going back to an older App leaves the computers an administrator connected on this version unknown (`401`): connect them again, and once more after updating back, because a computer connected on the older App isn't checked. Every other computer keeps working.

## [Relay 0.13.32] - 2026-11-23

### Changed
- Chat apps get HA NOVA 0.35.0.
- The safety check of HA NOVA 0.35 reads the automation and script settings it needs in batches of up to 16 per request (`POST /ws` with `batch`; `/health` reports `ws_batch: 1`), so planning a change waits for fewer round trips on a slow connection. A batch may carry only automation and script config reads, this App's safety check rates every item, the reads get 10 seconds together, and this App's own keys can't send one.
- A phone question this App holds for a computer carries the NOVA page path when the App knows it: a plain tap opens that request on the NOVA page, where approving still needs the page's own button. A request that has ended by then says so instead of showing another one.
- Other phone questions, chat apps' included: a plain tap still never answers. On Android the notification stays; on an iPhone an unanswered question can come back once, quietly. The notification that links a phone now explains how to answer.
- The safety check counts scripts and automations near a thermostat's heater only when they could react: a script nearby counts while it runs (or when its state can't be read), and an automation listening to every state change counts unless its filter provably names something else. Triggers that name an entity by its registry id now count. When calls stay unbounded for such a thermostat, set up in YAML or in the UI, the plan names why.
- In chat apps, the snapshot list now points to where copies kept by deletes are listed.

### Security
- The WebSocket library is updated to a release that fixes a remote memory-exhaustion issue (ws 8.23.0).

### Upgrade notes
- Computers on HA NOVA 0.35.0 ask you to update this App. Update this App first, then each computer, then plan again: some plans saved before the update need a fresh preview.
- HA NOVA 0.35 on an older App reads one at a time, and its phone questions carry no NOVA page link. HA NOVA 0.34 on this App: if the computer would ask but this App wouldn't, the change is refused and nothing is sent.

## [Relay 0.13.31] - 2026-11-20

### Changed
- Chat apps get HA NOVA 0.34.0.
- A generic thermostat or hygrostat set up in YAML no longer makes everyday calls ask where HA NOVA can verify it and its heater, a template switch included, in the safety check and in chat apps. This needs this App's file access on. A file changed since Home Assistant started, or anything HA NOVA can't verify, keeps the call asking and names the helper; restarting Home Assistant clears a changed file. For this, listing files now also reports each entry's change time, without reading any content.
- For a thermostat or hygrostat set up in YAML or in the UI, an automation that only turns its heater back on or off after the heater reconnects no longer makes a call ask on its own, as long as nothing reacts to that automation running.
- The App starts faster: it no longer starts two helper processes before the Relay. Its image no longer ships npm, TypeScript sources, or source maps.
- `/health` counts snapshots faster.

### Removed
- The standalone container connects with its relay token (`RELAY_AUTH_TOKEN`) only: it no longer logs a six-digit pairing code at startup and has no code exchange (`POST /pair`). This App is unchanged: computers still pair with a sign-in or a six-digit code from the NOVA page.
- The standalone container's Home Base page, which could never load there; the App's own NOVA page is unchanged.
- This App no longer retries pairing replies saved by an App from before July 2026. Updating straight from such an App in the middle of a pairing means starting that pairing again; paired computers are unaffected.

### Upgrade notes
- Computers on HA NOVA 0.34.0 ask you to update this App.
- Standalone container: pull the new image and recreate the container with the same `RELAY_AUTH_TOKEN` and data volume. Existing connections keep working; a new computer connects with that token.

## [Relay 0.13.30] - 2026-11-19

### Changed
- Chat apps get HA NOVA 0.33.0.
- A chat code for a computer nobody sits at: on the NOVA page, the owner can let a computer confirm unlocks, doors, gates, garages, the alarm, and deletes with a four-digit code in the AI chat ("Confirm with a chat code instead"). It is off by default, replaces one-click confirming on that computer, and a linked phone ends it. This App draws the code for one ask only, accepts it once for exactly the change shown, and cancels the ask after three wrong codes. It works when the AI runs `ha-nova apply` in a terminal, for the first confirmation of a change; other routes and later steps ask on the phone or the NOVA page. The assistant sees the code too and can type it itself, so a linked phone stays the safer choice. After pairing a computer with a code, the NOVA page shows it right away, so the owner can choose there how it confirms. "Turn off the chat code" ends waiting code asks, and the NOVA page lists these approvals as confirmed with a chat code.
- HA NOVA 0.33 learns from this App whether a phone is linked for its computer, so it points you to the NOVA page when only the page can confirm.

### Fixed
- An open logbook or an entity's history no longer makes an everyday action ask on its own, in the safety check and in chat apps. Running automations and scripts that may react to the call still count.

### Upgrade notes
- Computers on HA NOVA 0.33.0 ask you to update this App.
- Update HA NOVA on every computer to 0.33.0. HA NOVA 0.32 refuses a change it would ask for but this App wouldn't, and says to update; nothing is sent. The chat code needs both updated, and a computer paired before 0.32 pairs again first; a Mac also finishes the old Link sign-out HA NOVA asks for.

## [Relay 0.13.29] - 2026-11-17

### Changed
- Chat apps get HA NOVA 0.32.0.
- One-click confirming on your own computer: on a computer you marked as yours (when pairing or on the NOVA page) with confirming in its window on, unlocking, opening a door, gate, or garage, turning off the alarm, and deletes can be confirmed with Confirm in the window there. This App accepts that click once, for exactly the change shown. Your linked phone then asks only when nobody confirms at the computer; after a click there it gets a quiet note instead, and a question it already showed goes away.
- The NOVA page shows for each computer whether it can confirm with one click, with one button for the owner to turn it on or off, and lists the recent changes confirmed in a window.
- Each computer may ask up to 60 times an hour; its phone still asks at most 10 times an hour.
- A computer paired again through your Home Assistant sign-in can replace its older entry on the NOVA page and keep its linked phone.

### Fixed
- Fewer asks in a home with a cover watchdog: a light no longer asks when the watchdog acts right away (no delay or wait) and none of the covers it could move is a garage door, gate, or door.
- Chat apps read automations whose ID is a number (as written in YAML); before, such an ID broke the automation list.

### Upgrade notes
- Computers on HA NOVA 0.32.0 ask you to update this App.
- Update HA NOVA on every computer to 0.32.0. A computer paired before 0.32.0 pairs again once to confirm with one click; until then its window only waits.

## [Relay 0.13.28] - 2026-11-14

### Changed
- Chat apps get HA NOVA 0.31.0.
- Every Home Assistant administrator can use the NOVA page: connect a computer with a six-digit code, revoke a computer, and approve. Turning chat apps on or off, their settings, and resetting the device registry stay with the owner.
- The NOVA page and the approval page update on their own. A request waiting for your OK sits at the top ("Confirm or decline"); the approval page shows a countdown and Approve and Cancel side by side, and goes back to the NOVA page once nothing is left.
- The window on a computer opens its request directly on the NOVA approval page.
- Phone asks pause only after five asks in a row go unanswered, for 5 minutes (before: three, for 15 minutes). The NOVA page shows the unanswered requests, and "Ask on the phone again" ends a pause.
- The safety check answers HA NOVA's log reads with log facts: counts per integration and level, and since when, never the log's lines.
- HA NOVA's system check-up can read the memory and CPU of Home Assistant, the Supervisor, and your Apps.
- Chat apps: log facts, Marketplace installs and removals (each after your OK), the update advisor, and the system check-up.

### Fixed
- Answers of several MB, such as the entity list of a home with thousands of entities, pass the safety check. Before, they failed, and everyday changes such as a light asked on the phone.
- The safety check reads which switch a thermostat or hygrostat made in Home Assistant's UI turns on, so in homes with such a helper, everyday changes no longer ask on the phone because of it.

### Upgrade notes
- Computers on HA NOVA 0.31.0 ask you to update this App.
- Update HA NOVA on every computer to 0.31.0.

## [Relay 0.13.27] - 2026-11-12

### Fixed
- The safety check: fixing a repair or changing part of an integration's setup (a sub-entry) now waits for your OK, also when a step is only opened. The integration decides what such a step does, and it may remove devices or entities. Before, it was only previewed.

## [Relay 0.13.26] - 2026-11-11

### Changed
- Chat apps get HA NOVA 0.30.0.
- The safety check: this App checks every change a computer sends. Unlocking, opening a door, gate, or garage, turning off the alarm, deletes, and file writes wait for an OK on your linked phone or on the NOVA page ("Waiting for your OK"). The window on the computer only waits.
- Chat apps: HA NOVA can list and delete the pictures and videos in your www folder. Each delete asks like unlocking a door, and this App keeps a copy for 30 days, so "undo" puts it back.
- When an update changes HA NOVA's tools, chat-app users are told once to refresh ChatGPT, and the NOVA page shows it for 30 days.
- The part of this App that checks changes and talks to chat apps is built with Go 1.26.11, which closes a security hole in its web server.

### Removed
- The old shared key ("Relay Auth Token"), the "Home Assistant token" option, and "Revoke legacy access" on the NOVA page.

### Upgrade notes
- Computers that still use the shared key (Relay Auth Token) must pair again: run ha-nova setup once on each (a --service install: ha-nova pair --credential-store=file).
- Update HA NOVA on every computer to 0.30.0: an older HA NOVA can't get unlocks, deletes, and other big changes through this App.

## [Relay 0.13.24] - 2026-11-08

### Changed
- Chat apps get HA NOVA 0.29.0.
- Chat apps: HA NOVA no longer reads Home Assistant's logs, which can hold passwords and keys. When a log would help, it asks you to open Settings > System > Logs and share only the lines that matter.
- Chat apps: writing a file in your config folder, or changing where backups go, asks for the same confirmation as unlocking a door.
- Chat apps: editing one of your own automations or scripts, or renaming a device or entity, runs right away when HA NOVA can put it back, and "undo" restores it. New ones, deletes, and anything that unlocks still ask.

### Fixed
- Chat apps: changes that would drop aliases, labels, trackers, or voice-assistant settings save a copy first, and so does overwriting or deleting a file in your config folder.

### Upgrade notes
- Computers on HA NOVA 0.29.0 ask you to update this App.

## [Relay 0.13.23] - 2026-11-07

### Fixed
- Chat apps: an automation built from a blueprint is checked with its own extra actions, so unlocking a door asks first.
- Chat apps: checking a change to a large automation takes much less time.

### Upgrade notes
- Computers on HA NOVA 0.28.3 ask you to update this App.

## [Relay 0.13.22] - 2026-11-06

### Fixed
- Chat apps: after you create or change an automation or script, HA NOVA offers a test preview in one line. Say yes to see what would switch before anything runs.
- Chat apps: checking a change to a large automation reads fewer states.
- Chat apps: confirmations stay in your language when a big check runs out of time, and a phone ask ends in time instead of waiting past it.

### Upgrade notes
- Computers on HA NOVA 0.28.3 ask you to update this App.

## [Relay 0.13.21] - 2026-11-06

### Fixed
- Chat apps get HA NOVA 0.28.3 and its fixes.
- Chat apps: reading the weather, a calendar or a to-do list no longer pulls unrelated automations into the check. Changing an automation whose script reads the weather, for example, no longer asks about everything that reacts to the weather.
- Chat apps: a big check usually gets more time before it stops, and never less than before. If that's not enough, HA NOVA says it ran out of time and suggests trying again or smaller steps. You're still asked to confirm.
- Chat apps: the list of changes in a to-do preview no longer shows the item's internal code.

### Upgrade notes
- Computers on HA NOVA 0.28.3 ask you to update this App.

## [Relay 0.13.20] - 2026-11-05

### Fixed
- Chat apps get HA NOVA 0.28.2 and its fixes.
- Chat apps: a change that would set off an automation that unlocks a door, opens a gate or garage, or disarms an alarm asks you first, also for calendar events, helpers, device and integration settings, renames and new zones.
- Chat apps: a call with an exclude list, new in Home Assistant 2026.11, is refused, so a call can't do less than its preview says.
- Chat apps: removing or changing a to-do item names the item in the preview and on the phone, not an internal code.

### Changed
- Updated libraries, including fixes for reconnect hangs in the App's connection to Home Assistant.

### Upgrade notes
- Computers on HA NOVA 0.28.2 ask you to update this App.

## [Relay 0.13.19] - 2026-11-04

### Fixed
- Chat apps get HA NOVA 0.28.1 itself. App 0.13.17 brought the same fixes, but still told Claude and ChatGPT it was HA NOVA 0.28.0.

### Upgrade notes
- Computers on HA NOVA 0.28.1 ask you to update this App.

## [Relay 0.13.17] - 2026-11-03

### Fixed
- Chat apps: a change to an automation that many other automations react to no longer fails with "something changed since the preview" every time. HA NOVA checks what the change sets off much faster, and a check that still had to stop early is no longer mistaken for a change in your home. A real change since the preview still means a new preview. This applies to every HA NOVA caller, chat apps and computers alike.
- Home Assistant 2026.11 builds HACS in as the Marketplace. Chat apps no longer say HACS is missing there: they show what the Marketplace installed and give the steps in Home Assistant for the rest.
- Changing a repeating calendar event so it keeps fewer dates takes your own confirmation, like a delete: Home Assistant can then remove more dates than the change names. This applies to chat apps with this App and to computers with HA NOVA 0.28.1.
- HA NOVA refuses a web address with a password in it going into Home Assistant, such as its external URL or a blueprint's source address. This applies to chat apps with this App and to computers with HA NOVA 0.28.1.
- Chat apps: a dashboard change that never reached Home Assistant stays ready to try again instead of being used up.

### Security
- The part of this App that talks to chat apps is built with Go 1.26.10, which closes known security holes in its web server, encryption and network code.

### Upgrade notes
- Computers on HA NOVA 0.28.1 ask you to update this App.

## [Relay 0.13.16] - 2026-11-03

### Fixed
- Changing a dropdown helper's options or a schedule's times no longer drops the others when the AI sends only the new ones, in chat apps and on computers alike. An update that removes some is refused unless HA NOVA saves a copy of the helper first. A planned update never goes over a helper changed in Home Assistant since its preview.

### Upgrade notes
- Computers on HA NOVA 0.28.1 ask you to update this App.

## [Relay 0.13.15] - 2026-11-03

### Fixed
- HA NOVA refuses a password, key, or other secret it can recognize going into an App's settings: you enter it in the App's Configuration tab in Home Assistant (Settings > Apps). This applies to chat apps with this App and to computers with HA NOVA 0.28.1.

### Upgrade notes
- Computers on HA NOVA 0.28.1 ask you to update this App.

## [Relay 0.13.14] - 2026-11-03

### Fixed
- Reordering a to-do list goes in a change of reorders only. Together with renaming a list or turning one on, a reorder could skip HA NOVA's check of what listens to the list, such as an automation that unlocks a door when the shopping list changes; HA NOVA now refuses that mix and asks you to make the other changes first. This applies to every HA NOVA caller, chat apps and computers alike.

### Upgrade notes
- Computers on HA NOVA 0.28.1 ask you to update this App.

## [Relay 0.13.13] - 2026-11-03

### Fixed
- HA NOVA refuses a password, PIN, or key it can recognize going into a setup or repair form, and when a form asks for one, the AI sends you to Home Assistant to finish there (Settings > Devices & services, or Settings > System > Repairs). This applies to every HA NOVA caller, chat apps and computers alike.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.12] - 2026-11-03

### Fixed
- Saving a scene no longer drops its other lights and devices when the AI sends only the new one. A save that removes some is refused unless HA NOVA saves a copy of the scene first, the preview names what leaves the scene, and a scene changed in Home Assistant since the preview is never saved over. This applies to every HA NOVA caller, chat apps and computers alike.
- HA NOVA can't stop or restart the NOVA Relay App itself, directly or through a scene, script, or automation, which would cut it off in the middle of a request. This applies to every HA NOVA caller, chat apps and computers alike. Starting and updating the App still work.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.11] - 2026-11-03

### Fixed
- Chat apps: when Home Assistant answers slowly, HA NOVA checks the linked phone a second time before it gives up. If that fails too, the assistant says Home Assistant was too slow and that nothing on the phone needs fixing, instead of blaming the phone.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.10] - 2026-11-02

### Changed
- Chat apps: pausing or skipping music, choosing a source, muting and a small volume change now run right away. So does switching a room's lights (up to 30 lights, none on a device with a lock) and, at Manage everything, adding to or checking off a to-do list. A big volume jump, playing something new, speaker groups, removing items, and anything that sets off something riskier still ask first.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.7] - 2026-11-02

### Fixed
- Chat apps: before a delete, the assistant says what uses the item, and a delete, rename, or disable without a copy is planned again with one first. Several scenes, or several helpers, go into one change with one question. After a YAML file changes, the assistant checks the configuration at once.
- Chat apps: the assistant asks once, with the preview, instead of before and again after it. Above a chat code, it says once that it can see the code too.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.6] - 2026-11-02

### Fixed
- Chat apps: when you ask to create, change, or delete several automations or scripts at once, HA NOVA now tells the AI to ask you once for all of them instead of once per item.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.5] - 2026-11-02

### Fixed
- Chat apps: several requests sent at once now wait their turn, up to 30 seconds, instead of answering "busy" while no change is running.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.4] - 2026-11-02

### Fixed
- Chat apps: while a big change runs, the AI no longer promises to check back or to report the result on its own, which a chat AI can't do once its answer ends. It keeps asking in the same answer; if it stops anyway, HA NOVA's message asks you to ask again for the result.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.3] - 2026-11-01

### Fixed
- Chat apps: a big change, such as a batch of 15 automations in a home with 2,000 automations, no longer runs past the chat app's time limit. HA NOVA says it is still making the change, and the AI asks again for the result; the change is never sent twice.
- Chat apps: while a change runs, other requests no longer hang until it ends. Connecting to HA NOVA answers at once; a request that would wait more than 20 seconds answers that HA NOVA is busy, and nothing it asked for runs later.
- Chat apps: someone whose access the owner removes or lowers while their change runs is told the change may have run, not how it ended.
- Chat apps: read only, turned on while a change waits for another one, now stops that change too.

### Changed
- Chat apps now run HA NOVA 0.28.0 with these fixes.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.2] - 2026-10-30

### Fixed
- Room suggestions in chat apps no longer fail when a lock, an alarm panel, or a garage door has no room but a name that matches one. Those devices, and their parent or child devices (for example a hub and its lock), are left out, so the other suggestions can be saved. Moving one of them to a room still takes your own confirmation.
- Chat apps: a device whose parent or child device has a lock, an alarm panel, or a garage door is treated like that device. Moving it to a room, labeling it, or moving, labeling, or changing the entity ID of anything on it takes your own confirmation. Disabling or enabling a hub whose child device has one is refused, because Home Assistant disables and enables child devices with their parent.
- Chat apps: giving a room with a lock, an alarm panel, or a garage door a new label or floor takes your own confirmation.
- Chat apps: showing a hidden lock, alarm panel, or garage door again, or showing or enabling again something on its device or a linked parent or child device, takes your own confirmation.
- Chat apps: a lock's entity ID written with capital letters (for example "LOCK.Front") no longer lets a room, label, or entity ID change skip your own confirmation.

### Changed
- Chat apps now run HA NOVA 0.28.0 with these fixes.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.1] - 2026-10-30

### Changed
- Chat apps now confirm changes to Home Assistant's settings (for example renaming an entity) in Home Assistant's language too, and use Home Assistant's own German words, such as "Automation", "Backup", and "Benutzer". (#901)
- Chat apps now run HA NOVA 0.28.0 with these changes.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.13.0] - 2026-10-29

### Added
- Chat apps for more people in your home: on the NOVA page (Chat apps, then "Who can use it"), tick other Home Assistant users and pick a level for each: Ask only (questions), Use the home (controls devices and runs scenes, scripts, and automations; unlocks, opening a garage door or gate, and turning off the alarm need a tap on their own phone; can't change automations, scripts, or device settings), or Manage everything (administrators only). Nobody gets more than their Home Assistant role allows. "Link phone…" in a person's row links their own phone. (#900)
- "Recent changes from chat apps" on the NOVA page: who changed what, and how it ended. (#900)

### Changed
- The NOVA page quotes the phone's own button in Home Assistant's language while it changes a chat-app phone.
- Chat apps now run HA NOVA 0.28.0 with these changes.

### Upgrade notes
- With anyone besides the owner on the list, going back to an older NOVA App refuses every chat request until you update again. To go back, first untick everyone but you and save.
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.12.2] - 2026-10-29

### Added
- Chat apps: change the phone that confirms, or stop phone confirmations, on the NOVA page (Chat apps, then "Change phone…" or "Stop phone confirmations"). The phone that confirms now asks first. A phone removed from Home Assistant can be replaced there without it, and a first phone can be linked there too. Setup offers the same move after "Use another phone". (#894, #897)

### Changed
- Only the chat-app bridge changes which phone confirms for chat apps, through its own channel inside the App, with a secret Home Assistant never holds. (#894, #897)
- Chat apps now run HA NOVA 0.28.0 with these changes.

### Upgrade notes
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.12.1] - 2026-10-28

### Added
- More of Home Assistant's settings, on a computer and in chat apps: turn integrations on or off, rename or remove them and their subentries, fix or ignore repairs, edit users, change general settings, set the automatic backup schedule, turn on Labs features, import long-term statistics, and delete a device or a blueprint. Each shows a preview first, and deletes and sensitive changes take your own confirmation. (#873, #875, #876, #877)
- Apps and logs on HA OS: HA NOVA reads the Supervisor, Core, host, and App logs, lists your Apps and the store, reads system, storage, network, and hardware info, and installs, removes, or configures an App after your own confirmation. Nothing else in the Supervisor is reachable. This works over HA NOVA's local connection, not through Home Assistant Link. (#883)

### Changed
- The App asks the Supervisor for the "manager" role, which it needs for Apps and logs. HA NOVA itself reaches only the parts listed above. (#883)
- Moving a device with a lock, alarm panel, garage door, gate, or door to another room or label now takes your own confirmation, like the same change on the lock itself. (#885)

### Fixed
- A camera's or image's sign-in token no longer reaches the AI through an ordinary template's output or an automation trace. (#885)
- Removing the integration, subentry, or switch that a lock or gate runs on is refused, like disabling it. (#885)
- An App option that holds a web address with a password stays hidden even with a space in front. (#885)
- Chat apps now run HA NOVA 0.28.0 with these changes.

### Upgrade notes
- Home Assistant lowers the App's security rating by one for its new Supervisor access.
- In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. ChatGPT then gets the new tools.
- Claude asks once more before HA NOVA's tools. Set them again as the NOVA page says: with a phone linked for chat apps, every tool on "Always allow"; without one, all but "Run a confirmed change".
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.28.0 ask you to update this App.

## [Relay 0.12.0] - 2026-10-26

### Added
- Chat apps can now do what HA NOVA on a computer does: rename devices and entities, move them to rooms, set up helpers, scenes, dashboards, and integrations, edit files (with file access on), read the error log, and look at a camera. Every change shows a preview first, with the same confirmations as on a computer. Only setting up HA NOVA itself (setup, pairing, updates, turning chat apps on or off) stays on a computer. (#863, #864, #865, #867)
- NOVA page, Chat apps: under "Add to Claude", what to set so Claude stops asking before every step. With a linked phone: every tool on "Always allow". Without one: every tool but "Run a confirmed change". (#867)

### Changed
- Installing or updating a HACS download, and adding or changing a dashboard resource, now take your own confirmation, like a delete, in chat apps and on a computer: that code runs in every signed-in browser. (#864)
- NOVA page: an administrator who isn't the owner now sees who the owner is and how to get a six-digit code from them, instead of "Owner access required". (#868)

### Fixed
- Chat apps: a camera's or image's short-lived sign-in token, which opens its picture or live video without a login, no longer reaches the AI. (#866)
- Chat apps: disabling a device that has a lock, alarm panel, or garage door, or the switch a lock or cover runs on, is refused, like disabling the lock itself. (#862)
- Chat apps now run HA NOVA 0.28.0 with these changes.

### Upgrade notes
- In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. ChatGPT then gets the new tools.
- Claude asks once more before HA NOVA's tools, because their texts changed. Set them to "Always allow" again, as the NOVA page says.
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.28.0 ask you to update this App; computers on 0.27.x keep working with it.

## [Relay 0.11.5] - 2026-10-24

### Fixed
- NOVA page: the ChatGPT steps quote the labels ChatGPT shows and say to name it HA NOVA. If ChatGPT shows an error right after, choose Connect on the plugin again. (#848)
- Documentation tab: plain words, and Home Assistant Link instead of "Cloud". Troubleshooting is now steps you can follow. (#852)
- Chat apps: an action on a device, like a power strip, also reaches its child devices, like its outlets. Previews of automations and scripts now list them. (#847)
- Chat apps: a new phone question first clears the last result chat apps sent to that phone. On Android, it no longer lands in a group of notifications. (#850)
- Chat apps: previews say "with a backup first", not "backup set to true". (#852)
- Chat apps now run HA NOVA 0.27.3 with these fixes.

### Upgrade notes
- Coming from App 0.11.2 or older? In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. From 0.11.3, no Refresh is needed.
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.27.3 ask you to update this App; computers on 0.27.0 to 0.27.2 keep working with it.

## [Relay 0.11.4] - 2026-10-23

### Fixed
- Android phones can be linked for confirmations, with HA NOVA 0.27.2 on your computer. Before, the question to link, move, or stop never reached most Android phones. Once a phone is linked on your computer, chat apps ask that phone too. (#842)
- Chat apps: the phone's notification and the "waiting for your tap" message now say how to answer on your phone: press and hold on iPhone, pull down on Android. Before, they said to expand the notification. (#842)
- Chat apps: if a phone question gets no answer in time, the chat now says where to turn on that phone's notifications (on Android, also pop-ups). A phone that never had an HA NOVA notification now shows them as pop-ups. (#844, #845)
- Chat apps now run HA NOVA 0.27.2 with these fixes.

### Upgrade notes
- Coming from App 0.11.2 or older? In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. From 0.11.3, no Refresh is needed.
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.27.2 ask you to update this App; computers on 0.27.0 and 0.27.1 keep working with it.

## [Relay 0.11.3] - 2026-10-23

### Fixed
- Chat apps: the line that asks for the code now says how long it works, like "Type this code within 15 minutes:". Other notes left the ask, so Claude can't move them below the code. The note "I can see this code too" now comes only in apps that read HA NOVA's instructions; Claude doesn't. (#837, #838)
- Chat apps: phone tips now name only steps that exist: link a phone on your computer, or check that phone's Home Assistant app. The old tip to link a phone on the NOVA page is gone. (#837)
- NOVA page: plain, true wording. Most computers connect by signing in, and a pairing code works once, for 10 minutes. ChatGPT needs a paid plan that lets you add your own plugins (we tested Pro); on a phone, it can only answer. (#835, #836)
- Chat apps now run HA NOVA 0.27.2 with these fixes.

### Upgrade notes
- In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. ChatGPT then gets the new instructions.
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.27.2 ask you to update this App; computers on 0.27.0 and 0.27.1 keep working with it.

## [Relay 0.11.2] - 2026-10-22

### Fixed
- Chat apps: the code to confirm a change now ends the message in Claude and ChatGPT. How long the code works, and notes like the demo house's hourly reset, come right above it. (#831)
- NOVA page: on a Claude Team or Enterprise plan, an owner adds HA NOVA once for everyone with the new "Add for my organization" link. If Claude opens with no form, the page shows the address to paste. (#830)
- Chat apps: ChatGPT on a phone can't make changes, in its app or in a phone browser. HA NOVA now says to use chatgpt.com on a computer, or the Claude app on the phone. Questions still work on the phone. (#834)
- Chat apps now run HA NOVA 0.27.2.

### Upgrade notes
- In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. ChatGPT then gets the new instructions.
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.27.2 ask you to update this App; computers on 0.27.0 and 0.27.1 keep working with it.

## [Relay 0.11.1] - 2026-10-22

### Fixed
- Chat apps: ChatGPT's phone app can't make changes through plugins you add yourself. HA NOVA now says so and asks you to use chatgpt.com in a browser. Questions still work on the phone. (#824)
- Chat apps: the code to confirm a change now comes last, on its own line, in bold. (#825)
- Chat apps: if nothing changed, the code you typed now works, even when the safety check was slow. If something did change, HA NOVA says what and asks again. (#827)
- Chat apps now run HA NOVA 0.27.1. App 0.11.0 had an early 0.27.0 build, so this also brings every 0.27.0 fix to chat apps, like hiding lock and alarm codes from the AI. (#801)

### Upgrade notes
- In ChatGPT, open chatgpt.com/plugins, choose HA NOVA, then Refresh. ChatGPT then gets the new instructions.
- Computers that are already connected stay connected; no re-pairing.
- Computers on HA NOVA 0.27.1 ask you to update this App; computers on 0.27.0 keep working with it.

## [Relay 0.11.0] - 2026-10-20

### Added
- Use HA NOVA in Claude and ChatGPT, also on your phone, with no computer running. On the NOVA page, open Chat apps and choose "Turn on chat apps" (or turn them on during `ha-nova setup`). Home Assistant restarts once. Then add HA NOVA in Claude (there is an "Add to Claude" button) or in ChatGPT on the web, and sign in to Home Assistant as the owner. Needs Home Assistant 2026.10 or newer and Home Assistant Link with remote access (a subscription from the Home Assistant team) or your own public HTTPS address. Off by default; only the owner can turn it on and use it. Guide: [Use HA NOVA in Claude and ChatGPT](https://github.com/markusleben/ha-nova/blob/main/docs/reference/chat-apps.md). (#756, #758, #760, #762)
- On the NOVA page you can also let chat apps only read, or turn off codes in the chat so risky changes need your phone. (#756)
- In Claude, HA NOVA's tools have plain names, and Claude can stop asking before every step: set the read-only tools and "Control a device" to "Always allow", and keep "Run a confirmed change" on "Needs approval". Answers use your names as in Home Assistant, with no ids. Guide: [Stop Claude from asking before every step](https://github.com/markusleben/ha-nova/blob/main/docs/reference/chat-apps.md#stop-claude-from-asking-before-every-step). (#784)
- Setting up Home Assistant Link as the owner connects a computer with that one sign-in, without the six-digit code. Other users still get the code. (#757)
- When you uninstall HA NOVA from the last computer that uses this App, `ha-nova uninstall` can remove the App too, after the owner signs in. The App now tells a computer whether other devices still use it. (#754)

### Upgrade notes
- **Turn chat apps off before you remove this App or restore an older version** (NOVA page → Chat apps → "Turn off chat apps"). Turning them off removes the part HA NOVA added to Home Assistant (`custom_components/ha_nova`) and signs out its own access.
- Went back to an older App with chat apps still on? Update this App again, then run `ha-nova chat-apps off`. The App also cleans up what is left in Home Assistant when it starts; if the NOVA page says chat apps are not fully off, choose "Finish turning off". (#776)
- Turning chat apps off also removes an empty `custom_components` folder if this App made it. (#793)
- Chat apps help on the NOVA page: if ChatGPT says the OAuth callback data is missing right after you create the plugin, choose Connect on it again. (#792)
- Computers that are already connected stay connected; no re-pairing.
- Computers on the matching HA NOVA release ask you to update this App; computers on an older release keep working with it.
- Still on the old shared access (Relay Auth Token)? HA NOVA 0.27 is the last release that accepts it. Run `ha-nova setup` once on each computer to switch (a `--service` install: `ha-nova pair --credential-store=file`). When every computer has switched, choose "Revoke legacy access" on the NOVA page.

## [Relay 0.10.0] - 2026-10-17

### Added
- Connect a computer by signing in with Home Assistant: the HA NOVA setup on that computer opens your Home Assistant login, you sign in as the owner, and the computer is connected without typing a code. The six-digit code from the NOVA page keeps working as before. Requires the matching HA NOVA release on the computer; older versions keep using the code. (#701)
- While a computer is connecting this way, the NOVA page shows "A computer is connecting through Home Assistant sign-in…" with a Cancel button. (#701)

### Changed
- Home Assistant Cloud is now called Home Assistant Link on the NOVA page and in the documentation, following Nabu Casa's rename. Nothing to change on your side. (#722)

### Upgrade notes
- Computers that are already connected stay connected; no re-pairing.

## [Relay 0.9.1] - 2026-10-15

### Fixed
- A Home Assistant that rejects the Relay's token no longer causes an endless reconnect loop. (#651)
- The Home Assistant WebSocket authentication handshake has a deadline; an abandoned connection is closed instead of wedging later calls. (#627)
- Malformed core REST and Supervisor replies (invalid JSON or UTF-8) fail as `502 / UPSTREAM_HTTP_ERROR` instead of a successful empty result. (#630)
- `RELAY_PORT` must be a plain integer; values such as `8791oops` are rejected at startup. (#630)
- Private `/data` files readable by other users are repaired to owner-only; files owned by another user stop the App with a `chown` hint. Persistence failures are logged with their real cause. (#628)
- Concurrent configuration-snapshot saves can no longer exceed the store's hard caps. (#633)

### Changed
- Published as prebuilt multi-arch images (`ghcr.io/markusleben/{arch}-ha-nova-relay`): Supervisor downloads the App instead of building it on the device. (#674)
- Runtime dependency updates: `ws` 8.22, `home-assistant-js-websocket` 9.7, `@peculiar/x509` 2.1. (#649)

## [Relay 0.9.0] - 2026-08-04

- NOVA page device list: two-step arm/confirm for revoke, legacy revoke, and
  registry reset (device-bound CSRF tokens; typed RESET for the strongest
  gate); per-device added/last-used timestamps; cloud badge and bound HA user
  on the confirm screen.
- Device registry: throttled last-used tracking that survives a broken disk;
  atomic writes clean up their temp files on failure.

## [Relay 0.8.0] - 2026-07-29

### Added
- Optional Home Assistant Cloud ingress for the existing Relay routes, with user-bound device authentication and separately revocable pairings.
- Persistent Relay instance identity so local and Cloud routes cannot silently bind to different App installations.

### Security
- Functional Cloud routes require the Supervisor ingress peer, one Home Assistant user identity, the matching active device, and the current Relay instance.
- Credential-bearing Home Assistant and Supervisor HTTP clients reject redirects.
- Disabled builds expose only Cloud capability discovery and self-revocation; setup and functional Cloud routes remain unavailable.

## [Relay 0.7.1] - 2026-07-23

### Changed
- Migrated the certificate runtime to `@peculiar/x509` 2.0 while preserving existing TLS identities and SPKI pins byte-for-byte. Partial identity recovery now remains retryable after an interrupted write. (#421)
- Updated `ws` to 8.21.1 for corrected fragment accounting and lower defensive fragment/chunk ceilings. (#424)

### Fixed
- Invalid UTF-8, UTF-16, and ambiguous byte-order marks are rejected before Relay route dispatch instead of being decoded with replacement characters. Valid Unicode, including umlauts, remains unchanged. (#423)

## [Relay 0.7.0] - 2026-07-20

### Added
- Secure device pairing: OPAQUE (RFC 9807) handshake over an SPKI-pinned TLS 1.3 device listener; every device gets its own credential and can be revoked individually. (#374)
- NOVA console via Supervisor ingress: generate one-time six-digit pairing codes ("Connect a device"), list paired devices, revoke any one, and manage migrated legacy access. (#374)
- Supervisor-token upstream in App mode — no `HA_LLAT` in the App anymore; standalone Container/Core keeps its server-side token. (#374)
- Automatic legacy migration: the pre-pairing shared relay token is imported as a digest on first start and the stored plaintext is cleared; legacy access keeps working until revoked. (#374)
- The App enables its NOVA sidebar entry once on first start (also right after this update); hiding it afterwards is always respected. (#384)

### Fixed
- Fresh App installs could fail to start because a required option had no default. (#376)

## [Relay 0.6.0] - 2026-07-15

### Added
- Home Base: an admin-only Home Assistant sidebar page with Relay status, the current pairing code, and install guidance.
- `POST /pair`: exchange a short-lived, single-use six-digit code for the Relay token during local setup.
- App-managed persistent Relay tokens when the advanced `relay_auth_token` option is left empty. Existing configured tokens remain compatible.

### Changed
- `/health` now reports the Home Assistant WebSocket disconnect reason (`auth`, `network`, or `never_connected`) and snapshot-store status.
- `LOG_LEVEL` is applied at runtime; rejected auth requests and unexpected request failures now produce useful logs without exposing secrets.
- HTTP request, header, keep-alive, and upstream response limits are explicit and configurable where appropriate.

### Security
- Pairing is peer- and globally rate-limited, returns generic failures, rotates codes after success or expiry, and marks every response `no-store`.
- Home Base requires the real Supervisor ingress peer plus authenticated user headers; direct-port header spoofing is rejected.
- Secret comparisons no longer reveal length through an early return.

## [Relay 0.5.0] - 2026-07-14

### Added
- `POST /backups`: a bearer-authenticated, generic gzip JSON store for named and automatic config snapshots, with bounded save/load/list/delete/prune actions and no Home Assistant business logic.
- Snapshot storage persists in the App data directory and can use a mounted `SNAPSHOT_DIR` in the standalone container.

## [Relay 0.4.1] - 2026-07-12

- The App info page now explains what the NOVA Relay is, what it deliberately does not do, and where the security model lives — instead of a one-line stub. No functional changes.

## [Relay 0.4.0] - 2026-07-11

### Added
- `POST /files`: generic, opt-in file transport for the Home Assistant configuration directory (`list_dir`, `read_file`, `write_file`, `delete_file`). It exists to unlock YAML-only configuration (template/REST/command-line sensors, packages, themes) that has no API.
- App option `file_access: off | read | readwrite` (default **off**), and `FILE_ACCESS` for the standalone container. Nothing is accessible until it is set, and it stays off when no config directory is mounted rather than reporting a mode it cannot serve.

### Security
- Path containment: logical `/config/...` prefix, iterative percent-decoding, control-character rejection, `..` rejection, and a `realpath` check so a symlink inside the config directory cannot point out of it (verified for writes through a symlinked directory too).
- Always denied, in every mode: `custom_components`, `python_scripts` and `www` (Home Assistant EXECUTES what lives there — file access must not become code execution), `.storage`, `.cloud`, `.ssh`, `.git`, `deps`, `ssl`, `tts`, `backups`, plus prefix matches for `secrets.yaml*` (including `.bak`, `~` and `.old` copies, which hold the same credentials), the recorder database and its `-wal`/`-shm` siblings, `.env*`, and log files. The deny rules are re-applied AFTER symlink resolution, so a link with an innocent name cannot launder a denied target.
- Writes are additionally restricted to configuration formats (`.yaml`, `.yml`, `.conf`, `.json`, `.txt`, `.md`): a `.py` or `.sh` can never be planted, even outside the denied directories.
- Text only (binary is refused), 1 MiB read cap and 768 KiB write cap (the write must fit the JSON request body together with its envelope and escaping — an exact 1 MiB limit would surface as an opaque 413), 500 directory entries, no directory deletion.
- Writes are atomic (temp file + rename — a crash cannot leave a half-written configuration) and back up the previous version to `<file>.bak` by default.

## [Relay 0.3.0] - 2026-07-11

### Added
- `collect_events.on_limit: "return"` (window mode): the relay resolves with the events collected so far and marks the response `truncated: true` instead of failing when `max_events`/`timeout_ms` is reached. Enables bounded sniffing of streams that never emit a finish event (MQTT topics, event buses).
- Subscription WS commands are allowed inside a `collect_events` envelope. The collection unsubscribes in its `finally` block and its lifetime is bounded, so nothing leaks; bare subscriptions stay rejected.
- Binary responses on `/core`: non-text/non-JSON upstream bodies (camera frames) are returned base64-encoded with `body_encoding: "base64"` and `content_type`, capped at 8 MiB. They were previously UTF-8 decoded, which silently corrupted every non-ASCII byte.

### Compatibility
- Default behavior is unchanged: without `on_limit` the strict semantics apply, and JSON/text bodies (including the plain-text `/api/error_log`) keep their exact shape.

## [Relay 0.2.6] - 2026-07-08

### Fixed
- **`/health` reports the real Home Assistant connection state** — `ha_ws_connected` previously only reflected whether a connection object existed; because the WebSocket client auto-reconnects, it stayed `true` while HA was down or restarting. The relay now tracks the connection's `ready`/`disconnected` events, so `/health` is truthful between requests without active probing.
- **Bounded REST responses** — the `/core` proxy buffered upstream HA responses without a limit. Responses are now capped at the same 256 MiB ceiling as the WebSocket path, with an actionable error instead of unbounded memory growth.

### Added
- **Relay version response header** — `/ws` and `/core` responses carry `x-ha-nova-relay-version`, so the CLI can warn about an outdated relay during normal skill traffic (throttled), not only on explicit `relay health` runs.
- **Supervisor watchdog** — the add-on config enables `watchdog: tcp://` port liveness so Home Assistant restarts a crashed relay automatically.

### Changed
- **Actionable upstream error text** — network failures toward HA (`UPSTREAM_HTTP_ERROR`) now include a remediation hint instead of only the raw fetch error.

## [Relay 0.2.5] - 2026-07-07

### Fixed
- **Large WS command results no longer drop the connection** — the Node global WebSocket (undici) negotiates permessage-deflate and enforces a max decompressed message size; big responses such as `config/entity_registry/list` on instances with thousands of entities exceeded it and the connection died with an opaque `connection lost`. The relay now connects with the `ws` client (compression disabled, explicit 256 MiB payload ceiling) via a custom authenticated socket.

## [Relay 0.2.4] - 2026-07-07

### Fixed
- **Upstream WS error transparency** — structured Home Assistant command errors (rejected with HA's raw `{code, message}` payload) are no longer collapsed into a generic `WS request failed`. They surface as `UPSTREAM_WS_COMMAND_ERROR` with HA's own error code and text, and no longer tear down the healthy shared WebSocket connection. Numeric transport rejections from the WS library now map to readable messages.

## [Relay 0.2.3] - 2026-06-21

### Changed
- **Generic WS event collection** — event-response WS commands are now collected through an explicit bounded `collect_events` envelope. Skills choose the WS message and stop condition; the Relay only forwards and enforces transport limits.

## [Relay 0.2.2] - 2026-06-21

### Added
- **Finite WS event collection** — the relay now collects `system_health/info` event responses until `finish` and returns them as `data.events`, so Home Status can include real System Health details instead of an empty ack.

## [Relay 0.2.1] - 2026-06-15

### Changed
- **WS proxy hardening** — the relay now rejects subscription and live-update WS commands (`subscribe_*`, `render_template`) at the boundary with a 400. They resolve only on their initial ack and then emit events the relay cannot deliver, forcing the client to auto-unsubscribe — useless over the relay's request/response model, so blocking them avoids needless upstream subscription churn.

## [Relay 0.2.0] - 2026-03-07

### Changed
- **Independent version lines** — Relay (`config.yaml`) and Skills (`version.json`) are now versioned separately; skill-only updates no longer trigger unnecessary HA App rebuilds
- **Bump script** — No longer touches `config.yaml`; only bumps skill version files

## [0.1.4] - 2026-03-07

### Added
- **Helper CRUD skill** — New `ha-nova:helper` for 9 storage-based helper types (input_boolean, input_number, input_text, input_select, input_datetime, input_button, counter, timer, schedule) via WebSocket commands
- **Helper payload schemas** — `skills/ha-nova/helper-schemas.md` with required/optional fields, types, constraints per helper type
- **H-01..H-08 review checks** — Helper-specific best-practice checks (min/max, restart guards, orphaned helpers, naming consistency)
- **Helper service patterns** — Service call reference for all 9 helper types in service-call skill
- **Multi-arch HA App builds** — `build.yaml` with correct base images for amd64 + aarch64 (Raspberry Pi)
- **Skill architecture docs** — Agent vs inline decision rule, skill section template, new-skill checklist, post-write review standard

### Changed
- **Review agent (SSOT)** — References `review/SKILL.md` instead of duplicating checks; eliminates drift risk
- **Gemini skill discovery** — Dynamic `skills/*/SKILL.md` glob replaces hardcoded skill list in installer
- **Bump script** — Now updates `config.yaml` version (HA Supervisor update detection); portable sed
- **Version sync** — All 5 version-bearing files updated together (version.json, package.json, plugin.json, marketplace.json, config.yaml)
- **Write skill** — Mandatory post-write review with H-check awareness for helper references
- **Inverse scope notes** — Read and write skills explicitly note helper exclusion with redirect

### Fixed
- **HA App version stuck at 0.1.0** — config.yaml now included in bump script
- **CI docs fact-check** — Updated skill directory count from 7 to 8
- **Portability** — `sed -i ''` replaced with temp-file approach (GNU/Linux compat)

## [0.1.3] - 2026-03-05

### Added
- **curl|bash installer** — `curl -fsSL .../install.sh | bash` one-liner setup
- **Non-interactive setup** — `--host` and `--token` CLI flags
- **`ha-nova update`** — Subcommand for git-based updates
- **App documentation** — `DOCS.md` for HA App UI Documentation tab
- **App icons & logos** — PNG assets (icon, logo, @2x variants)
- **Translations** — `translations/en.yaml` with Config UI labels
- **Social preview** — Redesigned horizontal hero layout
- **49 new tests** — 141→190 (fixture-based, 11 onboarding scenarios)

### Changed
- **Deploy script** — Always clean deploy, options save/restore on reinstall, translations sync
- **Config parsing** — Secure key-value parsing instead of `source` (security)

### Fixed
- **Session-start hook** — `\b`/`\f` JSON escaping
- **Deploy: Options** — Base64 encoding for safe option transfer via SSH
- **Deploy: Translations** — Removed duplicate config.yaml in app/ (root cause)
- **CLI: `ha-nova update`** — Path calculation corrected (3 instead of 2 levels)

## [0.1.0] - 2026-03-04

First public release.

### Added
- **Relay proxy** — WebSocket + REST proxy as HA App (~2K LOC, zero business logic)
- **6 LLM skills** — ha-nova (router), write, read, entity-discovery, service-call, onboarding
- **3-phase safe write flow** — Resolve (read-only) → Preview + Confirm → Apply + Verify
- **Trace debugging** — `trace/list` and `trace/get` for automation and script diagnostics
- **Service calls** — Direct device control with state verification
- **Entity discovery** — Search by name, domain, room, or area (with device-area fallback)
- **Setup wizard** — `npx ha-nova setup` with smart resume, prerequisites check, skill installation
- **Diagnostics** — `npx ha-nova doctor` for connectivity and auth troubleshooting
- **Payload schemas** — Reference examples for automation and script construction
- **Best-practice gate** — Blocks complex writes when HA best-practice snapshot is stale
- **Tokenized delete confirmation** — Destructive operations require `confirm:tok-...` tokens
- **macOS Keychain auth** — Tokens stored securely, never exposed in prompts
- **139 tests** — Contract tests, security tests, onboarding tests, E2E harness
- **CI pipeline** — TypeScript typecheck, Vitest, CodeQL, dependency review
- **Claude Code, Codex CLI, OpenCode, and Google Antigravity CLI** support via managed skill installation
