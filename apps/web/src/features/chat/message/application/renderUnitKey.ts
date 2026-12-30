import type { MessageRenderUnit } from "@/features/agent/public/messagePresentation";

/** Calls that join a line do not change its identity. */
export function renderUnitKey(messageId: string, unit: MessageRenderUnit): string {
  if (unit.kind === "toolGroup") return `${messageId}:t:${unit.tools[0]!.id}`;
  const { block, index } = unit;
  if (block.kind === "tool" || block.kind === "question") return `${messageId}:t:${block.itemId}`;
  return `${messageId}:b:${index}`;
}
