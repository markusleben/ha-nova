"""Add: no form (the lane adds it with a stored key). Reconfigure: a menu,
then reconfigure_auth: a choice, and an API key that shows only for the
cloud choice (a visible condition, HA 2026.11+), as SamsungTV Smart's."""

import voluptuous as vol

from homeassistant import data_entry_flow
from homeassistant.config_entries import ConfigFlow
from homeassistant.helpers.selector import (
    SelectSelector,
    SelectSelectorConfig,
    TextSelector,
    TextSelectorConfig,
    TextSelectorType,
)

from . import DOMAIN


class TestbedTvFlow(ConfigFlow, domain=DOMAIN):
    VERSION = 1

    async def async_step_user(self, user_input=None):
        await self.async_set_unique_id("testbed_tv")
        self._abort_if_unique_id_configured()
        return self.async_create_entry(
            title="Testbed TV",
            data={"host": "192.0.2.10", "auth_method": "cloud", "api_key": "testbed-cloud-key-1390"},
        )

    async def async_step_reconfigure(self, user_input=None):
        return self.async_show_menu(step_id="reconfigure", menu_options=["reconfigure_auth"])

    async def async_step_reconfigure_auth(self, user_input=None):
        entry = self._get_reconfigure_entry()
        if user_input is not None:
            data = {**entry.data, "auth_method": user_input["auth_method"]}
            data.pop("api_key", None)
            if user_input.get("api_key"):
                data["api_key"] = user_input["api_key"]
            return self.async_update_reload_and_abort(entry, data=data)
        return self.async_show_form(
            step_id="reconfigure_auth",
            data_schema=vol.Schema(
                {
                    vol.Required("auth_method", default=entry.data.get("auth_method", "cloud")): SelectSelector(
                        SelectSelectorConfig(options=["none", "cloud"], translation_key="auth_method")
                    ),
                    data_entry_flow.Required(
                        "api_key",
                        description={"suggested_value": entry.data.get("api_key")},
                        visible={"field": "auth_method", "value": "cloud"},
                    ): TextSelector(TextSelectorConfig(type=TextSelectorType.PASSWORD)),
                }
            ),
        )
