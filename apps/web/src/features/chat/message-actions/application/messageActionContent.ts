import type { InputBlock } from "@flame/runtime-client/wire";
import type { Message } from "@/features/agent/public/sessionView";

export function messageDraftContent(message: Message): InputBlock[] {
  const parts: InputBlock[] = [];
  for (const block of message.blocks) {
    switch (block.kind) {
      case "text":
      case "reasoning":
        if (block.text) parts.push({ type: "text", text: block.text });
        break;
      case "image":
        parts.push({ type: "image", mime: block.mime, data: block.data });
        break;
      case "reference":
        parts.push({ type: "reference", label: block.label, text: block.text });
        break;
    }
  }
  return parts;
}

export function messageHasDraftContent(message: Message): boolean {
  return messageDraftContent(message).length > 0;
}
