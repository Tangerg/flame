import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { normalizeHotkey, formatForDisplay, formatHotkey, parseHotkey } from "@tanstack/hotkeys";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { AgentRow } from "@/ui/agent/index";
import { Kbd } from "@/ui/index";
import { Button, HoverTrack, ModalDialog, useContentVisible, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { contributeLayout } from "@/extensions/contributeHelpers";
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
  const visible = useContentVisible();
  const searchTrigger = useRef<HTMLButtonElement>(null);
  const [searchHelpOpen, setSearchHelpOpen] = useState(false);
  const searches = useEffectiveCommands().filter((command) => command.intent === "searchSessions");
  // Match the default shortcut's owner, then follow command registration precedence.
  const search =
    searches.find((command) => command.combo === normalizeHotkey("Mod+K")) ?? searches.at(-1);
  const combo = search?.combo;
  const shortcut = combo ? parseHotkey(combo) : undefined;
  const searchLabel = t("sidebar.action.searchSessions");
  if (searchHelpOpen && (search || !visible)) setSearchHelpOpen(false);

  return (
    <HoverTrack styles={sb.stack}>
      <AgentRow
        ref={searchTrigger}
        icon="search"
        onClick={() => {
          if (!search) {
            setSearchHelpOpen(true);
            return;
          }
          workspaceAccess.navigation.closeCompactSidebar();
          void search.run();
        }}
        aria-haspopup="dialog"
        aria-keyshortcuts={shortcut && !("code" in shortcut) ? formatHotkey(shortcut) : undefined}
        look="search"
        trailing={
          combo ? <Kbd variant="inline">{formatForDisplay(normalizeHotkey(combo))}</Kbd> : undefined
        }
      >
        {searchLabel}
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
      {searchHelpOpen && (
        <ModalDialog
          open
          size="sm"
          title={searchLabel}
          description={t("sidebar.search.noProvider")}
          closeLabel={t("common.close")}
          finalFocus={searchTrigger}
          onOpenChange={setSearchHelpOpen}
          footer={
            <Button
              variant="soft"
              onClick={() => {
                setSearchHelpOpen(false);
                openWorkspaceSettingsPane(
                  workspaceAccess,
                  PLUGINS_PANE,
                  searchTrigger.current ?? undefined,
                );
              }}
            >
              {t("settings.pane.plugins")}
            </Button>
          }
        />
      )}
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
