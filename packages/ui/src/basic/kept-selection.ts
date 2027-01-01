import { useLayoutEffect } from "react";
import { selectedRange } from "../reader-selection";

const EDITABLE =
  "input, textarea, [contenteditable]:not([contenteditable='false'])";

/**
 * Keeps the text that was selected when the caller appeared. WebKit drops it each time
 * something that does not contain it takes the focus.
 */
export function useKeptSelection(): void {
  useLayoutEffect(() => {
    let kept = selectedRange();
    if (!kept) return;
    // The text can be drawn again meanwhile.
    const follow = () => {
      kept = selectedRange() ?? kept;
    };
    const keep = ({ target }: FocusEvent) => {
      if (
        !kept ||
        (target instanceof Element && target.matches(EDITABLE)) ||
        selectedRange()
      ) {
        return;
      }
      document
        .getSelection()
        ?.setBaseAndExtent(
          kept.startContainer,
          kept.startOffset,
          kept.endContainer,
          kept.endOffset,
        );
    };
    document.addEventListener("selectionchange", follow);
    document.addEventListener("focusin", keep);
    return () => {
      document.removeEventListener("selectionchange", follow);
      // The focus goes back in a microtask after the caller is gone.
      setTimeout(() => document.removeEventListener("focusin", keep));
    };
  }, []);
}
