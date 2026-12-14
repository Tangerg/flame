import { useWorkspace } from "@/features/workspace/public/workspace";
import { useRef } from "react";
import { normalizeHotkey, formatForDisplay, formatHotkey, parseHotkey } from "@tanstack/hotkeys";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { AgentRow } from "@/ui/agent/index";
import { Icon, Kbd } from "@/ui/index";
import { Button, Dropdown, Tooltip } from "@flame/ui";
import { labelText, useLocale, useT } from "@/lib/i18n/index";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { describeWorkspaceViews, useWorkspaceViews } from "@/features/workspace/public/views";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useCommandCombo } from "@/features/command/public/shortcutOverrides";
import {
  openWorkbenchSearch,
  WORKBENCH_SEARCH_COMMAND,
} from "@/features/command/public/commandMenu";
function ResourcesMenu() {
  const workspace = useWorkspace();
  const t = useT();
  const locale = useLocale();
  const trigger = useRef<HTMLButtonElement>(null);
  const openedFrom = useRef<string | null>(null);
  const views = useWorkspaceViews().filter((view) => view.target === "client");
  const describe = describeWorkspaceViews(views, (view) => labelText(view.title, t));
  const resources = views
    .map((view) => ({ id: view.id, label: describe(view).label }))
    .sort((a, b) => a.label.localeCompare(b.label, locale));
  const activeViewId = workspace.navigation.useActiveViewId();
  if (resources.length === 0) return null;

  return (
    <Dropdown
      onOpenChange={(open) => {
        if (open) openedFrom.current = workspace.navigation.activeViewId();
      }}
    >
      <AgentRow icon="library" trailing={<Icon name="chevron-down" size="xs" />} ref={trigger}>
        {t("sidebar.action.resources")}
      </AgentRow>
      <Dropdown.Popover
        placement="bottom start"
        finalFocus={() => workspace.navigation.activeViewId() === openedFrom.current}
      >
        <Dropdown.Menu>
          {resources.map(({ id, label }) => (
            <Dropdown.Item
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
            </Dropdown.Item>
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function SidebarHeaderActions() {
  const workspace = useWorkspace();
  const actions = useWorkIndexActions();
  const t = useT();
  const search = useCommandCombo(WORKBENCH_SEARCH_COMMAND);
  const create = useCommandCombo("chat.new");
  return (
    <>
      <HeaderAction
        label={t("workbenchSearch.title")}
        icon="search"
        combo={search}
        onClick={() => {
          workspace.navigation.closeCompactSidebar();
          openWorkbenchSearch();
        }}
      />
      <HeaderAction
        label={t("sidebar.action.newSession")}
        icon="compose"
        combo={create}
        disabled={!actions.canCreateSession}
        onClick={() => actions.createSession()}
      />
    </>
  );
}

function HeaderAction({
  label,
  icon,
  combo,
  disabled,
  onClick,
}: {
  label: string;
  icon: "search" | "compose";
  combo: ReturnType<typeof useCommandCombo>;
  disabled?: boolean;
  onClick(): void;
}) {
  const shortcut = combo ? parseHotkey(combo) : undefined;
  return (
    <Tooltip>
      <Button
        variant="ghost"
        size="sm"
        isIconOnly
        aria-label={label}
        aria-haspopup={icon === "search" ? "dialog" : undefined}
        aria-keyshortcuts={shortcut && !("code" in shortcut) ? formatHotkey(shortcut) : undefined}
        disabled={disabled}
        onClick={onClick}
      >
        <Icon name={icon} size="md" />
      </Button>
      <Tooltip.Content>
        {label}
        {combo && <Kbd variant="inline">{formatForDisplay(normalizeHotkey(combo))}</Kbd>}
      </Tooltip.Content>
    </Tooltip>
  );
}

function SidebarActions() {
  const workspace = useWorkspace();
  const t = useT();
  return (
    <>
      <ResourcesMenu />
      <AgentRow
        icon="plug"
        onClick={(event) => openWorkspaceSettingsPane(workspace, PLUGINS_PANE, event.currentTarget)}
      >
        {t("sidebar.action.tools")}
      </AgentRow>
    </>
  );
}

export const sidebarActions = definePlugin({
  name: "flame.builtin.sidebar-actions",
  setup(ctx) {
    contributeLayout(ctx.contributions, "sidebar.header", {
      id: "session-actions",
      component: SidebarHeaderActions,
    });
    contributeLayout(ctx.contributions, "sidebar.actions", {
      id: "workbench",
      component: SidebarActions,
    });
  },
});
