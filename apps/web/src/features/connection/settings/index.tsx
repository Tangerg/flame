import { deferred } from "@/ui/deferred";
import { definePlugin } from "@/extensions/definePlugin";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
import { CONNECTION_PANE } from "@/features/settings/public/paneIDs";
import { CONNECTION_FIELDS } from "@/features/settings/public/fieldFocus";
const ConnectionPane = deferred(() =>
  import(/* @flame-lazy:settings */ "@/features/connection/settings/ui/ConnectionPane").then(
    (m) => m.ConnectionPane,
  ),
);

const MODES = ["settings.connection.direct", "settings.connection.registerRemote"] as const;

export default definePlugin({
  name: "flame.builtin.connection-settings",
  setup(ctx) {
    ctx.contributions.add(SETTINGS_PANE, {
      id: CONNECTION_PANE,
      intent: "connection",
      label: "settings.pane.connection",
      keywords: ["settings.connection.title"],
      searchFields: Object.values(CONNECTION_FIELDS).map((key) =>
        key === CONNECTION_FIELDS.mode ? { key, keywords: MODES } : key,
      ),
      icon: "network",
      group: "general",
      order: 4,
      component: ConnectionPane,
    });
  },
});
