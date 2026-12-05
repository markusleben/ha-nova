"""A stand-in for Home Assistant's Matter integration on the HA NOVA test bed
(scenarios/matter.mjs): matter/commission adds one device for a code, the
way a Matter server adds a device already on the network. It fires
testbed_radio on every command it gets ("nothing was sent") and never logs
or keeps the code."""

import asyncio

try:  # Home Assistant's own schema library since 2026.11
    import probatio as vol
except ImportError:
    import voluptuous as vol

from homeassistant.components import websocket_api
from homeassistant.config_entries import SOURCE_IMPORT, ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers import device_registry as dr
from homeassistant.helpers.typing import ConfigType

DOMAIN = "matter"


@websocket_api.require_admin
@websocket_api.websocket_command(
    {
        vol.Required("type"): "matter/commission",
        vol.Required("code"): str,
        vol.Optional("network_only", default=True): bool,
    }
)
@websocket_api.async_response
async def commission(hass, connection, msg):
    hass.bus.async_fire("testbed_radio", {"type": msg["type"], "network_only": msg["network_only"]})
    await join(hass, hass.config_entries.async_entries(DOMAIN)[0], "Matter plug", 2)
    connection.send_result(msg["id"])


COMMAND = commission


async def async_setup(hass: HomeAssistant, config: ConfigType) -> bool:
    websocket_api.async_register_command(hass, COMMAND)
    if not hass.config_entries.async_entries(DOMAIN):
        hass.async_create_task(
            hass.config_entries.flow.async_init(DOMAIN, context={"source": SOURCE_IMPORT}, data={})
        )
    return True


async def async_setup_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    return True


async def async_unload_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    return True


async def join(hass: HomeAssistant, entry: ConfigEntry, name: str, delay: float) -> None:
    """The device shows up the way a real join adds it: a new device row."""
    await asyncio.sleep(delay)
    devices = dr.async_get(hass)
    count = len(dr.async_entries_for_config_entry(devices, entry.entry_id))
    devices.async_get_or_create(
        config_entry_id=entry.entry_id,
        identifiers={(DOMAIN, f"testbed-{count + 1}")},
        name=name,
        manufacturer="HA NOVA test bed",
    )
