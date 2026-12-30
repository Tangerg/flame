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
  focusTranscriptPassage,
  TRANSCRIPT_MESSAGE_ITEM,
  TRANSCRIPT_SESSION,
  TRANSCRIPT_TOOL_ITEM,
  type TranscriptSource,
} from "@/ui/agent/transcript-source";
import { quotedRange } from "@/ui/agent/quoted-range";

export function revealTranscriptRunOutcome(
  list: ReadingListHandle,
  rowKey: string,
  runId: string,
  signal: AbortSignal,
) {
  const selector = `[data-slot="run-outcome"][data-run-id="${CSS.escape(runId)}"]`;
  return revealTranscriptTarget(
    list,
    rowKey,
    (viewport) => viewport.querySelector<HTMLElement>(selector),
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
  const selector = `[data-transcript-message-id="${CSS.escape(messageId)}"]`;
  return revealTranscriptTarget(
    list,
    messageId,
    (viewport) => viewport.querySelector<HTMLElement>(selector),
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
    (viewport) => {
      const item = viewport.querySelector<HTMLElement>(selector);
      return item && tool ? activityTrigger(item) : item;
    },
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
  focusAncestor?: string,
) {
  await list.scrollToKey({ key: rowKey, animated: false, viewOffset: 24 });
  if (signal.aborted) return false;
  const viewport = list.getScrollableNode();
  const target = viewport && find(viewport);
  if (!target || isConcealed(target)) return false;
  target.scrollIntoView({ block: "nearest", inline: "nearest" });
  const focus = focusAncestor ? target.closest<HTMLElement>(focusAncestor) : target;
  if (!focus) return false;
  focus.focus({ preventScroll: true });
  return focus.ownerDocument.activeElement === focus;
}
