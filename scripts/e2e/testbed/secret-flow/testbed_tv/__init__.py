"""A TV for the HA NOVA test bed (agent-secret-flow.mjs, #1390): its
reconfigure dialog has an API key field that shows only for the cloud
choice. sensor.testbed_tv_auth shows the stored choice and whether a key is
stored, never the key."""

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant

DOMAIN = "testbed_tv"


async def async_setup_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    hass.states.async_set(
        "sensor.testbed_tv_auth",
        entry.data.get("auth_method", "unknown"),
        {"key_stored": bool(entry.data.get("api_key"))},
    )
    return True


async def async_unload_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    return True
