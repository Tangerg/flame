const ACTION =
  '[data-slot="button"]:not([aria-expanded]), [data-slot="message-toggle"]';

/** What an element within a text is, if it is no part of the text. */
export function readingTextPresentation(
  element: Element,
): "assistive" | "action" | undefined {
  if (
    element.classList.contains("sr-only") ||
    element.hasAttribute("data-reading-preview")
  ) {
    return "assistive";
  }
  if (element.matches(ACTION)) {
    return "action";
  }
}
