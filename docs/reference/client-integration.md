# Client Integration

HA NOVA clients are registered in `clients/registry.json`.

The registry is metadata and capability truth. Install behavior still lives in explicit client adapter code; do not add a registry-only client and expect setup/install to work without adapter coverage.

## Minimal Client

```json
{
  "id": "future",
  "label": "Future Client",
  "adapter_kind": "skill_tree",
  "supported_os": ["macos", "linux"]
}
```

## Service Credentials

Some clients can run from a service, gateway, SSH, or headless session where the desktop keyring is not unlocked. Those clients can opt in to a setup prompt:

```json
{
  "id": "hermes",
  "label": "Hermes Agent",
  "adapter_kind": "skill_tree",
  "supported_os": ["macos", "linux"],
  "setup": {
    "service_credentials": {
      "recommended_when": ["headless", "locked_keyring", "systemd_user_service"],
      "label": "Service / gateway mode",
      "help": "Use this when the client runs without an unlocked desktop keyring."
    }
  }
}
```

This enables `ha-nova setup --service <client>` and lets interactive setup offer a service token file when the selected client declares the capability. The setup flow must stay generic: do not hardcode a Hermes-only branch for this prompt.

The service token file stores only the Relay Auth Token. It never stores upstream Home Assistant credentials: the App keeps `SUPERVISOR_TOKEN` process-local and standalone relays keep `HA_LLAT` server-side.

