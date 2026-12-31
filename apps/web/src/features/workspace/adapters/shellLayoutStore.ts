import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { useSyncExternalStore } from "react";
import { rehydrateOrDefault, type Paired } from "@/lib/persistedStore";
const STORAGE_KEY = "flame.panel-layout";
const COMPACT_SIDEBAR_QUERY = "(max-width: 760px)";

export function compactSidebarMatches(): boolean {
  return window.matchMedia(COMPACT_SIDEBAR_QUERY).matches;
}

function subscribeCompactSidebar(listener: () => void): () => void {
  const query = window.matchMedia(COMPACT_SIDEBAR_QUERY);
  query.addEventListener("change", listener);
  return () => query.removeEventListener("change", listener);
}

export function useCompactSidebar(): boolean {
  return useSyncExternalStore(subscribeCompactSidebar, compactSidebarMatches);
}

interface ShellLayoutState {
  sidebarCollapsed: boolean;
  /** Pixels, once the reader chose them. */
  sidebarWidth: number | null;
  dockWidth: number | null;
}

const shellLayoutPersistSchema = z.object({
  sidebarCollapsed: z.boolean(),
  sidebarWidth: z.number().positive().nullable(),
  dockWidth: z.number().positive().nullable(),
});

const _paired: Paired<ShellLayoutState, z.infer<typeof shellLayoutPersistSchema>> = true;

void _paired;

interface ShellLayoutActions {
  setSidebarOpen: (open: boolean) => void;
  saveSidebarWidth: (width: number | null) => void;
  saveDockWidth: (width: number | null) => void;
}

export function createShellLayoutStore() {
  return create<ShellLayoutState & ShellLayoutActions>()(
    persist(
      (set) => ({
        sidebarCollapsed: false,
        sidebarWidth: null,
        dockWidth: null,

        setSidebarOpen: (open) => set({ sidebarCollapsed: !open }),
        saveSidebarWidth: (sidebarWidth) => set({ sidebarWidth }),
        saveDockWidth: (dockWidth) => set({ dockWidth }),
      }),
      {
        name: STORAGE_KEY,
        storage: createJSONStorage(() => localStorage),
        merge: rehydrateOrDefault(STORAGE_KEY, shellLayoutPersistSchema),
      },
    ),
  );
}
export type ShellLayoutStore = ReturnType<typeof createShellLayoutStore>;
