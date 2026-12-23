import type { PreviewDelta, PreviewEnd } from "@flame/runtime-client";
import { assistantTurn } from "@/features/agent/application/session/sessionSnapshot";
import type { AgentSessionView, Message } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";

export interface SessionPreview {
  readonly runId: string;
  readonly itemId: string;
  readonly block: number;
  readonly channel: PreviewDelta["channel"];
  readonly text: string;
}

interface Draft extends SessionPreview {
  readonly previewId: string;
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
      runId,
      itemId,
      previewId,
      block,
      channel,
      bytes: 0n,
      text: "",
      frozen: false,
    };
    if (draft.frozen) return false;
    this.#drafts.set(id, draft);
    if (draft.runId !== runId || draft.itemId !== itemId || String(draft.bytes) !== offset) {
      draft.frozen = true;
      return false;
    }
    draft.text += text;
    draft.bytes += BigInt(this.#utf8.encode(text).byteLength);
    return true;
  }

  end({ previewId, itemId }: PreviewEnd) {
    for (const [id, draft] of this.#drafts) {
      if (draft.previewId === previewId && draft.itemId === itemId) this.#drafts.delete(id);
    }
  }

  prune(view: AgentSessionView) {
    for (const [id, draft] of this.#drafts) {
      if (superseded(view, draft)) this.#drafts.delete(id);
    }
  }

  snapshot(): SessionPreview[] {
    return Array.from(this.#drafts.values(), ({ itemId, runId, block, channel, text }) => ({
      itemId,
      runId,
      block,
      channel,
      text,
    }));
  }
}

function superseded(view: AgentSessionView, draft: SessionPreview): boolean {
  if (view.runsById.get(draft.runId)?.status === "finished") return true;
  const tool = view.toolCalls[draft.itemId];
  if (tool) return tool.status !== "running";
  return view.messages.some((message) =>
    message.blocks.some((block) => "itemId" in block && block.itemId === draft.itemId),
  );
}

// Preview bytes belong to this watch only. Never persist them as transcript
// items or send a tool's stdout through the assistant message renderer.
export function withSessionPreviews(view: AgentSessionView, previews: readonly SessionPreview[]) {
  if (!previews.length) return view;
  let tools: AgentSessionView["toolCalls"] | undefined;
  const messages = new Map<string, Message>();
  for (const draft of previews) {
    const { itemId, runId, block, channel, text } = draft;
    const run = view.runsById.get(runId);
    if (!text || run?.status !== "running" || superseded(view, draft)) continue;
    if (channel === "stdout" || channel === "stderr") {
      const tool = view.toolCalls[itemId];
      if (tool && tool.runId === runId) {
        tools ??= { ...view.toolCalls };
        tools[itemId] = { ...tool, result: text };
      }
      continue;
    }
    let message = messages.get(itemId);
    if (!message) {
      message = assistantTurn(itemId, runId, []);
      messages.set(itemId, message);
    }
    if (channel === "summary") {
      message.blocks.unshift({
        kind: "reasoning",
        itemId,
        text,
        status: "running",
        startedAt: run.createdAt,
      });
    } else {
      message.blocks.push({
        kind: "text",
        itemId,
        text,
        status: "running",
        assistant: view.historyId
          ? { sessionId: run.sessionId, historyId: view.historyId, runId, itemId, block }
          : undefined,
      });
    }
  }
  if (!tools && !messages.size) return view;
  return {
    ...view,
    messages: messages.size ? [...view.messages, ...messages.values()] : view.messages,
    toolCalls: tools ?? view.toolCalls,
  };
}
