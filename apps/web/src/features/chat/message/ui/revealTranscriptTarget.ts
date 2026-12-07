import type { ReadingListHandle } from "@flame/ui";
import { isConcealed } from "@flame/ui";
import type { TranscriptRow } from "@/features/agent/public/conversation";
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

async function revealTranscriptTarget(
  list: ReadingListHandle,
  messageId: string,
  selector: string,
  signal: AbortSignal,
) {
  await list.scrollToKey({ key: messageId, animated: false, viewOffset: 24 });
  if (signal.aborted) return false;
  const target = list.getScrollableNode()?.querySelector<HTMLElement>(selector);
  if (!target || isConcealed(target)) return false;
  target.scrollIntoView({ block: "nearest", inline: "nearest" });
  target.focus({ preventScroll: true });
  return target.ownerDocument.activeElement === target;
}
