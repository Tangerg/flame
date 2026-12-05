import { type Label, type MessageKey } from "@/lib/i18n/index";
import {
  type ContextDockDestinationScope,
  type WorkspaceViewSpec,
} from "@/features/workspace/public/views";
interface ContextDockItem {
  viewId: string;
  title: Label;
  description?: MessageKey;
  scope: ContextDockDestinationScope;
  order?: number;
}

export interface ContextDockDestinationGroup {
  id: ContextDockDestinationScope;
  title: Label;
  destinations: ContextDockItem[];
}

const descriptions = new Map<string, MessageKey>([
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
    if (view.dock === undefined) continue;
    items.push({
      viewId: view.id,
      title: view.title,
      description: view.material ? descriptions.get(view.material) : undefined,
      scope: view.dock,
      order: view.order,
    });
  }
  return items;
}

const groupOrder: Array<{ id: ContextDockDestinationScope; title: MessageKey }> = [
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
        .filter((item) => item.scope === group.id)
        .sort(
          (a, b) => (a.order ?? Number.MAX_SAFE_INTEGER) - (b.order ?? Number.MAX_SAFE_INTEGER),
        ),
    }))
    .filter((group) => group.destinations.length > 0);
}
