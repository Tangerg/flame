import type { ContentBlock } from "@/features/agent/public/contentBlock";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { isQuestionTool } from "@/features/agent/domain/toolCategory";

/**
 * Where a call shows. Calls in a row share a line, unless one keeps a line to itself or
 * stands in the conversation as a block, with or without its result.
 */
export type ToolPlacement = "shared" | "alone" | "block" | "inline";

export type MessageRenderUnit =
  | { kind: "block"; block: ContentBlock; index: number; inlineResult?: true }
  | { kind: "toolGroup"; tools: ToolCall[]; alone?: true };

export function planRenderUnits(
  blocks: ContentBlock[],
  toolCalls: Record<string, ToolCall>,
  placementOf: (tool: ToolCall) => ToolPlacement = () => "shared",
): MessageRenderUnit[] {
  // The call of an MCP server goes on after its question, so it is told apart.
  const hasQuestion = blocks.some((block) => block.kind === "question" && !block.body.asker);
  const units: MessageRenderUnit[] = [];
  blocks.forEach((block, index) => {
    // It stands at the composer until it is answered.
    if (block.kind === "question" && !block.body.resolution) return;
    const tool = block.kind === "tool" ? toolCalls[block.itemId] : undefined;
    if (!tool) {
      units.push({ kind: "block", block, index });
      return;
    }
    const toldByQuestion = hasQuestion && isQuestionTool(tool);
    if (toldByQuestion && tool.status !== "err" && tool.status !== "denied") return;
    const placement = placementOf(tool);
    const last = units.at(-1);
    if (placement === "alone") {
      units.push({ kind: "toolGroup", tools: [tool], alone: true });
    } else if (placement !== "shared") {
      units.push({
        kind: "block",
        block,
        index,
        ...(placement === "inline" ? { inlineResult: true } : {}),
      });
    } else if (last?.kind === "toolGroup" && !last.alone) {
      last.tools.push(tool);
    } else {
      units.push({ kind: "toolGroup", tools: [tool] });
    }
  });
  return units;
}
