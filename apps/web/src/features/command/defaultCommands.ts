import { type ThemeAccess } from "@/features/theme/public/theme";
import { type AgentAccess } from "@/features/agent/public/agent";
import { type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { type ComposerAccess } from "@/features/composer/public/composer";
import { type RuntimeAccess } from "@/features/connection/public/runtime";
import { type WorkingDirectoryAccess } from "@/features/navigation/public/workingDirectory";
import { PROJECT_HOME_VIEW, type ProjectsAccess } from "@/features/projects/public/projects";
import { sameLocation, type Navigator } from "@/lib/navigation";
import {
  COMMAND,
  type CommandMenuAction,
  type CommandSpec,
} from "@/features/command/public/commands";
import { toggleThemeScheme } from "@/features/theme/public/scheme";
import { handoffFocus, isConcealed } from "@flame/ui";

import {
  closeWorkspaceView,
  toggleWorkspaceDock,
  toggleWorkspaceSidebar,
  WORKSPACE_DOCK_CATALOG,
} from "@/features/workspace/public/navigation";
import { definePlugin } from "@/extensions/definePlugin";

import { createNewSession } from "@/features/navigation/public/workIndex";
type CommandRun = CommandSpec["run"];

interface DefaultCommandRuns {
  toggleSidebar: CommandRun;
  toggleDock: CommandRun;
  toggleTheme: CommandRun;
  newChat: CommandRun;
  prepareClose: () => CommandMenuAction | null;
  historyBack: CommandRun;
  historyForward: CommandRun;
  previousSession: CommandRun;
  nextSession: CommandRun;
}

function defaultStaticCommands(runs: DefaultCommandRuns): CommandSpec[] {
  return [
    {
      id: "view.toggle-sidebar",
      label: "command.toggleSidebar",
      combo: "Mod+B",
      run: runs.toggleSidebar,
    },
    {
      id: "view.toggle-dock",
      label: "command.toggleDock",
      combo: "Mod+Shift+B",
      run: runs.toggleDock,
    },
    {
      id: "settings.toggle-theme",
      label: "command.toggleTheme",
      combo: "Mod+Shift+L",
      run: runs.toggleTheme,
    },
    {
      id: "chat.new",
      label: "command.newSession",
      combo: "Mod+N",
      run: runs.newChat,
    },
    {
      id: "workspace.close-focused",
      label: "command.closeFocused",
      combo: "Mod+W",
      run: () => runs.prepareClose()?.(),
      prepareForMenu: runs.prepareClose,
    },
    {
      id: "history.back",
      label: "command.historyBack",
      combo: "Mod+[",
      run: runs.historyBack,
    },
    {
      id: "history.forward",
      label: "command.historyForward",
      combo: "Mod+]",
      run: runs.historyForward,
    },
    {
      id: "session.previous",
      label: "command.previousSession",
      combo: "Mod+Shift+[",
      run: runs.previousSession,
    },
    {
      id: "session.next",
      label: "command.nextSession",
      combo: "Mod+Shift+]",
      run: runs.nextSession,
    },
  ];
}

function prepareFocusedClose(
  agentAccess: AgentAccess,
  workspaceAccess: WorkspaceAccess,
  navigation: Navigator,
): CommandMenuAction | null {
  const origin = document.activeElement;
  if (
    !(origin instanceof HTMLElement) ||
    isConcealed(origin) ||
    origin.closest('[role="dialog"], [role="alertdialog"], [role="menu"]')
  )
    return null;

  const surface = origin.closest<HTMLElement>("[data-workbench-close]");
  if (!surface) return null;
  const popupOwner = origin.closest(
    '[aria-haspopup][aria-expanded="true"], [aria-autocomplete][aria-controls]',
  );
  if (popupOwner) {
    const id = popupOwner.getAttribute("aria-controls");
    const popup = id ? origin.ownerDocument.getElementById(id) : null;
    const open = popupOwner.getAttribute("aria-expanded") === "true" ||
      popup?.checkVisibility({ visibilityProperty: true });
    if (open && !surface.contains(popup)) return null;
  }
  const location = navigation.get();
  const { session, view, dock } = location;
  const workspace = workspaceAccess.navigation;
  let close: () => void;
  if (surface.dataset.workbenchClose === "conversation") {
    if (!session) return null;
    close = () => agentAccess.closeActiveAgentSession();
  } else if (view) {
    close = () => closeWorkspaceView(workspaceAccess, view);
  } else {
    if (!dock) return null;
    const tab = origin.closest<HTMLElement>("[data-dock-tab-row]")?.dataset.dockTabRow ?? dock;
    close = () => {
      if (tab === WORKSPACE_DOCK_CATALOG) workspace.collapseDock();
      else if (workspace.dock().tabs.some(({ viewId }) => viewId === tab)) {
        handoffFocus(origin, surface);
        workspace.closeDockView(tab);
      }
    };
  }

  // The command menu runs after dismissal. Apply its captured action only to the original page.
  return () => {
    if (origin.isConnected && !isConcealed(origin) && sameLocation(location, navigation.get()))
      close();
  };
}

export const defaultCommands = (
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  workspaceAccess: WorkspaceAccess,
  runtimeAccess: RuntimeAccess,
  directoryAccess: WorkingDirectoryAccess,
  projectsAccess: ProjectsAccess,
  navigation: Navigator,
  themeAccess: ThemeAccess,
) =>
  definePlugin({
    name: "flame.builtin.default-commands",
    setup(ctx) {
      for (const command of defaultStaticCommands({
        toggleSidebar: toggleWorkspaceSidebar.bind(null, workspaceAccess),
        toggleDock: () => {
          const origin = document.activeElement;
          toggleWorkspaceDock(workspaceAccess, origin instanceof HTMLElement ? origin : undefined);
        },
        toggleTheme: () => toggleThemeScheme(themeAccess),
        newChat: () => {
          const projectId =
            navigation.get().view === PROJECT_HOME_VIEW ? projectsAccess.home.current() : undefined;
          workspaceAccess.navigation.closeCompactSidebar();
          createNewSession(agentAccess, composerAccess, runtimeAccess, directoryAccess, projectId);
        },
        prepareClose: () => prepareFocusedClose(agentAccess, workspaceAccess, navigation),
        historyBack: () => navigation.back(),
        historyForward: () => navigation.forward(),
        previousSession: () => agentAccess.stepActiveAgentSession(-1),
        nextSession: () => agentAccess.stepActiveAgentSession(1),
      })) {
        ctx.contributions.add(COMMAND, command);
      }
    },
  });
