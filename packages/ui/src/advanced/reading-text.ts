import { isButton } from "../basic/button";

const PREVIEW = "data-reading-preview";
const ACTION = "data-reading-action";

/** Marks what stands for a text while the text itself is folded away. */
export const readingPreview = { [PREVIEW]: "" };

/**
 * Marks a control for a text that stands among its words and is no `Button`.
 */
export const readingAction = { [ACTION]: "" };

/** What an element within a text is, if it is no part of the text. */
export function readingTextPresentation(
  element: Element,
): "assistive" | "action" | undefined {
  if (element.classList.contains("sr-only") || element.hasAttribute(PREVIEW)) {
    return "assistive";
  }
  if (
    element.hasAttribute(ACTION) ||
    (isButton(element) && !element.hasAttribute("aria-expanded"))
  ) {
    return "action";
  }
}
