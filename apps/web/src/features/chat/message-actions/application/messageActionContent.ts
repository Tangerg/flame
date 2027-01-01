import type { DraftPart } from "@/features/agent/public/contentBlock";
import type { Message } from "@/features/agent/public/sessionView";

export function messageDraftContent(message: Message): DraftPart[] {
  const parts: DraftPart[] = [];
  for (const block of message.blocks) {
    switch (block.kind) {
      case "text":
        if (block.status !== "running" && block.text) {
          parts.push({ kind: "text", text: block.text });
        }
        break;
      case "image":
        parts.push({ kind: "image", mime: block.mime, data: block.data, label: block.label });
        break;
      case "attachment": {
        const { itemId: _itemId, ...file } = block;
        parts.push(file);
        break;
      }
      case "reference":
        parts.push({ kind: "reference", label: block.label, text: block.text });
        break;
      // Nobody wrote a tool call, a question or a compaction, and a restricted part cannot be read.
      default:
        break;
    }
  }
  return parts;
}

export function messageHasDraftContent(message: Message): boolean {
  return messageDraftContent(message).length > 0;
}
