import type { ReadingListHandle } from "@flame/ui";
import { isConcealed } from "@flame/ui";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { messageRowKey } from "@/features/agent/public/sessionView";
import {
  TRANSCRIPT_MESSAGE_ITEM,
  TRANSCRIPT_SESSION,
  TRANSCRIPT_TOOL_ITEM,
  type TranscriptSource,
} from "@/ui/agent/transcript-source";
import { BLOCK_ANCHOR_ATTR, itemBlockAnchor } from "../application/renderUnitAnchor";

export function transcriptInterruptMessageId(rows: readonly TranscriptRow[], itemId: string) {
  return rows.find(({ message }) =>
    message.blocks.some(
      (block) => (block.kind === "tool" || block.kind === "question") && block.itemId === itemId,
    ),
  )?.message.id;
}

function requestOffset(viewport: HTMLElement, target: HTMLElement) {
  const bounds = viewport.getBoundingClientRect();
  const rect = target.getBoundingClientRect();
  const padding = getComputedStyle(viewport);
  const start = bounds.top + (parseFloat(padding.scrollPaddingTop) || 0);
  const end = bounds.bottom - (parseFloat(padding.scrollPaddingBottom) || 0);
  const above = rect.top - start;
  const delta = above < 0 || rect.height > end - start ? above : Math.max(0, rect.bottom - end);
  return Math.max(
    0,
    Math.min(viewport.scrollTop + delta, viewport.scrollHeight - viewport.clientHeight),
  );
}

export async function revealTranscriptInterrupt(
  list: ReadingListHandle,
  messageId: string,
  itemId: string,
  signal: AbortSignal,
  allowMotion: boolean,
) {
  const anchor = CSS.escape(itemBlockAnchor(messageId, itemId));
  const selector = `[${BLOCK_ANCHOR_ATTR}="${anchor}"] [data-chrome-focus]`;
  const viewport = list.getScrollableNode();
  const target = viewport?.querySelector<HTMLElement>(selector);
  if (!viewport || !target || isConcealed(target))
    return revealTranscriptTarget(list, messageId, selector, signal);

  // An approval may follow a long answer in the same row. Move to the
  // request itself, without first showing the start of the answer.
  const offset = requestOffset(viewport, target);
  const distance = Math.abs(offset - viewport.scrollTop);
  const focus = viewport.ownerDocument.activeElement;
  if (distance > 1)
    await list.scrollToOffset({
      offset,
      animated: allowMotion && distance <= viewport.clientHeight,
    });
  if (signal.aborted || !target.isConnected || isConcealed(target)) return false;
  // The Dock can reflow during the jump. Recheck the actual request before
  // focusing it so a wheel or touch interruption stays where the reader left it.
  if (distance > 1 && Math.abs(viewport.scrollTop - requestOffset(viewport, target)) > 1)
    return true;
  const active = viewport.ownerDocument.activeElement;
  if (active !== focus && active !== viewport) return true;
  target.focus({ preventScroll: true });
  return viewport.ownerDocument.activeElement === target;
}

export function revealTranscriptRunOutcome(
  list: ReadingListHandle,
  rowKey: string,
  runId: string,
  signal: AbortSignal,
) {
  return revealTranscriptTarget(
    list,
    rowKey,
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

export function transcriptSourceRowKey(
  rows: readonly TranscriptRow[],
  { kind, itemId }: TranscriptSource,
) {
  const row = rows.find(({ message }) =>
    kind === "message"
      ? (message.role === "user" && message.id === itemId) ||
        message.blocks.some((block) => block.kind === "text" && block.itemId === itemId)
      : message.blocks.some((block) => block.kind === "tool" && block.itemId === itemId),
  );
  return row && messageRowKey(row.message);
}

export function revealTranscriptSource(
  list: ReadingListHandle,
  rowKey: string,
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
    rowKey,
    selector,
    signal,
    source.kind === "message" ? `[${TRANSCRIPT_SESSION}]` : undefined,
  );
}

async function revealTranscriptTarget(
  list: ReadingListHandle,
  rowKey: string,
  selector: string,
  signal: AbortSignal,
  focusAncestor?: string,
) {
  await list.scrollToKey({ key: rowKey, animated: false, viewOffset: 24 });
  if (signal.aborted) return false;
  const target = list.getScrollableNode()?.querySelector<HTMLElement>(selector);
  if (!target || isConcealed(target)) return false;
  target.scrollIntoView({ block: "nearest", inline: "nearest" });
  const focus = focusAncestor ? target.closest<HTMLElement>(focusAncestor) : target;
  if (!focus) return false;
  focus.focus({ preventScroll: true });
  return focus.ownerDocument.activeElement === focus;
}
