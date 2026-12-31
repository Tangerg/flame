import { useLayoutEffect } from "react";
import { create } from "zustand";
import {
  compactSidebarMatches,
  type ShellLayoutStore,
  useCompactSidebar,
} from "./shellLayoutStore";
import type { WorkspaceNavigationPort } from "@/features/workspace/application/navigationState";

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
    useSidebarWidth: () => ({
      width: useShellLayoutStore((state) => state.sidebarWidth),
      save: useShellLayoutStore((state) => state.saveSidebarWidth),
    }),
    useDockWidth: () => ({
      width: useShellLayoutStore((state) => state.dockWidth),
      save: useShellLayoutStore((state) => state.saveDockWidth),
    }),
    toggleSidebar: () => {
      if (compactSidebarMatches()) {
        setCompactSidebarOpen(!useCompactDrawer.getState().open);
      } else {
        const layout = useShellLayoutStore.getState();
        layout.setSidebarOpen(layout.sidebarCollapsed);
      }
    },
    closeCompactSidebar: () => setCompactSidebarOpen(false),
  } satisfies Partial<WorkspaceNavigationPort>;
}
