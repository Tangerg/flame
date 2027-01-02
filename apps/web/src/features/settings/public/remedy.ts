import type { NoticeCommand } from "@flame/ui";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useOptionalWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { settingsPaneForIntent } from "./intent";
import { PLUGINS_PANE } from "./paneIDs";

function remedyFor(code: string | undefined) {
  switch (code) {
    case "invalid_credentials":
      return {
        label: "settings.remedy.key",
        pane: () => settingsPaneForIntent("model-providers"),
      } as const;
    case "plugin_unavailable":
      return { label: "settings.remedy.plugins", pane: () => PLUGINS_PANE } as const;
    default:
      return undefined;
  }
}

/** Knows the way to the settings where a failure is put right, if it can be there. */
export function useSettingsRemedy(): (code: string | undefined) => NoticeCommand | undefined {
  const t = useT();
  const workspace = useOptionalWorkspace();
  return (code) => {
    const remedy = remedyFor(code);
    if (!workspace || !remedy) return;
    return {
      label: t(remedy.label),
      onClick: ({ currentTarget }) =>
        openWorkspaceSettingsPane(workspace, remedy.pane(), currentTarget),
    };
  };
}
