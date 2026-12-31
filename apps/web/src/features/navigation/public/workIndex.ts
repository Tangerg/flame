import type { ComponentType } from "react";
import { defineExtensionPoint } from "@/extensions/contracts";
import type { Contributor } from "@/extensions/definePlugin";
import { useExtensionPoint } from "@/extensions/selectors/extensions";

export {
  startNewSession,
  useWorkIndexActions,
  type WorkIndexActions,
} from "@/features/navigation/application/workIndexActions";
export { useWorkAttention } from "@/features/navigation/application/workAttention";
export { WorkAttentionRow } from "@/features/navigation/ui/WorkAttentionRow";
export { useWorkIndex } from "@/features/navigation/application/useWorkIndex";
export type {
  WorkGroup,
  WorkFolder,
  WorkProject,
  WorkProjectGroup,
  WorkSession,
  WorkSignal,
} from "@/features/navigation/domain/workIndex";
export {
  groupSignal,
  sessionIsRunning,
  sessionIsWaiting,
  sessionSignal,
} from "@/features/navigation/domain/workIndex";

interface WorkIndexItemSpec {
  id: string;
  order?: number;
  component: ComponentType;
}

const WORK_INDEX_ITEM = defineExtensionPoint<WorkIndexItemSpec>({
  id: "flame.workIndex.item",
  keying: "single",
});

export function useWorkIndexItems(): WorkIndexItemSpec[] {
  return useExtensionPoint(WORK_INDEX_ITEM);
}

export function contributeWorkIndexItem(ctx: Contributor, item: WorkIndexItemSpec): void {
  ctx.add(WORK_INDEX_ITEM, item);
}
