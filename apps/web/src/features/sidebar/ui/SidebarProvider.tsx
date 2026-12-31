import { createContext, type ReactNode, useContext, useState } from "react";
import { useRuntimePresence } from "@/features/connection/public/serviceStatus";
import { useWorkIndex } from "@/features/navigation/public/workIndex";
import { useShownProjectHome } from "@/features/projects/public/projects";

export type Section = "pending" | "pinned" | "projects" | "folders" | "recent" | "hidden";
type Group = `project:${string}` | `folder:${string}`;
type Disclosure = Section | Group | "archived";

const SidebarContext = createContext<{
  index: ReturnType<typeof useWorkIndex>;
  shownProject?: string;
  expanded: ReadonlySet<Disclosure>;
  toggle(key: Disclosure): void;
  /** How a project or a folder marks the open page, which a list of conversations can show too. */
  groupMark: true | "repeated";
} | null>(null);

function reveal(expanded: ReadonlySet<Disclosure>, key: Disclosure) {
  const next = new Set(expanded);
  if (key === "recent") {
    next.delete("projects");
    next.delete("folders");
  } else if (key === "projects" || key === "folders") {
    next.delete("recent");
  }
  return next.add(key);
}

/** The drawer and docked index mount separately but share the same browsing position. */
export function SidebarProvider({ children }: { children: ReactNode }) {
  const index = useWorkIndex();
  const presence = useRuntimePresence();
  const shownProject = useShownProjectHome();
  const active = index.recents.find((session) => session.id === index.activeSessionId);
  const group: Group | undefined =
    active && (active.projectId ? `project:${active.projectId}` : `folder:${active.workspaceId}`);
  const [expanded, setExpanded] = useState(
    () => new Set<Disclosure>(["pending", "pinned", "recent"]),
  );
  const [previous, setPrevious] = useState<{
    session?: string;
    group?: Group;
    shownProject?: string;
  }>({});

  // The catalog can deliver the selected session after navigation, or move it to another group.
  if (
    previous.session !== active?.id ||
    previous.group !== group ||
    previous.shownProject !== shownProject
  ) {
    setPrevious({ session: active?.id, group, shownProject });
    if (shownProject && previous.shownProject !== shownProject) {
      setExpanded(reveal(expanded, "projects"));
    } else if (group && !expanded.has(group)) {
      setExpanded(reveal(expanded, group));
    }
  }

  const toggle = (key: Disclosure) => {
    setExpanded((current) => {
      if (!current.has(key)) return reveal(current, key);
      const next = new Set(current);
      next.delete(key);
      return next;
    });
  };

  let list: Section | undefined;
  if (active) {
    list = active.preferences.favorite ? "pinned" : "recent";
  } else if (index.hidden.some((session) => session.id === index.activeSessionId)) {
    list = "hidden";
  }
  const isListed =
    list !== undefined && expanded.has(list) && !(list === "recent" && presence === "missing");
  const groupMark = isListed ? "repeated" : true;

  return (
    <SidebarContext value={{ index, shownProject, expanded, toggle, groupMark }}>
      {children}
    </SidebarContext>
  );
}

export function useSidebar() {
  const sidebar = useContext(SidebarContext);
  if (!sidebar) throw new Error("SidebarProvider is required");
  return sidebar;
}
