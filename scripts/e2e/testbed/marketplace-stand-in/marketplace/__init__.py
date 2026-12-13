"""A stand-in for Home Assistant's Marketplace on the HA NOVA test bed
(then-restart.mjs, agent-updates.mjs): a custom integration that overrides
the built-in one (HA 2026.11 removes a custom HACS on every start), with
update entities on platform marketplace, as real ones are, and the two reads
the skills make before an install. Installs are kept in
/config/.testbed_marketplace.json, and every start of Home Assistant is
counted there, so a lane can tell whether HA NOVA restarted it."""

import asyncio
import json
import os
from pathlib import Path

import voluptuous as vol

from homeassistant.components import websocket_api
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.discovery import async_load_platform
from homeassistant.helpers.typing import ConfigType

DOMAIN = "marketplace"
BREAKING = "## Breaking changes\nThe YAML options are gone: set the integration up again after updating."

# key, repository id, full name, title, category, installed, latest, installs, release summary
UPDATES = [
    ("bed_frigate", "1001", "bed/frigate", "Bed Frigate", "integration", "5.0.0", "5.1.0", True, "Faster event clips."),
    ("bed_mushroom", "1002", "bed/mushroom", "Bed Mushroom", "plugin", "4.0.0", "4.1.0", True, "New chip styles."),
    ("bed_broken", "1003", "bed/broken", "Bed Broken", "integration", "1.0.0", "1.1.0", False, BREAKING),
]


def store(hass: HomeAssistant) -> Path:
    return Path(hass.config.path(".testbed_marketplace.json"))


def load(hass: HomeAssistant) -> dict:
    try:
        return json.loads(store(hass).read_text())
    except FileNotFoundError:
        return {"starts": 0, "installed": {}}


def save(hass: HomeAssistant, data: dict) -> None:
    tmp = store(hass).with_suffix(".tmp")
    tmp.write_text(json.dumps(data))
    os.replace(tmp, store(hass))  # atomic: a reader never sees half a file


async def change(hass: HomeAssistant, edit) -> None:
    """Load, edit, and save the store under one lock: two installs at once never erase each other."""
    async with hass.data.setdefault(DOMAIN + "_lock", asyncio.Lock()):
        data = await hass.async_add_executor_job(load, hass)
        edit(data)
        await hass.async_add_executor_job(save, hass, data)


def row(hass: HomeAssistant, update: tuple) -> dict:
    key, repo_id, full_name, title, category, _, latest, _, _ = update
    state = hass.states.get(f"update.{key}_update")
    installed = state.attributes.get("installed_version") if state else None
    return {"id": repo_id, "full_name": full_name, "name": title, "category": category, "custom": False,
            "installed": True, "installed_version": installed, "available_version": latest,
            "pending_upgrade": installed != latest, "domain": key if category == "integration" else None,
            "status": "pending-upgrade" if installed != latest else "installed"}


@websocket_api.websocket_command({vol.Required("type"): "marketplace/info"})
@callback
def ws_info(hass, connection, msg):
    connection.send_result(msg["id"], {"categories": ["integration", "plugin", "theme", "template"], "disabled_reason": None,
                                       "github_connected": False, "has_pending_tasks": False, "lovelace_mode": "storage",
                                       "stage": "running", "startup": False, "version": "2026.11.3", "warning_accepted": True})


@websocket_api.websocket_command({vol.Required("type"): "marketplace/repositories/list", vol.Optional("categories"): [str]})
@callback
def ws_list(hass, connection, msg):
    categories = msg.get("categories")
    connection.send_result(msg["id"], [row(hass, u) for u in UPDATES if not categories or u[4] in categories])


async def async_setup(hass: HomeAssistant, config: ConfigType) -> bool:
    await change(hass, lambda data: data.update(starts=data["starts"] + 1))
    websocket_api.async_register_command(hass, ws_info)
    websocket_api.async_register_command(hass, ws_list)
    hass.async_create_task(async_load_platform(hass, "update", DOMAIN, {}, config))
    return True


async def async_setup_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    return True  # the built-in Marketplace's entry: async_setup did it all


async def async_unload_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    return True
