import { createContext, type ReactNode, useContext, useState } from "react";
import { useWorkIndex } from "@/features/navigation/public/workIndex";
import { useShownProjectHome } from "@/features/projects/public/projects";

export type Section =
  "pending" | "pinned" | "projects" | "folders" | "recent" | "hidden" | "ungrouped";
export type SessionView = "recent" | "grouped";
type Group = `project:${string}` | `folder:${string}`;
type Disclosure = Section | Group | "archived";

const SidebarContext = createContext<{
  index: ReturnType<typeof useWorkIndex>;
  shownProject?: string;
  view: SessionView;
  setView(view: SessionView): void;
  expanded: ReadonlySet<Disclosure>;
  toggle(key: Disclosure): void;
} | null>(null);

// The drawer and docked index mount separately but share the same browsing position.
export function SidebarProvider({ children }: { children: ReactNode }) {
  const index = useWorkIndex();
  const shownProject = useShownProjectHome();
  const active = index.recents.find((session) => session.id === index.activeSessionId);
  const group: Group | "ungrouped" | undefined =
    active &&
    (index.ungrouped.includes(active)
      ? "ungrouped"
      : active.projectId
        ? `project:${active.projectId}`
        : `folder:${active.workspacePath}`);
  const [view, setView] = useState<SessionView>("recent");
  const [expanded, setExpanded] = useState(
    () => new Set<Disclosure>(["pending", "pinned", "recent", "projects", "folders", "ungrouped"]),
  );
  const archived = !!index.projects?.some(
    ({ project }) => project.archived && project.id === (shownProject ?? active?.projectId),
  );
  const [previous, setPrevious] = useState<{
    session?: string;
    group?: typeof group;
    shownProject?: string;
    archived?: boolean;
    pinned?: boolean;
  }>({});

  // The catalog can deliver the selected session after navigation, or move it to another group.
  if (
    previous.session !== active?.id ||
    previous.group !== group ||
    previous.shownProject !== shownProject ||
    previous.archived !== archived ||
    previous.pinned !== active?.favorite
  ) {
    setPrevious({ session: active?.id, group, shownProject, archived, pinned: active?.favorite });
    const next = new Set(expanded);
    if (shownProject && previous.shownProject !== shownProject) {
      setView("grouped");
      next.add("projects");
    } else if (group && active) {
      next.add(group);
      if (group !== "ungrouped") next.add(active.projectId ? "projects" : "folders");
      next.add(active.favorite ? "pinned" : "recent");
    }
    if (archived) next.add("archived");
    setExpanded(next);
  }

  function toggle(key: Disclosure) {
    setExpanded((current) => {
      const next = new Set(current);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  }

  return (
    <SidebarContext value={{ index, shownProject, view, setView, expanded, toggle }}>
      {children}
    </SidebarContext>
  );
}

export function useSidebar() {
  const sidebar = useContext(SidebarContext);
  if (!sidebar) throw new Error("SidebarProvider is required");
  return sidebar;
}
