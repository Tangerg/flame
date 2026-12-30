import type { ToolCall } from "@/features/agent/public/sessionView";
import { createDataQuery } from "@/extensions/dataQuery";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import type { RuntimeConnectionGeneration } from "@/features/connection/public/services";

export type PendingRunInput = {
  readonly sessionId: string;
  readonly itemId: string;
  readonly childRunId: string | null;
} & (
  | { readonly type: "question"; readonly prompt: string }
  | { readonly type: "planReview" }
  /** This window lacks what the request needs. */
  | { readonly type: "unavailable" }
  | {
      readonly type: "approval";
      readonly tool: Pick<ToolCall, "name" | "title" | "source">;
      /** The command it would run or the file it would touch, where the tool names one. */
      readonly target?: string;
    }
);

export const PENDING_RUN_INPUTS_KEY = "agent.pendingRunInputs";

export interface PendingRunInputRead {
  readonly generation: RuntimeConnectionGeneration;
  readonly items: readonly PendingRunInput[];
}

const usePendingRunInputRead = createDataQuery<PendingRunInputRead>(PENDING_RUN_INPUTS_KEY);

export function usePendingRunInputs() {
  const generation = useRuntimeCatalogGeneration();
  const { data, error, isError, isFetching, isPending, refetch } = usePendingRunInputRead();
  return {
    data: data?.items,
    error,
    isFetching,
    isPending,
    refetch,
    isCurrent: !isError && generation !== null && data?.generation === generation,
  };
}
