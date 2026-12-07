import type { ComponentType } from "react";
import { defineExtensionPoint } from "@/extensions/contracts";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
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
import { type Contributor } from "@/extensions/definePlugin";
export {
  createNewSession,
  useWorkIndexActions,
  type WorkIndexActions,
} from "@/features/navigation/application/workIndexActions";
export { useWorkAttention } from "@/features/navigation/application/workAttention";
export { useWorkIndex } from "@/features/navigation/application/useWorkIndex";
export type {
  WorkGroup,
  WorkFolder,
  WorkProject,
  WorkProjectGroup,
  WorkSession,
} from "@/features/navigation/domain/workIndex";
export {
  sessionIsRunning,
  sessionIsWaiting,
  sessionNeedsAttention,
  workGroupHasRunning,
  workGroupPendingCount,
} from "@/features/navigation/domain/workIndex";

export function contributeWorkIndexItem(ctx: Contributor, item: WorkIndexItemSpec): Disposable {
  return ctx.add(WORK_INDEX_ITEM, item);
}
