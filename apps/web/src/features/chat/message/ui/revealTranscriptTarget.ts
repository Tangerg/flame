import type { ReadingListHandle } from "@flame/ui";
import { isConcealed, readingRangeLayout } from "@flame/ui";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { messageRowKey } from "@/features/agent/public/sessionView";
import {
  focusTranscriptPassage,
  TRANSCRIPT_MESSAGE_ITEM,
  TRANSCRIPT_SESSION,
  TRANSCRIPT_TOOL_ITEM,
  type TranscriptSource,
} from "@/ui/agent/transcript-source";
import { BLOCK_ANCHOR_ATTR, itemBlockAnchor } from "../application/renderUnitAnchor";
import { quotedRange } from "@/ui/agent/quoted-range";
import { revealUserMessageFold } from "./UserMessageFold";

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
  if (!viewport) return false;
  const focus = viewport.ownerDocument.activeElement;
  let target = viewport.querySelector<HTMLElement>(selector);
  if (!target) {
    await list.scrollToKey({ key: messageId, animated: false, viewOffset: 24 });
    if (signal.aborted) return false;
    target = viewport.querySelector<HTMLElement>(selector);
  }
  if (!target || isConcealed(target)) return false;

  // An approval may follow a long answer in the same row. Move to the
  // request itself, without first showing the start of the answer.
  const offset = requestOffset(viewport, target);
  const distance = Math.abs(offset - viewport.scrollTop);
  const animated = allowMotion && distance > 1 && distance <= viewport.clientHeight;
  // An offset would pin the request to its old position as the form folds.
  // A jump to the end should follow the decision and the reply that follows.
  if (viewport.scrollHeight - viewport.clientHeight - offset <= 1)
    await list.scrollToEnd({ animated });
  else if (distance > 1) await list.scrollToOffset({ offset, animated });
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

export async function revealTranscriptSource(
  list: ReadingListHandle,
  rowKey: string,
  source: TranscriptSource,
  signal: AbortSignal,
  quote?: string,
) {
  const tool = source.kind === "tool";
  const attribute = tool ? TRANSCRIPT_TOOL_ITEM : TRANSCRIPT_MESSAGE_ITEM;
  const selector = `[${attribute}="${CSS.escape(source.itemId)}"]`;
  if (quote && selectQuote(list, selector, quote, source.occurrence)) return true;
  const revealed = await revealTranscriptTarget(
    list,
    rowKey,
    tool ? `${selector} [data-slot="agent-activity-trigger"]` : selector,
    signal,
    tool ? undefined : `[${TRANSCRIPT_SESSION}]`,
  );
  if (revealed && quote) selectQuote(list, selector, quote, source.occurrence);
  return revealed;
}

/** Selects the quoted words again, in the middle of the transcript unless they already show. */
function selectQuote(
  list: ReadingListHandle,
  selector: string,
  quote: string,
  occurrence: number | undefined,
): boolean {
  const viewport = list.getScrollableNode();
  const message = viewport?.querySelector<HTMLElement>(selector);
  const range = message && !isConcealed(message) && quotedRange(message, quote, occurrence);
  if (!viewport || !message || !range) return false;
  const words = readingRangeLayout(range, viewport).reveal(revealUserMessageFold);
  if (!words) return false;
  const passage = focusTranscriptPassage(range.commonAncestorContainer);
  const frame = viewport.getBoundingClientRect();
  const insets = getComputedStyle(viewport);
  const top = frame.top + (parseFloat(insets.scrollPaddingTop) || 0);
  const bottom = frame.bottom - (parseFloat(insets.scrollPaddingBottom) || 0);
  // If the toolbar fits too, Tab needn't scroll the selected words out of view.
  const block = passage?.matches(":focus-visible") && passage.getBoundingClientRect();
  const target = block && block.height <= bottom - top ? block : words;
  if (target.top < top || target.bottom > bottom) {
    const above = Math.max(0, (bottom - top - (target.bottom - target.top)) / 2);
    void list.scrollToOffset({
      offset: Math.max(0, viewport.scrollTop + target.top - top - above),
      animated: false,
    });
  }
  message.ownerDocument
    .getSelection()
    ?.setBaseAndExtent(
      range.startContainer,
      range.startOffset,
      range.endContainer,
      range.endOffset,
    );
  return true;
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
