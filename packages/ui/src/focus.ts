// Hidden, inert and aria-hidden subtrees are not presented to every user, so
// focus must never land in one.
export function isConcealed(element: Element): boolean {
  return element.closest("[hidden], [inert], [aria-hidden='true']") !== null;
}

function availableFocusTarget(
  target: HTMLElement | null | undefined,
): target is HTMLElement {
  if (
    !target?.isConnected ||
    isConcealed(target) ||
    target.matches(":disabled")
  )
    return false;
  return target.checkVisibility({ visibilityProperty: true });
}

export function handoffFocus(
  source: HTMLElement,
  target: HTMLElement | null | undefined,
): boolean {
  if (
    !source.contains(source.ownerDocument.activeElement) ||
    target?.ownerDocument !== source.ownerDocument ||
    !availableFocusTarget(target)
  )
    return false;
  target.focus({ preventScroll: true });
  return target.ownerDocument.activeElement === target;
}

/** The ref of an auto-focused field that holds text: typing continues that text. */
export function caretToEnd(
  field: HTMLInputElement | HTMLTextAreaElement | null,
): void {
  field?.setSelectionRange(field.value.length, field.value.length);
}
