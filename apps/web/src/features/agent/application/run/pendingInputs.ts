import type { ToolInvocation } from "@flame/runtime-client/wire";
import { createDataQuery } from "@/extensions/dataQuery";

export type PendingRunInput = {
  readonly sessionId: string;
  readonly itemId: string;
  readonly childRunId: string | null;
} & (
  | { readonly type: "question"; readonly prompt: string }
  | { readonly type: "approval"; readonly tool: Pick<ToolInvocation, "name" | "category"> }
);

export const PENDING_RUN_INPUTS_KEY = "agent.pendingRunInputs";

export const usePendingRunInputs =
  createDataQuery<readonly PendingRunInput[]>(PENDING_RUN_INPUTS_KEY);
