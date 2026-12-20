import { EMPTY_AGENT_SESSION_VIEW } from "@/features/agent/public/sessionView";
import { type AgentSessionView } from "@/features/agent/public/sessionView";
import { type AgentSessionSnapshot } from "@/features/agent/application/runtimeGateway";
import { reduceDurableItem } from "@/features/agent/application/fold/reducer";
import { foldRunSnapshot } from "@/features/agent/application/fold/runSnapshot";
import { foldInterrupts } from "@/features/agent/application/fold/interruptMaterialization";
import { onPlanUpdated } from "@/features/agent/application/fold/planHandlers";
import { messageContentBlocks } from "@/features/agent/application/fold/projections";
export function projectAgentSessionSnapshot(snapshot: AgentSessionSnapshot): AgentSessionView {
  let view = EMPTY_AGENT_SESSION_VIEW;
  for (const run of snapshot.runs) view = foldRunSnapshot(view, run);
  for (const item of snapshot.items) view = reduceDurableItem(view, item);
  for (const pending of snapshot.pendingInterruptSets) {
    view = foldInterrupts(view, pending.interrupts, pending.createdAt);
  }
  for (const { delivery, blocks } of snapshot.inputs ?? []) {
    view = {
      ...view,
      messages: [
        ...view.messages,
        {
          id: delivery.userItemId,
          createdAt: delivery.acceptedAt,
          role: "user",
          runId: null,
          blocks: messageContentBlocks(blocks),
          steer: {
            runId: delivery.rootRunId,
            receipt: "accepted",
            ...(delivery.disposition === "notApplied"
              ? { application: "notApplied" as const }
              : {}),
          },
        },
      ],
    };
  }
  if (snapshot.plan) view = onPlanUpdated(view, snapshot.plan);
  return { ...view, historyId: snapshot.historyId, beforeItems: snapshot.beforeItems ?? null };
}
