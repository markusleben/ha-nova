import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

describe("release notes contract", () => {
  const goreleaser = readFileSync(".goreleaser.yml", "utf8");
  const readme = readFileSync("README.md", "utf8");
  const privacy = readFileSync("PRIVACY.md", "utf8");
  const safety = readFileSync("docs/reference/safety.md", "utf8");
  const clientIntegration = readFileSync("docs/reference/client-integration.md", "utf8");
  const updateGuide = readFileSync("docs/reference/update-guide.md", "utf8");
  const stableNotes = goreleaser
    .split("{{ else }}", 2)[1]
    ?.split("Stable install commands are release-pinned", 1)[0];

  it("keeps release notes aligned to the single supported Windows install path", () => {
    expect(goreleaser).toContain(
      "Stable install commands are release-pinned for this tag.",
    );
    expect(goreleaser).toContain(
      "https://raw.githubusercontent.com/markusleben/ha-nova/{{ .Tag }}/install.sh",
    );
    expect(goreleaser).toContain("HA_NOVA_VERSION={{ .Tag }}");
    expect(goreleaser).toContain(
      "https://raw.githubusercontent.com/markusleben/ha-nova/{{ .Tag }}/install.ps1",
    );
    expect(goreleaser).toContain(
      "Windows uses a single supported install path: `install.ps1`.",
    );
    expect(goreleaser).not.toContain(
      "raw.githubusercontent.com/markusleben/ha-nova/main/install.sh",
    );
    expect(goreleaser).not.toContain(
      "raw.githubusercontent.com/markusleben/ha-nova/main/install.ps1",
    );
    expect(goreleaser).not.toContain(
      "$ProgressPreference = 'SilentlyContinue'",
    );
    expect(goreleaser).not.toContain("winget");
  });

  it("keeps v0.42.0 release-facing wording aligned to the shipped stack", () => {
    const relayVersion = /^version:\s*"([^"]+)"\s*$/m.exec(readFileSync("nova/config.yaml", "utf8"))?.[1] ?? "";
    // Any App version the notes name is the App in nova/config.yaml: the App promote PR's `npm run bump -- --relay` sets both.
    const notedApps = [...(stableNotes ?? "").matchAll(/NOVA (?:Relay |App to )(\d+\.\d+\.\d+)/g)];
    expect(notedApps.length, "notes name the App version chat apps need").toBeGreaterThan(0);
    for (const [, noted] of notedApps) {
      expect(noted, "notes name the shipped NOVA Relay version").toBe(relayVersion);
    }
    // The App's safety check runs the bundled CLI (the Zigbee close tier, #1361), so the App update leads.
    expect(stableNotes).toMatch(/^\*\*Update the NOVA App to \d+\.\d+\.\d+\.\*\* Much of this release runs in the App, so update it and HA NOVA on every computer together\./);
    expect(stableNotes).toContain("Settings > Apps > NOVA Relay > Update");
    expect(stableNotes).toContain("Then run `ha-nova update` on each computer.");
    // 0.42 adds the ha_status tool, so the tools version changes and ChatGPT shows its one-time Refresh hint (#1368).
    expect(stableNotes).toContain("**Using HA NOVA in ChatGPT? Refresh it once after the App update.**");
    // The update notice's headline is the first New Features bullet, so it names what is new in this release.
    expect(stableNotes).toMatch(/## New Features\s+- \*\*Live cards in Claude: watch a phone confirmation finish and confirm previews with one button\.\*\* A card under the answer shows the preview/);
    // A 0.31 Mac that skipped 0.32 still re-pairs once. From 0.38 the warning is the first What To Watch bullet only (its CLI's JSON action item); the old text headline and the 0.31 agent that repeats it no longer warn before updating, so the first command after the update names the step (0.32 spec §5.1, superseded); cli/release_digest_mac_repair_test.go proves it.
    expect(stableNotes).toMatch(/## What To Watch\s+- \*\*Updating a Mac from 0\.31\? HA NOVA asks you to pair it again once\.\*\*/);
    expect(stableNotes).not.toMatch(/## New Features[\s\S]*Updating a Mac from 0\.31[\s\S]*## What To Watch/);
    // 0.42: cards in Claude (#1369, #1370); the button is only for previews approved in the chat, never for a phone or code ask. Phase 0 saw cards on claude.ai, a phone wait followed in the Claude app, and none in the desktop app's chat (#1380).
    expect(stableNotes).toContain("**The card's checks and its button run without another question.**");
    expect(stableNotes).toContain("**Cards show on claude.ai and in the Claude phone app.** The chat in the Claude desktop app shows the same answers as text.");
    expect(stableNotes).toContain("**Claude may ask once before HA NOVA checks a change.**");
    // 0.42: an older App serves no card and refuses the unknown ha_status; a plan applies at most once (docs/work/mcp-apps.md).
    expect(stableNotes).toContain("**Going back to NOVA App 0.13.40 turns the cards off.**");
    // The 0.31 Mac bullet stays first; the cards bullets follow it.
    expect(stableNotes).toMatch(/## What To Watch\s+- \*\*Updating a Mac from 0\.31\?[^\n]*\n\s+- \*\*Cards show on claude\.ai/);
    // Earlier releases' standing trade-offs live in the update guide, not the notes, and the notes link it.
    expect(stableNotes).toContain("docs/reference/update-guide.md#updating-from-an-older-version");
    expect(updateGuide).toContain("## Updating From an Older Version");
    for (const carryover of ["RELAY_AUTH_TOKEN", "Always Allow", "0.13.34", "logbook", "A key kept in a file"]) {
      expect(stableNotes).not.toContain(carryover);
      expect(updateGuide).toContain(carryover);
    }
    // Chat apps are named as such; the MCP adapter itself stays unadvertised.
    expect(stableNotes).not.toMatch(/mcp/i);
  });

  it("keeps the README aligned to the shipped stack", () => {
    expect(readme).not.toContain("run `ha-nova setup` after the install");
    expect(readme).toContain('**Run setup again any time.** "Your setup" then shows what is done');
    expect(readme).toContain("clear everyday actions run right away, like \"turn off the kitchen light\", switching a room's lights");
    expect(readme).toContain("Up to 20 automation and script changes and deletes can share one confirmation");
    // The safety check (0.30): the phone or the NOVA page approves; from 0.32 the owner's own computer confirms in its window, and every other window only waits.
    expect(readme).toContain("**In the window on your own computer**, click Confirm (OK on Windows) or Cancel. Your phone then asks only when nobody confirms at the computer.");
    expect(readme).toContain("On any other computer, the window only waits: it says where to confirm, opens this request on the NOVA page, or cancels.");
    expect(readme).toContain("On Windows and Linux, any program running as you can also read HA NOVA's key and confirm without a click.");
    expect(readme).not.toContain("**The window on your computer only waits.**");
    expect(readme).not.toContain("Is this your own computer?");
    expect(readme).toContain('Under "Waiting for your OK", choose "Confirm or decline", then Approve or Cancel.');
    // Every administrator uses the NOVA page (0.31, #1145): codes and approvals, not only the owner.
    expect(readme).toContain('a Home Assistant administrator clicks **"Connect a device"**');
    expect(readme).not.toContain("Requests waiting for your OK");
    expect(readme).not.toContain("Answered on the phone, the phone shows the result");
    expect(readme).toContain("the owner picks who else may use them, at Ask only, Use the home, or Manage everything");
    expect(readme).not.toContain("Only the Home Assistant owner can turn chat apps on and use them.");
    // The old shared access ended with 0.30 (#905): the re-pair step, no "Revoke legacy access" left.
    expect(readme).toContain("The NOVA App no longer accepts the old shared key: a computer that still uses it says \"Pair this computer again\", so run `ha-nova setup` once on it (a `--service` install: `ha-nova pair --credential-store=file`).");
    expect(readme).not.toContain("Revoke legacy access");
    for (const doc of [readme, readFileSync("nova/DOCS.md", "utf8")]) {
      expect(doc).not.toContain("last release that accepts");
    }
    expect(readme).toContain("In the chat, the AI sees the code too and HA NOVA can't tell who typed it");
    expect(readme).toContain("ha-nova setup confirm-window off");
    expect(readme).toContain("You OK them with one click in a window on your own computer, on the NOVA page in Home Assistant, or with a tap on your iPhone or Android phone.");
    // The Mac re-pair and Link sign-out (0.32 spec §5).
    expect(readme).toContain("Coming from 0.31 on macOS? HA NOVA asks you to pair this computer again once: run `ha-nova setup` when HA NOVA says so");
    expect(readme).toContain("You pair with a six-digit code:");
    // 0.36: a computer an administrator connected works only while they are one (MAR-170), the dead-reference sweep (#978), and the naming-scheme rename (#979).
    expect(readme).toContain("A computer connected with an administrator's code works only while that person is still an administrator.");
    expect(readme).toContain('*"Do my automations use anything that no longer exists?"*');
    expect(readme).toContain('*"Rename all bedroom lights to one naming scheme"*');
    // 0.39: Zigbee pairing from chat (#1349, #1351, #1352).
    expect(readme).toContain('*"Pair my new Zigbee bulb"* | With ZHA or Zigbee2MQTT');
    // 0.42: cards in Claude, and where they don't show (#1369, #1370, #1380).
    expect(readme).toContain("**Cards in Claude.** On claude.ai and in the Claude phone app");
    // 0.41: Matter by pairing code and Z-Wave by SmartStart (#1374, #1375).
    expect(readme).toContain('*"Add my Matter plug, here\'s its pairing code"* | Adds a Matter device that another app already controls');
    // 0.37: one confirmation for a whole repair or setup dialog (#1325).
    expect(readme).toContain("Deletes and sensitive changes take your own confirmation, once for a whole repair or setup dialog.");
    // 0.33: the chat code for a computer nobody sits at, the phone offer, and setup --server on the page.
    expect(readme).toContain("**On a computer nobody sits at**, with no phone, the Home Assistant owner can turn on a chat code for it on the NOVA page.");
    expect(readme).toContain("Your AI assistant sees that code too, and so does any program using this computer's key");
    expect(readme).toContain("in a terminal offer a phone until one is linked");
    expect(readme).toContain("`ha-nova setup --server <name>` sets it up again, on the setup page where a browser can open");
    // Chat apps: "Always allow" by phone; only setting up HA NOVA itself stays on a computer; Link sign-in (0.28).
    expect(readme).toContain('With a linked phone, set every tool to "Always allow"');
    expect(readme).toContain('No phone? Set every tool to "Always allow", except "Run a confirmed change"');
    expect(readme).toContain("Only setting up and updating HA NOVA (setup, pairing, updates) and InfluxDB history stay outside the chat. A setup or repair step that asks for a password, PIN, or key finishes in Home Assistant.");
    expect(readme).toContain("That only changes which login Link keeps on this computer: the owner still connects it once");
    expect(readme).not.toContain("Codex CLI");
    // claude.ai's connector list lives under Customize, not Settings.
    expect(readme).toContain("open Customize → Connectors → HA NOVA");
    expect(readme).not.toContain("Settings → Connectors");
    // ChatGPT on a phone can make changes but may stop some itself, such as deletes (#1362).
    expect(readme).toContain("ChatGPT (best on the web, on a computer; on a phone, ChatGPT may not allow some changes, such as deletes)");
    expect(readme).not.toContain("can only answer");
    expect(readme).toContain('No form in Claude? In Claude, open Customize → Connectors, click +, then Add custom connector, and paste the address. On a Claude Team or Enterprise plan, the owner of your Claude plan adds it once for everyone, with "Add for my organization".');
    expect(readme).toContain("https://hanova.app/demo/");
    // Only Pro was tested for changes in ChatGPT; Plus stays unnamed.
    expect(readme).toContain("ChatGPT needs a paid plan that lets you add your own plugins. We tested Pro. The free plan can't. On a phone, ChatGPT may not allow some changes, such as deletes.");
    expect(readme).not.toMatch(/\bPlus\b/);
    for (const doc of ["docs/reference/chat-apps.md", "docs/reference/hosted-demo.md"]) {
      expect(readFileSync(doc, "utf8")).not.toMatch(/\bPlus\b/);
    }
    expect(readme).toContain("34 task skills plus the HA NOVA context skill");
    expect(readme).not.toContain("ha-nova mcp");
    expect(readme).not.toContain("ha_apply");
    expect(readme).not.toContain("Local MCP clients");
    expect(clientIntegration).toContain("The local stdio MCP adapter is supported.");
    expect(clientIntegration).not.toContain("Experimental — not supported yet");
    expect(clientIntegration).toContain("**A phone is linked for this computer:**");
    expect(clientIntegration).toContain("**No linked phone, even with a confirmation window:**");
    expect(clientIntegration).toContain("A window can fail to open and fall back to a chat code the AI can see.");
    expect(clientIntegration).toContain("keep `ha_apply` (“Run a confirmed change”) on “Needs approval”");
    expect(readme).not.toContain("Every change is previewed and approved first");
    expect(readme).not.toContain("A reviewed batch delete takes one code");
    expect(readme).not.toMatch(/census/i);
    expect(readme).toContain(
      "Optional remote access with Home Assistant Link (Beta)",
    );
    expect(readme).toContain("#optional-remote-access-with-home-assistant-link-beta");
    // User copy says "Home Assistant Link"; the old name and Nabu Casa appear once, as the explanation.
    expect(readme).toContain("(formerly Home Assistant Cloud; Nabu Casa)");
    expect(readme.split("Home Assistant Cloud").length - 1).toBe(1);
    expect(readme).toContain("Local only");
    expect(readme).toContain("automatic remote fallback");
    expect(readme).toContain("HA NOVA runs no additional public tunnel");
    expect(readme).toContain("ha-nova cloud add");
    expect(readme).not.toContain("ha-nova cloud add --server default");
    expect(readme).toContain("finish over SSH with `ha-nova cloud add --remote-resume`");
    expect(readme).toContain("Headless, WSL");
    expect(readme).toContain(
      "OAuth authorization in this computer's native credential store",
    );
    expect(readme).toContain("Optional Link mode uses your own Home Assistant Link service");
    expect(readme.split("Nabu Casa").length - 1).toBe(1);
    expect(readme).not.toContain(
      "Your Home Assistant credentials never leave the server",
    );
    expect(privacy).toContain(
      "available\nonly in release-gated desktop Beta builds",
    );
    expect(safety).toContain(
      "Every publication carries signed bundle provenance and passes the three-OS",
    );
  });

  it("keeps every curated stable highlight below the 220-character digest cap", () => {
    expect(stableNotes).toBeTruthy();
    const bullets = stableNotes?.match(/^    - (.+)$/gm) ?? [];
    expect(bullets.length).toBeGreaterThan(0);
    for (const bullet of bullets) {
      expect([...bullet.slice(6)].length).toBeLessThanOrEqual(220);
    }
  });
});
