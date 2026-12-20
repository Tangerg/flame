import type { Request } from "@flame/runtime-client/wire";
import { type ContentBlock } from "@/features/agent/public/contentBlock";
import { type Message, type ToolCall } from "@/features/agent/public/sessionView";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { type MessageActionMaterialization } from "@/features/chat/message-actions/public/messageActions";
import {
  builtinToolName,
  planRenderUnits,
  type MessageRenderUnit,
  type ToolResultPlacement,
} from "@/features/agent/public/messagePresentation";
import { agentRunIsFinished } from "@/features/agent/public/runPresentation";
export function narratedBlocks(
  blocks: ContentBlock[],
  toolCalls: Record<string, ToolCall>,
  standing: (toolName: string) => boolean,
): ContentBlock[] {
  return blocks.filter((block) => {
    if (block.kind !== "tool") return true;
    const tool = toolCalls[block.itemId];
    if (tool?.status !== "ok" || tool.approvalDecision !== undefined) return true;
    const builtin = builtinToolName(tool);
    return builtin === undefined || !standing(builtin);
  });
}

export function messageBlockRenderUnits(
  blocks: ContentBlock[],
  toolCalls: Record<string, ToolCall>,
  awaiting: ReadonlyMap<string, Request>,
  answerFollows = false,
  delegating?: ReadonlySet<string>,
  toolResultPlacement?: (tool: ToolCall) => ToolResultPlacement | undefined,
): MessageRenderUnit[] {
  const lastIndex = blocks.length - 1;
  return planRenderUnits(
    blocks,
    toolCalls,
    awaiting,
    answerFollows,
    delegating,
    toolResultPlacement,
  ).map((unit) => {
    if (unit.kind !== "block") return unit;
    const { block, index } = unit;
    if (block.kind === "text" && block.status === "running" && index !== lastIndex) {
      return { ...unit, block: { ...block, status: "complete" } };
    }
    return unit;
  });
}

export function finalAnswerFollows(message: Message, next?: Message): boolean {
  return (
    message.role === "assistant" &&
    message.phase === "commentary" &&
    message.runId !== null &&
    next?.role === "assistant" &&
    next.phase === "final" &&
    next.runId === message.runId
  );
}

export function messageActionMaterialization(row: TranscriptRow): MessageActionMaterialization {
  if (
    row.message.role === "assistant" &&
    (row.runOwner.kind !== "owned" || row.runOwner.status !== "finished")
  ) {
    return "active";
  }

  for (const block of row.message.blocks) {
    if (blockOwnsActiveMaterial(block, row.facts.awaiting)) return "active";
    if (block.kind !== "tool") continue;
    if (row.facts.toolCalls[block.itemId]?.status === "running") return "active";
  }

  for (const narratives of Object.values(row.facts.delegatedRuns)) {
    if (narratives.some(({ run }) => !agentRunIsFinished(run))) return "active";
  }

  return "settled";
}

function blockOwnsActiveMaterial(
  block: ContentBlock,
  awaiting: ReadonlyMap<string, Request>,
): boolean {
  switch (block.kind) {
    case "text":
    case "reasoning":
      return block.status === "running";
    case "tool":
      return awaiting.has(block.itemId);
    case "question":
      return (
        block.status === "running" || (block.itemId !== undefined && awaiting.has(block.itemId))
      );
    default:
      return false;
  }
}
