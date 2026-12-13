import type { AgentSessionView, AwaitingInterrupt } from "@/features/agent/public/sessionView";

// A child can still be parked after its root has resumed. Only a waiting tree
// accepts answers, even before the child's next segment arrives.
export function selectAwaitingInterrupts(
  view: AgentSessionView,
): ReadonlyMap<string, AwaitingInterrupt> {
  const awaiting = new Map<string, AwaitingInterrupt>();
  for (const interrupt of view.pendingInterrupts) {
    const rootRunId = view.runsById.get(interrupt.runId)?.rootRunId;
    if (rootRunId === undefined || view.runsById.get(rootRunId)?.status !== "waiting") continue;
    awaiting.set(interrupt.itemId, { rootRunId, interrupt });
  }
  return awaiting;
}
