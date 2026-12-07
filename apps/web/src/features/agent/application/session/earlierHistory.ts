import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { reduceDurableItem } from "@/features/agent/application/fold/reducer";
import { foldRunSnapshot } from "@/features/agent/application/fold/runSnapshot";
import { type AgentHistoryPage } from "@/features/agent/application/runtimeGateway";
import {
  EMPTY_AGENT_SESSION_VIEW,
  type AgentSessionView,
  type Message,
} from "@/features/agent/public/sessionView";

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
    const page = await agent.runtime.loadSessionHistoryPage(sessionId, beforeItems, signal);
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
  let earlier = EMPTY_AGENT_SESSION_VIEW;
  for (const run of page.runs) {
    if (!view.runsById.has(run.id)) earlier = foldRunSnapshot(earlier, run);
  }
  earlier = { ...earlier, runsById: new Map([...earlier.runsById, ...view.runsById]) };
  for (const item of page.items) {
    if (!currentItems.has(item.id)) earlier = reduceDurableItem(earlier, item);
  }
  return {
    ...view,
    beforeItems: page.beforeItems ?? null,
    runsById: earlier.runsById,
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
