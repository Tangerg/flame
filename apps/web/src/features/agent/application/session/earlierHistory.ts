import { type AgentDependencies } from "@/features/agent/application/agentDependencies";

export interface EarlierHistoryRead {
  signal?: AbortSignal;
  continueReading?: () => boolean;
}

export async function loadEarlierSessionHistory(
  { view }: AgentDependencies,
  sessionId: string,
  { signal, continueReading }: EarlierHistoryRead = {},
): Promise<void> {
  const viewEpoch = view.getSession(sessionId)?.viewEpoch;
  do {
    const entry = view.getSession(sessionId);
    if (signal?.aborted || entry?.viewEpoch !== viewEpoch || !entry?.view.beforeItems) return;
    if (!entry.actions) throw new Error("the session is not observed");
    await entry.actions.loadEarlier(signal);
  } while (continueReading?.());
}
