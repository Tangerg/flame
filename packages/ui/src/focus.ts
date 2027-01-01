import { useCallback, useLayoutEffect, useRef, type MouseEvent } from "react";

/**
 * Hidden, inert and aria-hidden subtrees are not presented to every user, so
 * focus must never land in one.
 */
export function isConcealed(element: Element): boolean {
  return element.closest("[hidden], [inert], [aria-hidden='true']") !== null;
}

export function availableFocusTarget(
  target: HTMLElement | null | undefined,
): target is HTMLElement {
  if (
    !target?.isConnected ||
    isConcealed(target) ||
    target.matches(":disabled")
  ) {
    return false;
  }
  return target.checkVisibility({ visibilityProperty: true });
}

function isFocusFree({ activeElement, body }: Document): boolean {
  return !activeElement || activeElement === body;
}

/** Whether the focus is in a part or nowhere, and so for that part to place. */
export function ownsFocus(part: HTMLElement): boolean {
  const page = part.ownerDocument;
  return isFocusFree(page) || part.contains(page.activeElement);
}

/** Gives an element the focus that nobody has. Whoever has it keeps it. */
export function takeFreeFocus(target: HTMLElement | null | undefined): boolean {
  if (!availableFocusTarget(target) || !isFocusFree(target.ownerDocument)) {
    return false;
  }
  target.focus({ preventScroll: true });
  return target.ownerDocument.activeElement === target;
}

/** Passes the focus on from a part that has it to another element. */
export function handoffFocus(
  source: HTMLElement,
  target: HTMLElement | null | undefined,
): boolean {
  if (
    !source.contains(source.ownerDocument.activeElement) ||
    target?.ownerDocument !== source.ownerDocument ||
    !availableFocusTarget(target)
  ) {
    return false;
  }
  target.focus({ preventScroll: true });
  return target.ownerDocument.activeElement === target;
}

export function useFocusExit(onExit: (from: HTMLElement) => void) {
  const current = useRef(onExit);
  useLayoutEffect(() => {
    current.current = onExit;
  }, [onExit]);
  return useCallback((from: HTMLElement | null) => {
    if (!from) return;
    return () => {
      if (from.contains(from.ownerDocument.activeElement)) {
        current.current(from);
      }
    };
  }, []);
}

export function useDialogButtonFocus(blocked: boolean) {
  const cancel = useRef<HTMLButtonElement>(null);
  const confirm = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (blocked && confirm.current) {
      handoffFocus(confirm.current, cancel.current);
    }
  }, [blocked]);
  return { cancel, confirm };
}

/** As with Tab, a press selects the whole value for the next one to replace. */
export function selectOnPress(event: MouseEvent<HTMLInputElement>): void {
  const input = event.currentTarget;
  if (input === input.ownerDocument.activeElement) return;
  event.preventDefault();
  input.focus();
  input.select();
}

/** The ref of an auto-focused field that holds text: typing continues that text. */
export function caretToEnd(
  field: HTMLInputElement | HTMLTextAreaElement | null,
): void {
  field?.setSelectionRange(field.value.length, field.value.length);
}
