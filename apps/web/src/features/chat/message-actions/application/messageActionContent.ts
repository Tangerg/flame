import type { AgentInput, AgentInputPart } from "@/features/agent/public/input";
import type { Message } from "@/features/agent/public/sessionView";

export function messageDraftContent(message: Message): AgentInput {
  const parts: AgentInputPart[] = [];
  for (const block of message.blocks) {
    switch (block.kind) {
      case "text":
      case "reasoning":
        if (block.text) parts.push({ kind: "text", text: block.text });
        break;
      case "image":
        parts.push({ kind: "image", mime: block.mime, data: block.data });
        break;
      case "reference":
        parts.push({ kind: "reference", label: block.label, text: block.text });
        break;
    }
  }
  return { parts };
}

export function messageHasDraftContent(message: Message): boolean {
  return messageDraftContent(message).parts.length > 0;
}
