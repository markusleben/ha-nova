from homeassistant import config_entries


class TestbedFlow(config_entries.ConfigFlow, domain="zwave_js"):
    VERSION = 1

    async def async_step_import(self, data):
        return self.async_create_entry(title="Z-Wave (test bed)", data={})
