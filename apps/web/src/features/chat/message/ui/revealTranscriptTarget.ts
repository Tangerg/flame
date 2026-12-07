import type { ReadingListHandle } from "@flame/ui";
import { isConcealed } from "@flame/ui";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import {
  TRANSCRIPT_MESSAGE_ITEM,
  TRANSCRIPT_SESSION,
  TRANSCRIPT_TOOL_ITEM,
  type TranscriptSource,
} from "@/ui/agent/transcript-source";
import { BLOCK_ANCHOR_ATTR, interruptBlockAnchor } from "../application/renderUnitAnchor";

export function transcriptInterruptMessageId(rows: readonly TranscriptRow[], itemId: string) {
  return rows.find(({ message }) =>
    message.blocks.some(
      (block) =>
        (block.kind === "approval" || block.kind === "question") && block.itemId === itemId,
    ),
  )?.message.id;
}

export function revealTranscriptInterrupt(
  list: ReadingListHandle,
  messageId: string,
  itemId: string,
  signal: AbortSignal,
) {
  const anchor = CSS.escape(interruptBlockAnchor(messageId, itemId));
  return revealTranscriptTarget(
    list,
    messageId,
    `[${BLOCK_ANCHOR_ATTR}="${anchor}"] [data-chrome-focus]`,
    signal,
  );
}

export function revealTranscriptRunOutcome(
  list: ReadingListHandle,
  messageId: string,
  runId: string,
  signal: AbortSignal,
) {
  return revealTranscriptTarget(
    list,
    messageId,
    `[data-slot="run-outcome"][data-run-id="${CSS.escape(runId)}"]`,
    signal,
  );
}

export function transcriptRunResultMessageId(rows: readonly TranscriptRow[], runId: string) {
  return rows.findLast(
    ({ message }) =>
      message.runId === runId &&
      message.role === "assistant" &&
      message.blocks.some((block) => block.kind === "text" || block.kind === "tool"),
  )?.message.id;
}

export function revealTranscriptRunResult(
  list: ReadingListHandle,
  messageId: string,
  signal: AbortSignal,
) {
  return revealTranscriptTarget(
    list,
    messageId,
    `[data-transcript-message-id="${CSS.escape(messageId)}"]`,
    signal,
  );
}

export function transcriptSourceMessageId(
  rows: readonly TranscriptRow[],
  { kind, itemId }: TranscriptSource,
) {
  return rows.find(({ message }) =>
    kind === "message"
      ? (message.role === "user" && message.id === itemId) ||
        message.blocks.some((block) => block.kind === "text" && block.itemId === itemId)
      : message.blocks.some((block) => block.kind === "tool" && block.itemId === itemId),
  )?.message.id;
}

export function revealTranscriptSource(
  list: ReadingListHandle,
  messageId: string,
  source: TranscriptSource,
  signal: AbortSignal,
) {
  const id = CSS.escape(source.itemId);
  const selector =
    source.kind === "tool"
      ? `[${TRANSCRIPT_TOOL_ITEM}="${id}"] [data-slot="agent-activity-trigger"]`
      : `[${TRANSCRIPT_MESSAGE_ITEM}="${id}"]`;
  return revealTranscriptTarget(
    list,
    messageId,
    selector,
    signal,
    source.kind === "message" ? `[${TRANSCRIPT_SESSION}]` : undefined,
  );
}

async function revealTranscriptTarget(
  list: ReadingListHandle,
  messageId: string,
  selector: string,
  signal: AbortSignal,
  focusAncestor?: string,
) {
  await list.scrollToKey({ key: messageId, animated: false, viewOffset: 24 });
  if (signal.aborted) return false;
  const target = list.getScrollableNode()?.querySelector<HTMLElement>(selector);
  if (!target || isConcealed(target)) return false;
  target.scrollIntoView({ block: "nearest", inline: "nearest" });
  const focus = focusAncestor ? target.closest<HTMLElement>(focusAncestor) : target;
  if (!focus) return false;
  focus.focus({ preventScroll: true });
  return focus.ownerDocument.activeElement === focus;
}
