import { projectHistory } from "./sessionSnapshot";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type AgentHistoryPage } from "@/features/agent/application/runtimeGateway";
import { type AgentSessionView, type Message } from "@/features/agent/public/sessionView";

export interface EarlierHistoryRead {
  signal?: AbortSignal;
  continueReading?: () => boolean;
}

export async function loadEarlierSessionHistory(
  agent: AgentDependencies,
  sessionId: string,
  { signal, continueReading }: EarlierHistoryRead = {},
): Promise<void> {
  let entry = agent.view.getSession(sessionId);
  if (!entry) return;
  const { viewEpoch } = entry;
  while (entry?.viewEpoch === viewEpoch && entry.view.beforeItems && !signal?.aborted) {
    const { beforeItems } = entry.view;
    if (!entry.view.historyId) return;
    const page = await agent.runtime.loadSessionHistoryPage(
      sessionId,
      entry.view.historyId,
      beforeItems,
      signal,
    );
    if (signal?.aborted) return;
    if (page.beforeItems === beforeItems)
      throw new Error("Session history page repeated its cursor");
    agent.view.commitEarlierHistory(sessionId, { beforeItems, viewEpoch }, page);
    if (!continueReading?.()) return;
    entry = agent.view.getSession(sessionId);
  }
}

export function prependEarlierHistory(
  view: AgentSessionView,
  page: AgentHistoryPage,
): AgentSessionView {
  const currentItems = new Set<string>();
  for (const message of view.messages) {
    currentItems.add(message.id);
    for (const block of message.blocks) {
      if ("itemId" in block && block.itemId) currentItems.add(block.itemId);
    }
  }
  const earlier = projectHistory(
    {
      ...page,
      items: page.items.filter((item) => !currentItems.has(item.id)),
      runs: page.runs.filter((run) => !view.runsById.has(run.id)),
    },
    null,
  );
  return {
    ...view,
    beforeItems: page.beforeItems ?? null,
    runsById: new Map([...earlier.runsById, ...view.runsById]),
    messages: joinEarlierTurns(earlier, view.messages),
    toolCalls: { ...earlier.toolCalls, ...view.toolCalls },
  };
}

function joinEarlierTurns(earlier: AgentSessionView, current: Message[]): Message[] {
  const firstCurrentByRun = new Map<string, Message>();
  for (const message of current) {
    if (message.runId && !firstCurrentByRun.has(message.runId))
      firstCurrentByRun.set(message.runId, message);
  }
  const joined = new Map<string, Message>();
  const prefix = earlier.messages.filter((message) => {
    const runId = message.runId;
    if (!runId || earlier.assistantTurnByRunId[runId] !== message.id) return true;
    const next = firstCurrentByRun.get(runId);
    if (next?.role !== "assistant" || next.phase !== "commentary") return true;
    joined.set(next.id, {
      ...next,
      createdAt: message.createdAt,
      blocks: [...message.blocks, ...next.blocks],
    });
    return false;
  });
  return [...prefix, ...current.map((message) => joined.get(message.id) ?? message)];
}
