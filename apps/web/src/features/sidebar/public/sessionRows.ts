import { isConcealed } from "@flame/ui";

const LISTED = "data-work-session";
const GROUPED = "data-group-session";

/** Marks the row of a conversation, which the sidebar can show in a group as well. */
export function sessionRowMarker(sessionId: string, isGrouped: boolean) {
  return { [isGrouped ? GROUPED : LISTED]: sessionId };
}

/** The row that shows a conversation, in the same kind of list as another row if it can. */
export function shownSessionRow(sessionId: string, other: HTMLElement): HTMLElement | undefined {
  const id = CSS.escape(sessionId);
  const rows = other.ownerDocument.querySelectorAll<HTMLElement>(
    `[${LISTED}="${id}"], [${GROUPED}="${id}"]`,
  );
  const shown = [...rows].filter((row) => !isConcealed(row));
  const isGrouped = other.hasAttribute(GROUPED);
  return shown.find((row) => row.hasAttribute(GROUPED) === isGrouped) ?? shown[0];
}
