import type { ToolCall } from "@/features/agent/public/sessionView";
import { createRuntimeCatalogQuery } from "@/features/connection/public/catalogQuery";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import type { RuntimeConnectionGeneration } from "@/features/connection/public/services";

export type PendingRunInput = {
  readonly sessionId: string;
  readonly itemId: string;
  readonly childRunId: string | null;
} & (
  | { readonly type: "question"; readonly prompt: string }
  | { readonly type: "approval"; readonly tool: Pick<ToolCall, "name" | "title" | "source"> }
);

export const PENDING_RUN_INPUTS_KEY = "agent.pendingRunInputs";

export interface PendingRunInputRead {
  readonly generation: RuntimeConnectionGeneration;
  readonly items: readonly PendingRunInput[];
}

const usePendingRunInputRead =
  createRuntimeCatalogQuery<PendingRunInputRead>(PENDING_RUN_INPUTS_KEY);

export function usePendingRunInputs() {
  const generation = useRuntimeCatalogGeneration();
  const { data, error, isError, refetch } = usePendingRunInputRead();
  return {
    data: data?.items,
    error,
    refetch,
    isCurrent: !isError && generation !== null && data?.generation === generation,
  };
}
