import { type Label, type MessageKey } from "@/lib/i18n/index";
import {
  type ContextDockGroupId,
  type WorkspaceViewSpec,
} from "@/features/workspace/public/views";
interface ContextDockItem {
  viewId: string;
  title: Label;
  searchHint?: MessageKey;
  group: ContextDockGroupId;
  order?: number;
}

export interface ContextDockDestinationGroup {
  id: ContextDockGroupId;
  title: Label;
  destinations: ContextDockItem[];
}

const searchHints = new Map<string, MessageKey>([
  ["diff", "contextDock.destination.diff"],
  ["usage-live", "contextDock.destination.usage"],
  ["usage", "contextDock.destination.reports"],
  ["diagnostics", "contextDock.destination.diagnostics"],
]);

export function resolveContextDockItems(
  views: readonly Pick<WorkspaceViewSpec, "id" | "title" | "order" | "dock" | "material">[],
): ContextDockItem[] {
  const items: ContextDockItem[] = [];
  for (const view of views) {
    if (view.dock?.group === undefined) continue;
    items.push({
      viewId: view.id,
      title: view.title,
      searchHint: view.material ? searchHints.get(view.material) : undefined,
      group: view.dock.group,
      order: view.order,
    });
  }
  return items;
}

const groupOrder: Array<{ id: ContextDockGroupId; title: MessageKey }> = [
  { id: "workspace", title: "contextDock.group.workspace" },
  { id: "run", title: "contextDock.group.run" },
  { id: "session", title: "contextDock.group.session" },
  { id: "runtime", title: "contextDock.group.runtime" },
];

export function groupContextDockDestinations(
  items: ContextDockItem[],
): ContextDockDestinationGroup[] {
  return groupOrder
    .map((group) => ({
      ...group,
      destinations: items
        .filter((item) => item.group === group.id)
        .sort(
          (a, b) => (a.order ?? Number.MAX_SAFE_INTEGER) - (b.order ?? Number.MAX_SAFE_INTEGER),
        ),
    }))
    .filter((group) => group.destinations.length > 0);
}
