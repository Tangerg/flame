import type { Message } from "@/features/agent/public/sessionView";

/**
 * A message copies as its own source: Markdown for a reply, the typed text for a prompt.
 * Rendered plain text comes from selecting it, which the Markdown copy owner handles.
 */
export function messageCopyText(msg: Message): string {
  return msg.blocks
    .flatMap((block) => (block.kind === "text" && block.text ? [block.text] : []))
    .join("\n\n");
}