The paired **device credential** has its own file-backend equivalent: `setup --service` forces it, and `ha-nova pair --credential-store=file` opts in without a full setup. Both route the device credential to a private 0600 file under `~/.config/ha-nova/secrets/` — the explicit answer for machines whose desktop keyring exists but is never unlocked (headless VMs, autologin boxes, systemd user services). A present-but-locked keyring without one of these opt-ins stays a hard error by design; the storage never downgrades silently. Where no desktop session here can unlock it (or a named server profile can't reach the keyring), setup and `ha-nova pair` in a terminal ask for that opt-in in the same run (Enter is no) and say what the file means: any program running as your user can read it, and this computer never confirms in its window (0.33; `cli/device_file_key_offer.go`). A Mac's Keychain key is never copied into the file.

## OS Overrides

Use `per_os` when a setup capability differs by platform:

```json
{
  "per_os": {
    "windows": {
      "setup": {
        "service_credentials": {
          "disabled": true
        }
      }
    }
  }
}
```

Keep registry metadata declarative. Do not add cleanup globs, shell hooks, or dynamic scripts to client entries.

## MCP clients (`ha-nova mcp`)

The local stdio MCP adapter is supported. It shares the tools, skills, and safety checks used by the shipped chat bridge. Any app on this computer that can start an MCP server can use HA NOVA; setup's “Other AI apps” row provides the configuration to copy. HA NOVA does not edit those apps' settings for you.

`ha-nova mcp` is a local stdio MCP server that reuses this computer's pairing — run `ha-nova setup` first; the server never asks for credentials and never opens a keyring prompt. Add it to the client's MCP configuration (Claude Desktop: `claude_desktop_config.json`; other clients use the same `command`/`args` shape):

```json
{
  "mcpServers": {
    "ha-nova": {
      "command": "ha-nova",
      "args": ["mcp"]
    }
  }
}
```

With several servers, pin one: `"args": ["mcp", "--server", "<name>"]` (or set `HA_NOVA_SERVER` in the entry's `env`).

GUI apps may not inherit your terminal's PATH. Use the absolute installed binary path in `command`: on macOS and Linux, normally `/Users/<you>/.local/bin/ha-nova` and `/home/<you>/.local/bin/ha-nova`; on Windows, normally `C:\\Users\\<you>\\AppData\\Local\\Programs\\ha-nova\\ha-nova.exe` in JSON. Setup detects the path, including custom Windows install roots. It uses the stable public entry point rather than resolving its symlink into a replaceable bundle; a portable install without that entry point uses its running executable. Keep `command` and `args` separate, without shell quotes around the path; JSON escapes Windows backslashes. Restart the AI app after saving its MCP settings.

The server offers eleven tools. `ha_skill` returns a skill's workflow — the same text skill-mode clients read, with the CLI commands mapped to the tools — and reads no Home Assistant data; the server's instructions tell the model to load the matching skill before it builds, changes, reviews, or diagnoses anything. Nine others run the same checks as the CLI verbs: `ha_find`, `ha_get` (an entity, one dashboard, or every dashboard's broken cards), `ha_history`, `ha_map` (exact home counts, where-used, and the insights with room suggestions and an automation template), `ha_trace`, and `ha_read` are read-only (`ha_read` reads what `ha-nova relay` reads, through the same guard: REST GETs except webhooks, backup downloads, Supervisor requests, media proxies, streams, and flow steps (config entry, options, subentry, and repair flows), plus `POST /api/template` and `/api/config/core/check_config`; WebSocket reads, also in a `collect_events` envelope; a camera image (JPEG, PNG, GIF, or WebP up to 5 MiB, as image content); `/config` files and config snapshots (list and read only); undo checkpoints and `diff` offline; with an optional `jq` filter, and results over 64 KiB refused. `blueprint/import`, `camera/stream`, and `media_source/resolve_media` are left to a plan the user sees); `ha_plan` previews changes (service calls; automation, script, and dashboard writes, deletes, and reverts; the room suggestions and automation templates of `ha_map` insights; kind raw: up to 20 requests to Home Assistant's own API that the skills make — registry, helper, scene, integration setup, file, and config snapshot writes — each through the same guard as `ha-nova relay` at planning and again right before `ha_apply` sends it; reads other than `blueprint/import`, `camera/stream`, `media_source/resolve_media`, and a flow step GET go to `ha_read`); `ha_call` controls devices (ordinary calls run immediately and are verified); `ha_apply` executes a confirmed plan; `ha_status` reads how a change `ha_apply` started stands (waiting for the phone, running, or its outcome) and never starts, repeats, or confirms anything. `ha_plan`, `ha_apply`, and `ha_status` results also carry `lang`, `goal`, and, once an attempt finished, `outcome` (`kind`, `title`, `line`) for a card next to the chat (`docs/work/mcp-apps.md`); a call plan that asks also carries `reason`, `button`, `rows`, and `ready` (true only for a call that asks for an OK in the chat, the one plan the card's button may apply). `ha_plan` and `ha_apply` link that card through `_meta.ui.resourceUri` (MCP Apps), a `ui://ha-nova/view-<hash>.html` resource of type `text/html;profile=mcp-app` that shows a plan with its rows and, when `ready`, one button that sends `ha_apply` for that plan, shows a code to type, follows a phone wait with `ha_status`, and shows the outcome where the host both draws the card and passes its tool calls on; elsewhere it shows the result once. A typed plan (locks, gates, garage doors, alarm disarm, deletes, new accounts, HACS downloads, dashboard resources, an energy save that empties a list or drops several of its entries) carries `"confirm": "code"`: that value names the tier, not a code to type (a bigger change the person approves in the chat carries `natural`). `plan.channel` names the route: `relay` when the NOVA App's safety check asks, else `window`, `phone`, `form`, or `chat`. The plan's `say` and `next_step` name where the person actually confirms (the window, the phone, the NOVA page, a form, or the chat), and the agent follows them. A form can require a code the agent never sees, and the agent never supplies one. Each skill is available as a prompt (`ha-nova`, `ha-nova-<skill>`) and the shared references as `ha-nova://skills/…` resources. The server speaks MCP `2026-07-28` (per-request metadata, `server/discover`) and the `initialize`-based revisions `2025-11-25`, `2025-06-18`, and `2024-11-05`.

### Tool approvals

The AI app's approval prompt is separate from HA NOVA's own confirmations. Use the same rule as [chat apps](chat-apps.md#stop-claude-from-asking-before-every-step):

- **A phone is linked for this computer:** you can set every HA NOVA tool to “Always allow”. HA NOVA still previews bigger changes; typed plans (unlocks, alarm disarm, deletes) are decided on that phone, or in the confirmation window when it opens too. No code is shown to the model.
- **A lost or replaced phone:** changing the link is confirmed on the linked phone. If that phone is gone, the Home Assistant owner removes this computer on the NOVA page; pair it again with a new code, then run `ha-nova setup confirm-phone "<new phone>"`. The new pairing holds no link in the NOVA App, so only the new phone is asked. On a paired computer that can't confirm in its window, setup and `ha-nova pair` offer a phone on every run until one is linked; without a terminal they print the `ha-nova setup confirm-phone` commands instead.
- **A computer nobody sits at, with no phone (0.33):** the Home Assistant owner can turn on the chat code for that computer on the NOVA page. Then `ha-nova apply` answers a risky step with a four-digit code from the NOVA App in its `say`; the person types it back in the chat, and the agent runs `ha-nova apply --confirm <code> --plan <id>` with exactly what they typed. The AI assistant sees that code too, and so does any program using this computer's key, so use a private chat only you can write in; a linked phone is safer and ends the code. Only the shell's `ha-nova apply` takes it: the stdio MCP server's `ha_apply` confirms on the phone or the NOVA page in 0.33, and a later step a running apply is held for asks there too.
- **No linked phone, even with a confirmation window:** allow the other tools, but keep `ha_apply` (“Run a confirmed change”) on “Needs approval”. A window can fail to open and fall back to a chat code the AI can see. Read the approval prompt before approving; do not Always allow `ha_apply` in this case. The chat-app phone is separate from this computer's phone.

Where neither phone nor window can ask, a client with confirmation forms (MCP elicitation, form mode) lets you type the four-digit one-time code from HA NOVA in a form; a code the model passes is ignored, and declining or closing the form sends nothing. If your app turns the form down without showing it, add `"--no-forms"` to `args`. The code then appears in the tool result, visible to the model, so keep that `ha_apply` approval prompt. Clients without forms use the same chat-code fallback. A plain-preview plan is still confirmed in the chat before `ha_apply`.

`ha_apply` sends a raw plan's items in order and stops at the first one that doesn't go through. A dashboard update names the `config_digest` it was built from (`ha_get` dashboard) as `base`: a dashboard changed since that read is not planned (drift), and the model reads it again.
