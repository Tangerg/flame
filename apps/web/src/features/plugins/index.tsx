import type { InstalledPluginsOwner } from "@/features/plugins/adapters/installedPlugins";
import { INSTALLED_PLUGIN_LOADER } from "@/features/plugins/adapters/packages";
import { deferred } from "@/ui/deferred";
import { RUNTIME_STREAM } from "@/features/connection/public/services";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { RealmReloadNotice } from "@/features/plugins/ui/RealmReloadNotice";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
import { REQUIRE_ISOLATION_FIELD } from "@/features/settings/public/fieldFocus";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
const PluginsPane = deferred(() =>
  import(/* @flame-lazy:settings */ "@/features/plugins/ui/PluginsPane").then((m) => m.PluginsPane),
);

export function createInstalledPluginLoader(installed: InstalledPluginsOwner) {
  return definePlugin({
    name: INSTALLED_PLUGIN_LOADER,
    requires: { runtime: RUNTIME_STREAM },
    setup(ctx) {
      contributeLayout(ctx.contributions, "composer.overlay.top", {
        id: "installed-plugins-reload",
        order: -20,
        component: () => <RealmReloadNotice owner={installed} />,
      });
      ctx.lifetime.defer(installed.dispose);
      installed.start(ctx, ctx.dependencies.runtime);
    },
  });
}

export const pluginManagementPane = definePlugin({
  name: "flame.builtin.plugins-pane",
  setup(ctx) {
    ctx.contributions.add(SETTINGS_PANE, {
      id: PLUGINS_PANE,
      label: "settings.pane.plugins",
      keywords: ["plugins.install", "plugins.updates", "plugins.roles"],
      searchFields: [REQUIRE_ISOLATION_FIELD],
      icon: "plug",
      group: "extensions",
      order: 0,
      component: PluginsPane,
    });
  },
});
