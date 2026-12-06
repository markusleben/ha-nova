from homeassistant import config_entries


class TestbedFlow(config_entries.ConfigFlow, domain="matter"):
    VERSION = 1

    async def async_step_import(self, data):
        return self.async_create_entry(title="Matter (test bed)", data={})
