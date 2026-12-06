import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { normalizeHotkey, formatForDisplay, formatHotkey, parseHotkey } from "@tanstack/hotkeys";
import { useSettingsPaneForIntent } from "@/features/settings/public/intent";
import { AgentRow } from "@/ui/agent/index";
import { Kbd } from "@/ui/index";
import { vocab } from "@flame/ui";
import { labelText, useT } from "@/lib/i18n/index";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { definePlugin } from "@/extensions/definePlugin";
import { useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { space } from "@flame/ui/tokens.stylex";
const sb = stylex.create({
  stack: { display: "flex", flexDirection: "column", gap: space.s2 },
});

function SidebarActions() {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const actions = useWorkIndexActions();
  const toolsPane = useSettingsPaneForIntent("mcp-servers");
  const searches = useEffectiveCommands().filter((command) => command.intent === "searchSessions");
  const search = searches.length === 1 ? searches[0] : undefined;
  const combo = search?.combo;
  const shortcut = combo ? parseHotkey(combo) : undefined;

  return (
    <div {...stylex.props(sb.stack)}>
      {search && (
        <AgentRow
          icon="search"
          onClick={() => {
            workspaceAccess.navigation.closeCompactSidebar();
            void search.run();
          }}
          aria-haspopup="dialog"
          aria-keyshortcuts={shortcut && !("code" in shortcut) ? formatHotkey(shortcut) : undefined}
          look="search"
          trailing={
            combo ? (
              <Kbd variant="inline">{formatForDisplay(normalizeHotkey(combo))}</Kbd>
            ) : undefined
          }
        >
          {labelText(search.label, t)}
        </AgentRow>
      )}
      <div {...stylex.props(vocab.column)}>
        <AgentRow
          icon="compose"
          disabled={!actions.canCreateSession}
          onClick={actions.createSession}
        >
          {t("sidebar.action.newSession")}
        </AgentRow>
        <AgentRow
          icon="server"
          onClick={(event) =>
            openWorkspaceSettingsPane(workspaceAccess, toolsPane, event.currentTarget)
          }
        >
          {t("sidebar.action.tools")}
        </AgentRow>
      </div>
    </div>
  );
}

export const sidebarActions = definePlugin({
  name: "flame.builtin.sidebar-actions",
  setup(ctx) {
    contributeWorkIndexItem(ctx.contributions, {
      id: "actions",
      order: -10,
      component: SidebarActions,
    });
  },
});
