import type { Interrupt } from "@flame/runtime-client/wire";
import type { AgentSessionView } from "@/features/agent/public/sessionView";
import { appendToTurn } from "@/features/agent/application/fold/fold";
import { assertItemProjectionIdentity } from "@/features/agent/application/fold/itemHandlers";
import { mapQuestion } from "@/features/agent/application/fold/projections";

export function foldInterrupts(
  state: AgentSessionView,
  interrupts: readonly Interrupt[],
  timestamp: string,
): AgentSessionView {
  if (interrupts.length === 0) return state;
  let next = state;
  const known = new Set(state.pendingInterrupts.map((request) => request.itemId));
  const pendingInterrupts = [...state.pendingInterrupts];
  for (const interrupt of interrupts) {
    const { itemId, runId } = interrupt;
    if (!state.runsById.has(runId)) {
      throw new Error(`agent.fold.runMissing:event=interrupt;run=${runId}`);
    }
    if (known.has(itemId)) throw new Error(`agent.fold.duplicateInterrupt:item=${itemId}`);
    known.add(itemId);
    pendingInterrupts.push(interrupt);

    // A parked Item can precede the loaded history page. Reserve its position once.
    const type = interrupt.type === "approval" ? "toolCall" : "question";
    if (assertItemProjectionIdentity(next, { id: itemId, runId, type })) continue;
    next = appendToTurn(
      next,
      runId,
      itemId,
      interrupt.type === "approval"
        ? { kind: "tool", itemId }
        : {
            kind: "question",
            status: "complete",
            itemId,
            questions: mapQuestion(interrupt.payload.question),
          },
      timestamp,
    );
  }
  return { ...next, pendingInterrupts };
}
