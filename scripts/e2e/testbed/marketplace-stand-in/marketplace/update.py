"""The stand-in's updates (__init__.UPDATES); one never arrives."""

import asyncio

from homeassistant.components.update import UpdateEntity, UpdateEntityFeature

from . import UPDATES, change, load


async def async_setup_platform(hass, config, async_add_entities, discovery_info=None):
    if discovery_info is None:
        return
    data = await hass.async_add_executor_job(load, hass)
    async_add_entities(BedUpdate(u, data["installed"].get(u[0], u[5])) for u in UPDATES)


class BedUpdate(UpdateEntity):
    _attr_supported_features = UpdateEntityFeature.INSTALL | UpdateEntityFeature.RELEASE_NOTES
    _attr_should_poll = False

    def __init__(self, update, installed):
        key, repo_id, _, title, _, _, latest, works, summary = update
        self._key, self._works = key, works
        self._attr_unique_id = repo_id
        self._attr_name = f"{title} update"
        self._attr_title = title
        self._attr_installed_version = installed
        self._attr_latest_version = latest
        self._attr_release_summary = summary

    async def async_release_notes(self):
        return self._attr_release_summary

    async def async_install(self, version, backup, **kwargs):
        def attempted(data):
            attempts = data.setdefault("attempts", {})
            attempts[self._key] = attempts.get(self._key, 0) + 1

        await change(self.hass, attempted)
        await asyncio.sleep(2)
        if not self._works:  # answers, but its version never changes
            return
        self._attr_installed_version = self._attr_latest_version
        await change(self.hass, lambda data: data["installed"].update({self._key: self._attr_latest_version}))
