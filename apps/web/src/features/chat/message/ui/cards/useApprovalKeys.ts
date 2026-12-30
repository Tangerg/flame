import { useEffect, type RefObject } from "react";
import { isImeKey } from "@flame/ui";
import type { ApprovalKeyActions } from "@/features/agent/public/hitl";

const FIELD = "input, textarea, select, [contenteditable='true']";
const PRESSED_BY_ENTER = `${FIELD}, button, a[href], summary, [role='button']`;

/**
 * Lets the keys of an approval work while the conversation is being read. The draft and the
 * card hand on their own.
 */
export function useApprovalKeys(
  card: RefObject<HTMLElement | null>,
  press: (key: keyof ApprovalKeyActions) => boolean,
) {
  useEffect(() => {
    const conversation = card.current?.closest("[role='region']");
    const doc = card.current?.ownerDocument;
    if (!conversation || !doc) return;
    function onKeyDown(event: KeyboardEvent) {
      const { target, key } = event;
      if (
        (key !== "Enter" && key !== "Escape") ||
        event.defaultPrevented ||
        event.repeat ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        isImeKey(event) ||
        !(target instanceof Element) ||
        !(target === doc!.body || conversation!.contains(target)) ||
        target.closest(key === "Enter" ? PRESSED_BY_ENTER : FIELD)
      ) {
        return;
      }
      if (press(key === "Enter" ? "allow" : "escape")) event.preventDefault();
    }
    doc.addEventListener("keydown", onKeyDown);
    return () => doc.removeEventListener("keydown", onKeyDown);
  }, [card, press]);
}
