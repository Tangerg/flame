# Brand identity

Use the [settings panel](component/component.tsx) to copy the brand color or
save the original PNGs from [`@flame/brand-assets`](../../assets/brand/README.md).
The host's `saveFile` handles the destination and cancellation. A failed save
shows the host error. Changing language never repeats a copy or save.

Disabling the panel leaves the application icon and conversation companion
in place. After changing shared artwork, [rebuild and select the release](../README.md#shared-page-resources)
to update the embedded copies.
