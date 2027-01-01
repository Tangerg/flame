# Model settings

`flame.model-settings` provides the shared **Model providers** settings pane.
The terminal has its own provider controls. It reads selected adapters through the
Runtime Protocol and has no native backend or private credential store.

Enable this package with [Providers](../providers/README.md),
[Coding Plan](../coding-plan/README.md), or both. Only selected providers are
listed. An endpoint is shown when it can be changed. Interactive-only providers
stand in a group of their own and are excluded from utility model choices.
ChatGPT takes an account in place of a key, so **Sign in** and **Manage account**
in its row open **Settings → ChatGPT** of Coding Plan.

When upgrading an existing installation, replace the old Providers release
that published the settings pane and enable Model settings. Keep one enabled
pane with the `model-providers` intent.
