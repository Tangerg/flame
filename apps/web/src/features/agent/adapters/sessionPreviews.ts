import type { PreviewDelta, PreviewEnd } from "@flame/runtime-client";
import { assistantTurn } from "@/features/agent/application/session/sessionSnapshot";
import type { AgentSessionView, Message } from "@/features/agent/public/sessionView";
import type { LiveText } from "@/lib/liveText";

/** What a Run is writing now, until the history has it. */
export interface SessionPreview {
  readonly runId: string;
  readonly itemId: string;
  readonly channel: PreviewDelta["channel"];
  readonly text: LiveText;
}

class IncomingText implements LiveText {
  readonly #readers = new Set<() => void>();
  #received = "";
  #told = "";

  append(text: string) {
    this.#received += text;
  }

  read() {
    return this.#told;
  }

  subscribe(changed: () => void) {
    this.#readers.add(changed);
    return () => {
      this.#readers.delete(changed);
    };
  }

  tell() {
    if (this.#told === this.#received) return;
    this.#told = this.#received;
    for (const changed of this.#readers) {
      changed();
    }
  }
}

interface Draft extends SessionPreview {
  readonly text: IncomingText;
  bytes: bigint;
  frozen: boolean;
}

export class SessionPreviews {
  readonly #drafts = new Map<string, Draft>();
  readonly #utf8 = new TextEncoder();
  #published: readonly SessionPreview[] = [];

  append({ previewId, runId, itemId, channel, offset, text }: PreviewDelta) {
    const draft = this.#drafts.get(previewId) ?? {
      runId,
      itemId,
      channel,
      text: new IncomingText(),
      bytes: 0n,
      frozen: false,
    };
    if (draft.frozen) return false;
    this.#drafts.set(previewId, draft);
    if (String(draft.bytes) !== offset) {
      draft.frozen = true;
      return false;
    }
    draft.text.append(text);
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

  /**
   * Tells the readers of each text what has come for it. The list is the same one until a text
   * begins or ends, so that nothing else follows what is written.
   */
  publish(): readonly SessionPreview[] {
    for (const { text } of this.#drafts.values()) {
      text.tell();
    }
    const drafts = Array.from(this.#drafts.values()).filter(({ text }) => text.read() !== "");
    const last = this.#published;
    if (drafts.length !== last.length || drafts.some((draft, index) => draft !== last[index])) {
      this.#published = drafts;
    }
    return this.#published;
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
    if (run?.status !== "running" || superseded(view, draft)) continue;
    if (channel === "output") {
      const tool = view.toolCalls[itemId];
      if (tool && tool.runId === runId) {
        tools ??= { ...view.toolCalls };
        tools[itemId] = { ...tool, output: text };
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
