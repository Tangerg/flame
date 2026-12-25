import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback, useState, useSyncExternalStore } from "react";
import { messageRowKey, type Message } from "@/features/agent/public/sessionView";
import {
  loadEarlierSessionHistory,
  type EarlierHistoryRead,
} from "@/features/agent/application/session/earlierHistory";

import {
  resentTranscriptRows,
  type TranscriptRow,
} from "@/features/agent/application/conversation/transcriptRows";
import { useActiveSessionId } from "@/features/agent/application/session/activeSession";

export function useActiveConversationMessages(): Message[] {
  const agentAccess = useAgentDependencies();

  return agentAccess.view.useRootNarrativeMessages();
}

export function useHasPrecedingRootRun(runId: string | null): boolean {
  return useAgentDependencies().view.useHasPrecedingRootRun(runId);
}

export function useActiveConversationRows(): readonly TranscriptRow[] {
  const agentAccess = useAgentDependencies();

  return agentAccess.view.useTranscriptRows();
}

interface Transcript {
  readonly rows: readonly TranscriptRow[];
  readonly historyId: string | null;
  readonly hasEarlier: boolean;
  /** Stays the same for as long as a reader goes on reading the same rows. */
  readonly readingId: string | null;
}

/**
 * What a reader sees of the conversation. Sending a Run again rewrites the history, which
 * for a moment has neither the old reply nor the message; the message stays in place.
 */
export function useActiveTranscript(): Transcript {
  const { commands, view } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  const rows = view.useTranscriptRows();
  const historyId = view.useHistoryId();
  const hasEarlier = view.useEarlierHistoryCursor() !== null;
  const runId = useSyncExternalStore(commands.subscribe, () => commands.resendingRunId(sessionId));
  const [held, setHeld] = useState<{ runId: string; transcript: Transcript | null }>();
  const [resumed, setResumed] = useState<{ historyId: string | null; readingId: string | null }>();
  const readingId = resumed?.historyId === historyId ? resumed.readingId : historyId;
  if (runId !== (held?.runId ?? null)) {
    const resent = runId && resentTranscriptRows(rows, runId);
    setHeld(
      runId
        ? { runId, transcript: resent ? { rows: resent, historyId, hasEarlier, readingId } : null }
        : undefined,
    );
    const shown = held?.transcript;
    const last = shown && messageRowKey(shown.rows.at(-1)!.message);
    if (rows.some(({ message }) => messageRowKey(message) === last))
      setResumed({ historyId, readingId: shown!.readingId });
  }
  return held?.transcript ?? { rows, historyId, hasEarlier, readingId };
}

export function useEarlierHistoryCursor(): string | null {
  return useAgentDependencies().view.useEarlierHistoryCursor();
}

export function useLoadEarlierSessionHistory(sessionId: string) {
  const agent = useAgentDependencies();
  return useCallback(
    (options: EarlierHistoryRead) => loadEarlierSessionHistory(agent, sessionId, options),
    [agent, sessionId],
  );
}
