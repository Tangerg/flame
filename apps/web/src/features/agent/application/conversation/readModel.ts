import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback, useState } from "react";
import { messageRowKey, type Message } from "@/features/agent/public/sessionView";
import {
  loadEarlierSessionHistory,
  type EarlierHistoryRead,
} from "@/features/agent/application/session/earlierHistory";

import type { HistoryRewrite } from "@/features/agent/application/agentCommandOwner";
import {
  openingTranscriptRow,
  rewrittenTranscriptRows,
  type TranscriptRow,
} from "./transcriptRows";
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

function openingTranscript(message: Message): Transcript {
  return {
    rows: [openingTranscriptRow(message)],
    historyId: null,
    hasEarlier: false,
    readingId: message.id,
  };
}

/**
 * What a reader sees of the conversation. Before the Session exists that is the message it will
 * begin with. While its history is taken back it is already what will be left of it, with a
 * message that is sent again in its old place.
 */
export function useActiveTranscript(): Transcript {
  const { state, view } = useAgentDependencies();
  const opening = state.useOpeningMessage();
  const rewrite = useHistoryRewrite();
  const rows = view.useTranscriptRows();
  const historyId = view.useHistoryId();
  const hasEarlier = view.useEarlierHistoryCursor() !== null;
  const [held, setHeld] = useState<{
    change: Message | HistoryRewrite | null;
    transcript?: Transcript | null;
  }>({ change: null });
  const [resumed, setResumed] = useState<{ historyId: string | null; readingId: string | null }>();
  const readingId = resumed?.historyId === historyId ? resumed.readingId : historyId;
  const change = opening ?? rewrite;
  if (change !== held.change) {
    const left = rewrite && rewrittenTranscriptRows(rows, rewrite);
    const rewritten = left && { rows: left, historyId, hasEarlier, readingId };
    setHeld({ change, transcript: opening ? openingTranscript(opening) : rewritten });
    const shown = held.transcript;
    const last = shown?.rows.at(-1)?.message;
    if (
      shown &&
      last &&
      rows.some(({ message }) => messageRowKey(message) === messageRowKey(last))
    ) {
      setResumed({ historyId, readingId: shown.readingId });
    }
  }
  return held.transcript ?? { rows, historyId, hasEarlier, readingId };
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
