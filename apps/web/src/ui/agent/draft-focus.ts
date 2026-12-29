import type { MouseEvent } from "react";

export function focusedDraft(trigger: HTMLElement) {
  const active = trigger.ownerDocument.activeElement;
  return active instanceof HTMLElement && active.matches('[data-slot="composer-input"]')
    ? active
    : null;
}

/** Keep the editor selection through a pointer action without changing keyboard navigation. */
export function retainDraftFocus(event: MouseEvent<HTMLElement>) {
  if (event.button === 0 && focusedDraft(event.currentTarget)) event.preventDefault();
}
