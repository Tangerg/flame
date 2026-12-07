import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { normalizeHotkey, formatForDisplay, formatHotkey, parseHotkey } from "@tanstack/hotkeys";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { AgentRow } from "@/ui/agent/index";
import { Icon, Kbd } from "@/ui/index";
import { DropdownMenu, HoverTrack, vocab } from "@flame/ui";
import { labelText, useLocale, useT } from "@/lib/i18n/index";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import {
  describeWorkspaceViews,
  useWorkspaceViews,
} from "@/features/workspace/public/views";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useCommandCombo } from "@/features/command/public/shortcutOverrides";
import { openWorkbenchSearch, WORKBENCH_SEARCH_COMMAND } from "@/features/command/public/commandMenu";
import { space } from "@flame/ui/tokens.stylex";
const sb = stylex.create({
  stack: { display: "flex", flexDirection: "column", gap: space.s2 },
});

function ResourcesMenu() {
  const workspace = useWorkspace();
  const t = useT();
  const locale = useLocale();
  const trigger = useRef<HTMLButtonElement>(null);
  const openedFrom = useRef<string | null>(null);
  const views = useWorkspaceViews().filter((view) => view.resource);
  const describe = describeWorkspaceViews(views, (view) => labelText(view.title, t));
  const resources = views
    .map((view) => ({ id: view.id, label: describe(view).label }))
    .sort((a, b) => a.label.localeCompare(b.label, locale));
  const activeViewId = workspace.navigation.useActiveViewId();

  return (
    <DropdownMenu.Root
      onOpenChange={(open) => {
        if (open) openedFrom.current = workspace.navigation.activeViewId();
      }}
    >
      <DropdownMenu.Trigger
        ref={trigger}
        render={
          <AgentRow icon="library" trailing={<Icon name="chevron-down" size="xs" />}>
            {t("sidebar.action.resources")}
          </AgentRow>
        }
      />
      <DropdownMenu.Content
        side="bottom"
        align="start"
        sideOffset={4}
        finalFocus={() => workspace.navigation.activeViewId() === openedFrom.current}
      >
        {resources.map(({ id, label }) => (
          <DropdownMenu.Item
            key={id}
            aria-current={activeViewId === id ? "page" : undefined}
            onClick={() => {
              if (workspace.navigation.activeViewId() !== id)
                workspace.navigation.openView(id, {
                  placement: "main",
                  origin: trigger.current ?? undefined,
                });
            }}
          >
            {label}
          </DropdownMenu.Item>
        ))}
        {resources.length === 0 && (
          <DropdownMenu.Item
            onClick={() =>
              openWorkspaceSettingsPane(workspace, PLUGINS_PANE, trigger.current ?? undefined)
            }
          >
            {t("workspace.view.managePlugins")}
          </DropdownMenu.Item>
        )}
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  );
}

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
          openWorkbenchSearch();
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
        <ResourcesMenu />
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
