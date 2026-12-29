import { useLayoutEffect } from "react";
import { create } from "zustand";
import {
  compactSidebarMatches,
  type ShellLayoutStore,
  useCompactSidebar,
} from "@/features/workspace/adapters/shellLayoutStore";
import { type WorkspaceNavigationPort } from "@/features/workspace/application/navigationState";

/** The panels beside the conversation. In a narrow window the sidebar is a drawer over it. */
export function createPanels(useShellLayoutStore: ShellLayoutStore) {
  const useCompactDrawer = create(() => ({ open: false }));

  function setCompactSidebarOpen(open: boolean): void {
    if (useCompactDrawer.getState().open !== open) useCompactDrawer.setState({ open });
  }

  return {
    useSidebarDrawer: () => {
      const compact = useCompactSidebar();
      const collapsed = useShellLayoutStore((state) => state.sidebarCollapsed);
      const compactOpen = useCompactDrawer((state) => state.open);
      useLayoutEffect(() => {
        if (!compact) setCompactSidebarOpen(false);
      }, [compact]);
      return {
        compact,
        collapsed: compact ? !compactOpen : collapsed,
        setOpen: compact ? setCompactSidebarOpen : useShellLayoutStore.getState().setSidebarOpen,
      };
    },
    useSidebarLayout: () => ({
      layout: useShellLayoutStore((state) => state.sidebarLayout),
      save: useShellLayoutStore((state) => state.saveSidebarLayout),
    }),
    useDockLayout: () => ({
      layout: useShellLayoutStore((state) => state.dockLayout),
      save: useShellLayoutStore((state) => state.saveDockLayout),
    }),
    toggleSidebar: () => {
      if (compactSidebarMatches()) setCompactSidebarOpen(!useCompactDrawer.getState().open);
      else {
        const layout = useShellLayoutStore.getState();
        layout.setSidebarOpen(layout.sidebarCollapsed);
      }
    },
    closeCompactSidebar: () => setCompactSidebarOpen(false),
  } satisfies Partial<WorkspaceNavigationPort>;
}
