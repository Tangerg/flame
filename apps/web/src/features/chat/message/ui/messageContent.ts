const MARK = "data-message-content";
const CONTENT = `[${MARK}]`;

/** Marks what a message says, with what is attached to it. */
export const messageContentMark = { [MARK]: "" };

/** The content of the message that an element stands in. */
export function messageContentAround(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>(CONTENT);
}

/** The contents of the messages within an element, or of the one that it is. */
export function messageContentsIn(element: Element): HTMLElement[] {
  const within = [...element.querySelectorAll<HTMLElement>(CONTENT)];
  return element instanceof HTMLElement && element.matches(CONTENT) ? [element, ...within] : within;
}
