import { iconGlyph } from "@/ui/icons/index";
import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { formatHotkey, parseHotkey } from "@tanstack/hotkeys";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { Icon } from "@/ui/index";
import { NavRow, actionVisibility, HoverTrack, Kbd, vocab, Dropdown, MenuActions } from "@flame/ui";
import { useLocale, useT } from "@/lib/i18n/index";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { describeWorkspaceViews, useWorkspaceViews } from "@/features/workspace/public/views";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import {
  useCommandCombo,
  useCommandShortcutLabel,
} from "@/features/command/public/shortcutOverrides";
import {
  openWorkbenchSearch,
  WORKBENCH_SEARCH_COMMAND,
} from "@/features/command/public/commandMenu";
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
  const views = useWorkspaceViews().filter((view) => view.target === "client");
  const describe = describeWorkspaceViews(views, locale, t);
  const resources = views
    .map((view) => ({ id: view.id, label: describe(view).label }))
    .sort((a, b) => a.label.localeCompare(b.label, locale));
  const activeViewId = workspace.navigation.useActiveViewId();

  return (
    <Dropdown
      onOpenChange={(open) => {
        if (open) openedFrom.current = workspace.navigation.activeViewId();
      }}
    >
      <NavRow
        icon={iconGlyph("library")}
        trailing={<Icon name="chevron-down" size="xs" {...stylex.props(actionVisibility.shown)} />}
        ref={trigger}
      >
        {t("sidebar.action.resources")}
      </NavRow>
      <Dropdown.Popover
        placement="bottom start"
        finalFocus={() => workspace.navigation.activeViewId() === openedFrom.current}
      >
        <Dropdown.Menu>
          <MenuActions
            items={
              resources.length
                ? resources.map(({ id, label }) => ({
                    id,
                    label,
                    "aria-current": activeViewId === id ? ("page" as const) : undefined,
                    onClick: () => {
                      if (workspace.navigation.activeViewId() !== id) {
                        workspace.navigation.openView(id, {
                          placement: "main",
                          origin: trigger.current ?? undefined,
                        });
                      }
                    },
                  }))
                : [
                    {
                      id: "manage",
                      label: t("workspace.view.managePlugins"),
                      onClick: () =>
                        openWorkspaceSettingsPane(
                          workspace,
                          PLUGINS_PANE,
                          trigger.current ?? undefined,
                        ),
                    },
                  ]
            }
          />
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function SidebarActions() {
  const workspaceAccess = useWorkspace();
  const t = useT();
  const actions = useWorkIndexActions();
  const combo = useCommandCombo(WORKBENCH_SEARCH_COMMAND);
  const hotkey = combo ? parseHotkey(combo) : undefined;
  const shortcut = useCommandShortcutLabel(WORKBENCH_SEARCH_COMMAND);

  return (
    <HoverTrack styles={sb.stack}>
      <NavRow
        icon={iconGlyph("search")}
        onClick={() => {
          workspaceAccess.navigation.closeCompactSidebar();
          openWorkbenchSearch();
        }}
        aria-haspopup="dialog"
        aria-keyshortcuts={hotkey && !("code" in hotkey) ? formatHotkey(hotkey) : undefined}
        trailing={
          shortcut && (
            <Kbd variant="light" {...stylex.props(actionVisibility.shown)}>
              {shortcut}
            </Kbd>
          )
        }
      >
        {t("sidebar.action.search")}
      </NavRow>
      <div {...stylex.props(vocab.column)}>
        <NavRow icon={iconGlyph("compose")} onClick={() => actions.startSession()}>
          {t("sidebar.action.newSession")}
        </NavRow>
        <NavRow
          icon={iconGlyph("plug")}
          onClick={(event) =>
            openWorkspaceSettingsPane(workspaceAccess, PLUGINS_PANE, event.currentTarget)
          }
        >
          {t("sidebar.action.tools")}
        </NavRow>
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
