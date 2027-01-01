import { useEffect, type RefObject } from "react";
import { focusRegion, isImeKey } from "@flame/ui";
import { useShownRequest } from "@/features/agent/public/hitl";

const FIELD = "input, textarea, select, [contenteditable='true']";
const PRESSED_BY_ENTER = `${FIELD}, button, a[href], summary, [role='button']`;

/**
 * Lets the keys of a request work while the conversation around `part` is being read. The draft
 * and the request hand on their own.
 */
export function useReadingKeys(part: RefObject<HTMLElement | null>): void {
  const request = useShownRequest();
  useEffect(() => {
    const conversation = part.current && focusRegion(part.current);
    if (!conversation) return;
    const doc = conversation.ownerDocument;
    function take(key: string, target: Element): boolean {
      if (target.closest(key === "Enter" ? PRESSED_BY_ENTER : FIELD)) return false;
      if (key === "Enter") return request.press("confirm");
      if (key === "Escape") return request.press("escape");
      return /^[1-9]$/.test(key) && request.pick(Number(key));
    }
    const onKeyDown = (event: KeyboardEvent) => {
      const { target, key } = event;
      if (
        event.defaultPrevented ||
        event.repeat ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        isImeKey(event) ||
        !(target instanceof Element) ||
        !(target === doc.body || conversation.contains(target))
      ) {
        return;
      }
      if (take(key, target)) event.preventDefault();
    };
    doc.addEventListener("keydown", onKeyDown);
    return () => doc.removeEventListener("keydown", onKeyDown);
  }, [part, request]);
}
