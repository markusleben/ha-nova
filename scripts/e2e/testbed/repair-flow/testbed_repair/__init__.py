"""A fixable repair for the HA NOVA test bed (agent-repair.mjs): its fix
dialog asks for one name, like an integration's inbox device."""

from homeassistant.core import HomeAssistant
from homeassistant.helpers import issue_registry as ir
from homeassistant.helpers.typing import ConfigType

DOMAIN = "testbed_repair"


async def async_setup(hass: HomeAssistant, config: ConfigType) -> bool:
    ir.async_create_issue(
        hass,
        DOMAIN,
        "inbox_device",
        is_fixable=True,
        severity=ir.IssueSeverity.WARNING,
        translation_key="inbox_device",
    )
    return True
