import { type MessageKey } from "@/lib/i18n/index";
import { type IconName } from "@/ui/icons/index";
import {
  type ContextDockGroupId,
  type WorkspaceViewDisplayTitle,
  type WorkspaceViewSpec,
} from "@/features/workspace/public/views";

interface ContextDockItem {
  viewId: string;
  title: WorkspaceViewDisplayTitle;
  icon?: IconName;
  searchHint?: MessageKey;
  order?: number;
}

export interface ContextDockDestinationGroup {
  id: ContextDockGroupId;
  title: MessageKey;
  destinations: ContextDockItem[];
}

const searchHints = new Map<string, MessageKey>([
  ["diff", "contextDock.destination.diff"],
  ["usage-live", "contextDock.destination.usage"],
  ["usage", "contextDock.destination.reports"],
  ["diagnostics", "contextDock.destination.diagnostics"],
]);

const groupOrder: ReadonlyArray<{ id: ContextDockGroupId; title: MessageKey }> = [
  { id: "outputs", title: "contextDock.group.outputs" },
  { id: "files", title: "contextDock.group.files" },
  { id: "activity", title: "contextDock.group.activity" },
  { id: "environment", title: "contextDock.group.environment" },
];

export function contextDockDestinationGroups(
  views: readonly WorkspaceViewSpec[],
  titleFor: (id: string) => WorkspaceViewDisplayTitle | undefined,
): ContextDockDestinationGroup[] {
  const items = new Map<ContextDockGroupId, ContextDockItem[]>();
  for (const view of views) {
    const { group, icon } = view.dock ?? {};
    if (!group) continue;
    const title = titleFor(view.id);
    if (!title) continue;
    const destinations = items.get(group) ?? [];
    destinations.push({
      viewId: view.id,
      title,
      icon,
      searchHint: view.material ? searchHints.get(view.material) : undefined,
      order: view.order,
    });
    items.set(group, destinations);
  }
  return groupOrder.flatMap((group) => {
    const destinations = items.get(group.id);
    if (!destinations) return [];
    destinations.sort(
      (a, b) => (a.order ?? Number.MAX_SAFE_INTEGER) - (b.order ?? Number.MAX_SAFE_INTEGER),
    );
    return [{ ...group, destinations }];
  });
}
