import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";
import { type Message } from "@/features/agent/public/sessionView";
import { loadEarlierSessionHistory } from "@/features/agent/application/session/earlierHistory";

import { type TranscriptRow } from "@/features/agent/application/conversation/transcriptRows";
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

export function useEarlierHistoryCursor(): string | null {
  return useAgentDependencies().view.useEarlierHistoryCursor();
}

export function useLoadEarlierSessionHistory(sessionId: string) {
  const agent = useAgentDependencies();
  return useCallback(
    (signal: AbortSignal) => loadEarlierSessionHistory(agent, sessionId, signal),
    [agent, sessionId],
  );
}
