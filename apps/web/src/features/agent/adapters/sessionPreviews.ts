import type { PreviewDelta, PreviewEnd } from "@flame/runtime-client";
import type { Message } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";

interface Draft {
  readonly id: string;
  readonly runId: string;
  readonly itemId: string;
  readonly previewId: string;
  readonly channel: PreviewDelta["channel"];
  readonly block: number;
  bytes: bigint;
  text: string;
  frozen: boolean;
}

export class SessionPreviews {
  readonly #drafts = new Map<string, Draft>();
  readonly #utf8 = new TextEncoder();

  append(delta: PreviewDelta) {
    const { previewId, runId, itemId, block, channel, offset, text } = delta;
    const id = tupleKey(previewId, String(block), channel);
    const draft = this.#drafts.get(id) ?? {
      id,
      runId,
      itemId,
      previewId,
      channel,
      block,
      bytes: 0n,
      text: "",
      frozen: false,
    };
    if (draft.frozen) return;
    this.#drafts.set(id, draft);
    if (draft.runId !== runId || draft.itemId !== itemId || String(draft.bytes) !== offset) {
      draft.frozen = true;
      return;
    }
    draft.text += text;
    draft.bytes += BigInt(this.#utf8.encode(text).byteLength);
  }

  end({ previewId, itemId }: PreviewEnd) {
    for (const draft of this.#drafts.values()) {
      if (draft.previewId === previewId && draft.itemId === itemId) this.#drafts.delete(draft.id);
    }
  }

  messages(sessionId: string, historyId: string): Message[] {
    const messages: Message[] = [];
    for (const { id, text, itemId, runId, block, channel } of this.#drafts.values()) {
      if (!text) continue;
      messages.push({
        id: `preview:${id}`,
        runId,
        previewItemId: itemId,
        role: "assistant",
        phase: "commentary",
        blocks: [
          {
            kind: "text",
            text,
            status: "running",
            assistant:
              channel === "text" ? { sessionId, historyId, runId, itemId, block } : undefined,
          },
        ],
      });
    }
    return messages;
  }
}
