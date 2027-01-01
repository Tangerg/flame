import { isConcealed } from "./focus";

const OVERLAY = "data-overlay";

/**
 * Marks the element of what stands over the page. A `dialog` has the focus
 * until it closes, and a `menu` gives it back with the choice made there.
 */
export function overlayMark(kind: "dialog" | "menu") {
  return { [OVERLAY]: kind };
}

function isShown(overlay: Element): boolean {
  return overlay.checkVisibility({ visibilityProperty: true });
}

/** The dialogs, popovers, menus and lists that stand over a page. */
export function shownOverlays(page: Document): HTMLElement[] {
  return [...page.querySelectorAll<HTMLElement>(`[${OVERLAY}]`)].filter(
    isShown,
  );
}

/**
 * What stands over the page with an element in it, or was opened with the
 * control around it.
 */
export function overlayOf(element: Element): HTMLElement | null {
  const around = element.closest<HTMLElement>(`[${OVERLAY}]`);
  if (around) return around;
  const opener = element.closest("[aria-controls]");
  const opened = opener?.ownerDocument.getElementById(
    opener.getAttribute("aria-controls")!,
  );
  const overlay =
    opened?.closest<HTMLElement>(`[${OVERLAY}]`) ??
    opened?.querySelector<HTMLElement>(`[${OVERLAY}]`);
  return overlay && isShown(overlay) ? overlay : null;
}

/** The open dialog or popover around an element. */
export function closestDialog(element: Element): HTMLElement | null {
  const dialog = element.closest<HTMLElement>(`[${OVERLAY}="dialog"]`);
  return dialog && !isConcealed(element) ? dialog : null;
}
