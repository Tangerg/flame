import type { ReadingListHandle } from "@flame/ui";
import { isConcealed } from "@flame/ui";
import { BLOCK_ANCHOR_ATTR, interruptBlockAnchor } from "../application/renderUnitAnchor";

export async function revealTranscriptInterrupt(
  list: ReadingListHandle,
  messageId: string,
  itemId: string,
  signal: AbortSignal,
) {
  await list.scrollToKey({ key: messageId, animated: false, viewOffset: 24 });
  if (signal.aborted) return false;
  const anchor = CSS.escape(interruptBlockAnchor(messageId, itemId));
  const card = list
    .getScrollableNode()
    ?.querySelector<HTMLElement>(`[${BLOCK_ANCHOR_ATTR}="${anchor}"] [data-chrome-focus]`);
  if (!card || isConcealed(card)) return false;
  card.scrollIntoView({ block: "nearest", inline: "nearest" });
  card.focus({ preventScroll: true });
  return true;
}
