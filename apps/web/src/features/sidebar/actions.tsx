import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { normalizeHotkey, formatForDisplay, formatHotkey, parseHotkey } from "@tanstack/hotkeys";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { AgentRow } from "@/ui/agent/index";
import { Kbd } from "@/ui/index";
import { HoverTrack, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useCommandCombo } from "@/features/command/public/shortcutOverrides";
import { useCommandMenuStore } from "@/features/command/menu/application/commandMenuState";
import { WORKBENCH_SEARCH_COMMAND } from "@/features/command/menu/public/commandMenu";
import { space } from "@flame/ui/tokens.stylex";
const sb = stylex.create({
  stack: { display: "flex", flexDirection: "column", gap: space.s2 },
});

function SidebarActions() {
  const workspaceAccess = useWorkspace();
  const t = useT();
  const actions = useWorkIndexActions();
  const combo = useCommandCombo(WORKBENCH_SEARCH_COMMAND);
  const shortcut = combo ? parseHotkey(combo) : undefined;

  return (
    <HoverTrack styles={sb.stack}>
      <AgentRow
        icon="search"
        onClick={() => {
          workspaceAccess.navigation.closeCompactSidebar();
          useCommandMenuStore.getState().setOpen(true, "workbench");
        }}
        aria-haspopup="dialog"
        aria-keyshortcuts={shortcut && !("code" in shortcut) ? formatHotkey(shortcut) : undefined}
        look="search"
        trailing={
          combo ? <Kbd variant="inline">{formatForDisplay(normalizeHotkey(combo))}</Kbd> : undefined
        }
      >
        {t("workbenchSearch.title")}
      </AgentRow>
      <div {...stylex.props(vocab.column)}>
        <AgentRow
          icon="compose"
          disabled={!actions.canCreateSession}
          onClick={() => actions.createSession()}
        >
          {t("sidebar.action.newSession")}
        </AgentRow>
        <AgentRow
          icon="server"
          onClick={(event) =>
            openWorkspaceSettingsPane(workspaceAccess, PLUGINS_PANE, event.currentTarget)
          }
        >
          {t("sidebar.action.tools")}
        </AgentRow>
      </div>
    </HoverTrack>
  );
}

export const sidebarActions = definePlugin({
  name: "flame.builtin.sidebar-actions",
  setup(ctx) {
    contributeLayout(ctx.contributions, "sidebar.actions", {
      id: "workbench",
      component: SidebarActions,
    });
  },
});
