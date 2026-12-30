import type { Request } from "@flame/runtime-client/wire";
import type { ContentBlock } from "@/features/agent/public/contentBlock";
import type { Message, ToolCall } from "@/features/agent/public/sessionView";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import type { MessageActionMaterialization } from "@/features/chat/message-actions/public/messageActions";
import { builtinToolName } from "@/features/agent/public/messagePresentation";
import { agentRunIsFinished } from "@/features/agent/public/runPresentation";

/** What a message tells. A call whose outcome stands elsewhere is only told when it went wrong. */
export function narratedBlocks(
  blocks: ContentBlock[],
  toolCalls: Record<string, ToolCall>,
  standing: (toolName: string) => boolean,
): ContentBlock[] {
  return blocks.filter((block) => {
    if (block.kind !== "tool") return true;
    const tool = toolCalls[block.itemId];
    if (!tool || tool.approvalDecision !== undefined) return true;
    if (tool.status !== "ok" && tool.status !== "running") return true;
    const builtin = builtinToolName(tool);
    return builtin === undefined || !standing(builtin);
  });
}

/** What a Run said, did or had to shorten on the way to its answer. */
export function isStep({ role, phase, runId }: Message): boolean {
  return runId !== null && (role === "system" || (role === "assistant" && phase === "commentary"));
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
      return block.status === "running";
    case "tool":
      return awaiting.has(block.itemId);
    case "question":
      return !block.body.resolution;
    default:
      return false;
  }
}
