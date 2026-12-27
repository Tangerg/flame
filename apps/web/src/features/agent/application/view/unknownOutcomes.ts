import type { Effect } from "@flame/runtime-client/wire";
import type { AgentSessionView, ToolCall } from "@/features/agent/public/sessionView";

export interface UnknownOutcome {
  effect: Effect;
  /** Absent while the call lies outside the loaded history. */
  call?: ToolCall;
  childRunId?: string;
}

const NONE: readonly UnknownOutcome[] = [];

export function awaitsEffectCheck(view: AgentSessionView): boolean {
  return view.start?.reason === "effect_unresolved";
}

/** The actions that keep the Session from taking a new message until the owner has seen them. */
export function selectUnknownOutcomes(view: AgentSessionView): readonly UnknownOutcome[] {
  if (!awaitsEffectCheck(view)) return NONE;
  return view.unresolved.map((effect) => {
    const call = view.toolCalls[effect.id];
    const run = call && view.runsById.get(call.runId);
    return { effect, call, childRunId: run?.parentRunId ? run.id : undefined };
  });
}
