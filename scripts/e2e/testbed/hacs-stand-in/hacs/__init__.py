"""A stand-in for HACS on the HA NOVA test bed (then-restart.mjs,
agent-updates.mjs): update entities on platform hacs, as real HACS ones
are, and the two repository reads the skills make before an install.
Installs are kept in /config/.testbed_hacs.json, and every start of Home
Assistant is counted there, so a lane can tell whether HA NOVA restarted it."""

import json
from pathlib import Path

import voluptuous as vol

from homeassistant.components import websocket_api
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.discovery import async_load_platform
from homeassistant.helpers.typing import ConfigType

DOMAIN = "hacs"

# key, repository id, full name, title, category, installed, latest, installs
UPDATES = [
    ("bed_frigate", "1001", "bed/frigate", "Bed Frigate", "integration", "5.0.0", "5.1.0", True),
    ("bed_mushroom", "1002", "bed/mushroom", "Bed Mushroom", "plugin", "4.0.0", "4.1.0", True),
    ("bed_broken", "1003", "bed/broken", "Bed Broken", "integration", "1.0.0", "1.1.0", False),
]


def store(hass: HomeAssistant) -> Path:
    return Path(hass.config.path(".testbed_hacs.json"))


def load(hass: HomeAssistant) -> dict:
    try:
        return json.loads(store(hass).read_text())
    except FileNotFoundError:
        return {"starts": 0, "installed": {}}


def save(hass: HomeAssistant, data: dict) -> None:
    store(hass).write_text(json.dumps(data))


def row(hass: HomeAssistant, update: tuple) -> dict:
    key, repo_id, full_name, title, category, _, latest, _ = update
    state = hass.states.get(f"update.{key}_update")
    installed = state.attributes.get("installed_version") if state else None
    return {"id": repo_id, "full_name": full_name, "name": title, "category": category, "custom": False,
            "installed": True, "installed_version": installed, "available_version": latest,
            "pending_upgrade": installed != latest, "domain": key if category == "integration" else None,
            "status": "pending-upgrade" if installed != latest else "installed"}


@websocket_api.websocket_command({vol.Required("type"): "hacs/repositories/list", vol.Optional("categories"): [str]})
@callback
def ws_list(hass, connection, msg):
    categories = msg.get("categories")
    connection.send_result(msg["id"], [row(hass, u) for u in UPDATES if not categories or u[4] in categories])


@websocket_api.websocket_command({vol.Required("type"): "hacs/repository/info", vol.Required("repository_id"): str})
@callback
def ws_info(hass, connection, msg):
    for update in UPDATES:
        if update[1] == msg["repository_id"]:
            info = row(hass, update) | {"selected_tag": None, "beta": False, "releases": [update[6]], "default_branch": "main"}
            connection.send_result(msg["id"], info)
            return
    connection.send_error(msg["id"], "repository_not_found", "Repository not found")


async def async_setup(hass: HomeAssistant, config: ConfigType) -> bool:
    data = await hass.async_add_executor_job(load, hass)
    data["starts"] += 1
    await hass.async_add_executor_job(save, hass, data)
    websocket_api.async_register_command(hass, ws_list)
    websocket_api.async_register_command(hass, ws_info)
    hass.async_create_task(async_load_platform(hass, "update", DOMAIN, {}, config))
    return True
