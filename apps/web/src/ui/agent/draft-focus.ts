import type { MouseEvent } from "react";

const SLOT = "composer-input";

/** Marks the text of a draft. */
export const draftTextMark = { "data-slot": SLOT };

export function focusedDraft(trigger: HTMLElement) {
  const active = trigger.ownerDocument.activeElement;
  return active instanceof HTMLElement && active.dataset.slot === SLOT ? active : null;
}

/** Keep the editor selection through a pointer action without changing keyboard navigation. */
export function retainDraftFocus(event: MouseEvent<HTMLElement>) {
  if (event.button === 0 && focusedDraft(event.currentTarget)) event.preventDefault();
}
