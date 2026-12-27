import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback, useState } from "react";
import { messageRowKey, type Message } from "@/features/agent/public/sessionView";
import {
  loadEarlierSessionHistory,
  type EarlierHistoryRead,
} from "@/features/agent/application/session/earlierHistory";

import { type HistoryRewrite } from "@/features/agent/application/agentCommandOwner";
import {
  rewrittenTranscriptRows,
  type TranscriptRow,
} from "@/features/agent/application/conversation/transcriptRows";
import { useHistoryRewrite } from "@/features/agent/application/session/activeSession";

export function useActiveConversationMessages(): Message[] {
  return useActiveMessageHistory().messages;
}

export function useActiveMessageHistory() {
  return useAgentDependencies().view.useMessageHistory();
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
 * What a reader sees of the conversation. While its history is taken back, that is already
 * what will be left of it, with a message that is sent again in its old place.
 */
export function useActiveTranscript(): Transcript {
  const { view } = useAgentDependencies();
  const rewrite = useHistoryRewrite();
  const rows = view.useTranscriptRows();
  const historyId = view.useHistoryId();
  const hasEarlier = view.useEarlierHistoryCursor() !== null;
  const [held, setHeld] = useState<{ rewrite: HistoryRewrite; transcript: Transcript | null }>();
  const [resumed, setResumed] = useState<{ historyId: string | null; readingId: string | null }>();
  const readingId = resumed?.historyId === historyId ? resumed.readingId : historyId;
  if (rewrite !== (held?.rewrite ?? null)) {
    const left = rewrite && rewrittenTranscriptRows(rows, rewrite);
    setHeld(
      rewrite
        ? { rewrite, transcript: left ? { rows: left, historyId, hasEarlier, readingId } : null }
        : undefined,
    );
    const shown = held?.transcript;
    const last = shown?.rows.at(-1)?.message;
    if (shown && last && rows.some(({ message }) => messageRowKey(message) === messageRowKey(last)))
      setResumed({ historyId, readingId: shown.readingId });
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
