import type { PreviewDelta, PreviewEnd } from "@flame/runtime-client";
import { assistantTurn } from "@/features/agent/application/session/sessionSnapshot";
import type { AgentSessionView, Message } from "@/features/agent/public/sessionView";

export interface SessionPreview {
  readonly runId: string;
  readonly itemId: string;
  readonly channel: PreviewDelta["channel"];
  readonly text: string;
}

interface Draft extends SessionPreview {
  bytes: bigint;
  text: string;
  frozen: boolean;
}

export class SessionPreviews {
  readonly #drafts = new Map<string, Draft>();
  readonly #utf8 = new TextEncoder();

  append({ previewId, runId, itemId, channel, offset, text }: PreviewDelta) {
    const draft = this.#drafts.get(previewId) ?? {
      runId,
      itemId,
      channel,
      bytes: 0n,
      text: "",
      frozen: false,
    };
    if (draft.frozen) return false;
    this.#drafts.set(previewId, draft);
    if (String(draft.bytes) !== offset) {
      draft.frozen = true;
      return false;
    }
    draft.text += text;
    draft.bytes += BigInt(this.#utf8.encode(text).byteLength);
    return true;
  }

  end({ previewId }: PreviewEnd) {
    this.#drafts.delete(previewId);
  }

  prune(view: AgentSessionView) {
    for (const [id, draft] of this.#drafts) {
      if (superseded(view, draft)) this.#drafts.delete(id);
    }
  }

  snapshot(): SessionPreview[] {
    return Array.from(this.#drafts.values(), ({ itemId, runId, channel, text }) => ({
      itemId,
      runId,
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

// Never persist preview bytes as transcript items or send a tool's stdout
// through the assistant message renderer.
export function withSessionPreviews(view: AgentSessionView, previews: readonly SessionPreview[]) {
  if (!previews.length) return view;
  let tools: AgentSessionView["toolCalls"] | undefined;
  const messages = new Map<string, Message>();
  for (const draft of previews) {
    const { itemId, runId, channel, text } = draft;
    const run = view.runsById.get(runId);
    if (!text || run?.status !== "running" || superseded(view, draft)) continue;
    if (channel === "output") {
      const tool = view.toolCalls[itemId];
      if (tool && tool.runId === runId) {
        tools ??= { ...view.toolCalls };
        tools[itemId] = { ...tool, result: text };
      }
      continue;
    }
    const assistant = view.session
      ? { sessionId: run.sessionId, historyId: view.session.historyId, runId, itemId, block: 0 }
      : undefined;
    messages.set(
      itemId,
      assistantTurn(itemId, runId, [{ kind: "text", itemId, text, status: "running", assistant }]),
    );
  }
  if (!tools && !messages.size) return view;
  return {
    ...view,
    messages: messages.size ? [...view.messages, ...messages.values()] : view.messages,
    toolCalls: tools ?? view.toolCalls,
  };
}
