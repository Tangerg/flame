import { deferred } from "@/ui/deferred";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { CONNECTION_PANE } from "@/features/settings/public/paneIDs";
import { CONNECTION_FIELDS } from "@/features/settings/public/fieldFocus";
const ConnectionPane = deferred(() =>
  import(/* @flame-lazy:settings */ "@/features/connection/settings/ui/ConnectionPane").then(
    (m) => m.ConnectionPane,
  ),
);

export default definePlugin({
  name: "flame.builtin.connection-settings",
  setup(ctx) {
    registerSettingsPane(ctx.contributions, {
      id: CONNECTION_PANE,
      label: "settings.pane.connection",
      keywords: ["settings.connection.title"],
      searchFields: Object.values(CONNECTION_FIELDS).map((key) =>
        key === CONNECTION_FIELDS.mode
          ? { key, keywords: ["settings.connection.direct", "settings.connection.registerRemote"] }
          : key,
      ),
      group: "general",
      order: 5,
      component: ConnectionPane,
    });
  },
});
