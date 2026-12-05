"""A stand-in for Home Assistant's Z-Wave JS integration on the HA NOVA test
bed (scenarios/zwave.mjs): zwave_js/provision_smart_start_node takes the
provisioning information HA NOVA reads from a SmartStart QR code, and the
device joins a moment later, as if it had been powered on near the hub. It
fires testbed_radio on every command it gets and never logs or keeps the
DSK."""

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

DOMAIN = "zwave_js"


@websocket_api.require_admin
@websocket_api.websocket_command(
    {
        vol.Required("type"): "zwave_js/provision_smart_start_node",
        vol.Required("entry_id"): str,
        vol.Required("qr_provisioning_information"): dict,
    }
)
@websocket_api.async_response
async def provision(hass, connection, msg):
    info = msg["qr_provisioning_information"]
    hass.bus.async_fire("testbed_radio", {"type": msg["type"], "version": info.get("version")})
    entry = hass.config_entries.async_get_entry(msg["entry_id"])
    if entry is None or entry.domain != DOMAIN:
        connection.send_error(msg["id"], "not_found", "Config entry not found")
        return
    if not smart_start(info):
        connection.send_error(msg["id"], "invalid_format", "not SmartStart provisioning information")
        return
    hass.async_create_task(join(hass, entry, "Z-Wave sensor", 3))
    connection.send_result(msg["id"])


COMMAND = provision

# What Home Assistant's QR_PROVISIONING_INFORMATION_SCHEMA requires
# (homeassistant/components/zwave_js/api.py), checked by hand so the bed
# needs no zwave-js-server library.
NUMBERS = ("genericDeviceClass", "specificDeviceClass", "installerIconType", "manufacturerId", "productType", "productId")


def smart_start(info: dict) -> bool:
    classes = info.get("securityClasses")
    return (
        info.get("version") == 1
        and isinstance(info.get("dsk"), str)
        and isinstance(info.get("applicationVersion"), str)
        and isinstance(classes, list)
        and all(c in (0, 1, 2, 7) for c in classes)
        and all(isinstance(info.get(key), int) and not isinstance(info.get(key), bool) for key in NUMBERS)
    )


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
