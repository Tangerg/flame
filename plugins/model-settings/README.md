# Model settings

`flame.model-settings` provides the shared **Model providers** settings pane.
The terminal has its own provider controls. It reads selected adapters through the
Runtime Protocol and has no native backend or private credential store.

Enable this package with [Providers](../providers/README.md),
[Coding Plan](../coding-plan/README.md), or both. Only selected providers are
listed. Fixed endpoints are read-only. Interactive-only providers are excluded
from utility model choices. For ChatGPT, sign in and manage sessions under
**Settings → ChatGPT** in Coding Plan. The provider row points to the account settings
without displaying a key editor.

When upgrading an existing installation, replace the old Providers release
that published the settings pane and enable Model settings. Keep one enabled
pane with the `model-providers` intent.
