"""The fix dialog: one form, set_name; the submit records the name."""

import voluptuous as vol

from homeassistant.components.repairs import RepairsFlow
from homeassistant.core import HomeAssistant


class InboxDeviceFlow(RepairsFlow):
    async def async_step_init(self, user_input=None):
        return await self.async_step_set_name()

    async def async_step_set_name(self, user_input=None):
        if user_input is not None:
            self.hass.states.async_set("sensor.testbed_inbox_device", user_input["device_name"])
            return self.async_create_entry(data={})
        return self.async_show_form(step_id="set_name", data_schema=vol.Schema({vol.Required("device_name"): str}))


async def async_create_fix_flow(hass: HomeAssistant, issue_id: str, data) -> RepairsFlow:
    return InboxDeviceFlow()
