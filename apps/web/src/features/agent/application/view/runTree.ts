import type { AgentRunView, AgentSessionView, Message } from "@/features/agent/public/sessionView";
import { awaitsEffectCheck } from "./unknownOutcomes";

const EMPTY_MESSAGES: Message[] = [];

export interface DelegatedRunNarrative {
  run: AgentRunView;
  messages: Message[];
}

export type DelegatedRunNarrativesByItemId = Record<string, DelegatedRunNarrative[]>;

type AgentRootAttention =
  { status: "idle"; runId: null } | { status: AgentRunView["status"]; runId: string };

/** The Session card names the active root or, while idle, the last settled one. */
export function selectCurrentRootRun(view: AgentSessionView): AgentRunView | null {
  return view.currentRootId === null ? null : (view.runsById.get(view.currentRootId) ?? null);
}

export function selectCurrentRootAttention(view: AgentSessionView): AgentRootAttention {
  const root = selectCurrentRootRun(view);
  return root ? { status: root.status, runId: root.id } : { status: "idle", runId: null };
}

export function selectRootNarrativeMessages(view: AgentSessionView): Message[] {
  const messages = view.messages.filter((message) =>
    message.runId === null
      ? !message.steer
      : view.runsById.get(message.runId)?.parentRunId === null,
  );
  return messages.length > 0 ? messages : EMPTY_MESSAGES;
}

export interface MessageHistory {
  messages: Message[];
  awaitingEffectCheck: boolean;
}

export function selectMessageHistory(view: AgentSessionView): MessageHistory {
  return {
    messages: selectRootNarrativeMessages(view),
    awaitingEffectCheck: awaitsEffectCheck(view),
  };
}

export function selectDelegatedRunNarratives(
  view: AgentSessionView,
): DelegatedRunNarrativesByItemId {
  const messagesByRunId = new Map<string, Message[]>();
  for (const message of view.messages) {
    if (message.runId === null) continue;
    const bucket = messagesByRunId.get(message.runId);
    if (bucket === undefined) {
      messagesByRunId.set(message.runId, [message]);
    } else {
      bucket.push(message);
    }
  }

  const byItemId: DelegatedRunNarrativesByItemId = {};
  for (const run of view.runsById.values()) {
    if (run.parentRunId === null || run.spawnedByItemId === null) continue;
    const narrative: DelegatedRunNarrative = {
      run,
      messages: messagesByRunId.get(run.id) ?? EMPTY_MESSAGES,
    };
    (byItemId[run.spawnedByItemId] ??= []).push(narrative);
  }
  return byItemId;
}
