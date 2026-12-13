import type { ItemDelta } from "@flame/runtime-client";
import { type AgentItem } from "@/features/agent/public/events";
import { type AgentSessionView, type Message } from "@/features/agent/public/sessionView";
import { type ContentBlock } from "@/features/agent/public/contentBlock";
import { blockStatus } from "@/features/agent/application/fold/projections";
import {
  appendToTurn,
  appendUserMessage,
  foldCompaction,
  foldQuestion,
  foldReasoning,
  foldAgentMessage,
  patchRunBlock,
  updateTool,
  writeToolCall,
} from "@/features/agent/application/fold/fold";
import { type AgentFoldSource } from "@/features/agent/application/fold/source";
function assertItemSource(item: AgentItem, source: AgentFoldSource): void {
  if (item.runId !== source.runId) {
    throw new Error(
      `agent.fold.itemSourceMismatch:type=${item.type};item=${item.id};itemRun=${item.runId};eventRun=${source.runId}`,
    );
  }
}

export function onItemStarted(
  state: AgentSessionView,
  item: AgentItem,
  source: AgentFoldSource,
): AgentSessionView {
  assertItemSource(item, source);
  return foldItem(state, item, source);
}

interface ProjectedItemIdentity {
  type: AgentItem["type"];
  runId: string | null;
}

// The Item type each block kind is folded from; compaction and reference
// blocks belong to their message rather than an Item of their own.
const BLOCK_ITEM_TYPES: Partial<Record<ContentBlock["kind"], AgentItem["type"]>> = {
  text: "agentMessage",
  image: "agentMessage",
  reasoning: "reasoning",
  tool: "toolCall",
  question: "question",
};

function blockItemType(block: ContentBlock, itemId: string): AgentItem["type"] | undefined {
  return "itemId" in block && block.itemId === itemId ? BLOCK_ITEM_TYPES[block.kind] : undefined;
}

function messageItemType(message: Message): AgentItem["type"] | undefined {
  if (message.role === "user") return "userMessage";
  return message.blocks.some((block) => block.kind === "compaction") ? "compaction" : undefined;
}

function projectedIdentities(state: AgentSessionView, itemId: string): ProjectedItemIdentity[] {
  const identities: ProjectedItemIdentity[] = [];
  const tool = state.toolCalls[itemId];
  if (tool) identities.push({ type: "toolCall", runId: tool.runId });
  for (const message of state.messages) {
    const own = message.id === itemId ? messageItemType(message) : undefined;
    if (own) identities.push({ type: own, runId: message.runId });
    for (const block of message.blocks) {
      const type = blockItemType(block, itemId);
      if (type) identities.push({ type, runId: message.runId });
    }
  }
  return identities;
}

export function assertItemProjectionIdentity(
  state: AgentSessionView,
  item: Pick<AgentItem, "id" | "runId" | "type">,
): boolean {
  const identities = projectedIdentities(state, item.id);
  for (const identity of identities) {
    if (identity.type !== item.type || (identity.runId !== null && identity.runId !== item.runId)) {
      throw new Error(
        `agent.fold.itemIdentityConflict:item=${item.id};itemType=${item.type};itemRun=${item.runId};existingType=${identity.type};existingRun=${identity.runId ?? "unbound"}`,
      );
    }
  }
  return identities.length > 0;
}

export function onItemDelta(
  state: AgentSessionView,
  itemId: string,
  delta: ItemDelta,
  source: AgentFoldSource,
): AgentSessionView {
  switch (delta.type) {
    case "content":
      return patchRunBlock(
        state,
        source.runId,
        (block) => block.kind === "text" && block.itemId === itemId && block.status === "running",
        (block) => (block.kind === "text" ? { ...block, text: block.text + delta.text } : block),
      );
    case "reasoning":
      return patchRunBlock(
        state,
        source.runId,
        (block) =>
          block.kind === "reasoning" && block.itemId === itemId && block.status === "running",
        (block) =>
          block.kind === "reasoning" ? { ...block, text: block.text + delta.text } : block,
      );
    case "toolArguments": {
      const tool = state.toolCalls[itemId];
      if (!tool || tool.runId !== source.runId || tool.status !== "running") return state;
      return updateTool(state, source.runId, itemId, (tool) => ({
        ...tool,
        args: tool.args + delta.argumentsTextDelta,
      }));
    }
    case "toolOutput": {
      const tool = state.toolCalls[itemId];
      if (!tool || tool.runId !== source.runId || tool.status !== "running") return state;
      return updateTool(state, source.runId, itemId, (tool) => ({
        ...tool,
        result: (tool.result ?? "") + delta.text,
      }));
    }
  }
}

export function onItemCompleted(
  state: AgentSessionView,
  item: AgentItem,
  source: AgentFoldSource,
): AgentSessionView {
  assertItemSource(item, source);
  if (item.status === "running") {
    throw new Error(
      `agent.fold.itemCompletedRequiresTerminalStatus:item=${item.id};run=${item.runId};status=${item.status}`,
    );
  }
  return foldItem(state, item, source);
}

function foldItem(
  state: AgentSessionView,
  item: AgentItem,
  source: AgentFoldSource,
): AgentSessionView {
  const present = assertItemProjectionIdentity(state, item);
  if (present && item.status === "running") {
    if (item.type !== "toolCall") return state;
    const existing = state.toolCalls[item.id];
    if (existing && existing.status !== "running") return state;
  }
  switch (item.type) {
    case "userMessage":
      return appendUserMessage(state, item);
    case "agentMessage":
      return foldAgentMessage(state, item, blockStatus(item.status));
    case "reasoning":
      return foldReasoning(state, item, blockStatus(item.status));
    case "toolCall": {
      const positioned = present
        ? state
        : appendToTurn(
            state,
            item.runId,
            item.id,
            { kind: "tool", itemId: item.id },
            item.startedAt,
          );
      return writeToolCall(positioned, item, source);
    }
    case "question":
      return foldQuestion(state, item, blockStatus(item.status));
    case "compaction":
      return foldCompaction(state, item);
  }
}
