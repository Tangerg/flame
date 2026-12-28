# Brand identity

Use the [settings panel](component/component.tsx) to copy the brand color as
HEX or RGB. Open a picture and use Left and Right to look through all three.
The preview's download button and the PNG buttons on the page save the
original files from [`@flame/brand-assets`](../../assets/brand/README.md).
The host's `saveFile` handles the destination and cancellation. A failed save
names the picture, shows the host error and offers a retry. Changing
language never repeats a copy or save.

Disabling the panel leaves the application icon and conversation companion
in place. After changing shared artwork, [rebuild and select the release](../README.md#shared-page-resources)
to update the embedded copies.
