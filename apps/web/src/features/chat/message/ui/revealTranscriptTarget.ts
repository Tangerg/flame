import {
  activityTrigger,
  isConcealed,
  readingRangeLayout,
  revealMessageFold,
  type ReadingListHandle,
} from "@flame/ui";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { messageRowKey } from "@/features/agent/public/sessionView";
import {
  closestTranscriptSource,
  focusTranscriptPassage,
  transcriptItemIn,
  type TranscriptSource,
} from "@/ui/agent/transcript-source";
import { quotedRange } from "@/ui/agent/quoted-range";
import { messageIn, runOutcomeIn } from "./transcriptParts";

export function revealTranscriptRunOutcome(
  list: ReadingListHandle,
  rowKey: string,
  runId: string,
  signal: AbortSignal,
) {
  return revealTranscriptTarget(list, rowKey, (viewport) => runOutcomeIn(viewport, runId), signal);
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
    (viewport) => messageIn(viewport, messageId),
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
  if (quote && selectQuote(list, source, quote)) return true;
  const revealed = await revealTranscriptTarget(
    list,
    rowKey,
    (viewport) => {
      const item = transcriptItemIn(viewport, source);
      return item && tool ? activityTrigger(item) : item;
    },
    signal,
    tool ? undefined : closestTranscriptSource,
  );
  if (revealed && quote) selectQuote(list, source, quote);
  return revealed;
}

/** Selects the quoted words again, in the middle of the transcript unless they already show. */
function selectQuote(list: ReadingListHandle, source: TranscriptSource, quote: string): boolean {
  const viewport = list.getScrollableNode();
  const message = viewport && transcriptItemIn(viewport, source);
  const range = message && !isConcealed(message) && quotedRange(message, quote, source.occurrence);
  if (!viewport || !message || !range) return false;
  const words = readingRangeLayout(range, viewport).reveal(revealMessageFold);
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
  find: (viewport: HTMLElement) => HTMLElement | null,
  signal: AbortSignal,
  focusOf = (target: HTMLElement): HTMLElement | null => target,
) {
  await list.scrollToKey({ key: rowKey, animated: false, viewOffset: 24 });
  if (signal.aborted) return false;
  const viewport = list.getScrollableNode();
  const target = viewport && find(viewport);
  if (!target || isConcealed(target)) return false;
  target.scrollIntoView({ block: "nearest", inline: "nearest" });
  const focus = focusOf(target);
  if (!focus) return false;
  focus.focus({ preventScroll: true });
  return focus.ownerDocument.activeElement === focus;
}
