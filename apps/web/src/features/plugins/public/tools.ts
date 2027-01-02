import type { ToolID } from "@flame/runtime-client/wire";
import { useInstalledPlugins } from "@/features/plugins/application/installedPluginsContext";
import { labelIn } from "@/features/plugins/ui/pluginPresentation";
import { useLocale } from "@/lib/i18n/index";

/** Names the plugin or the MCP server that a tool comes from. Flame's own tools come from neither. */
export function useToolSource(): (tool: ToolID) => string | undefined {
  const locale = useLocale();
  const installations = useInstalledPlugins().useSettlement()?.installations;
  return (tool) => {
    if (tool.origin === "mcp") return tool.server;
    if (tool.origin === "builtin") return undefined;
    const plugin = installations?.find(({ id }) => id === tool.installationId);
    return plugin && labelIn(locale, plugin.selected).name;
  };
}
