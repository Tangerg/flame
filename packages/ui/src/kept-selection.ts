import { useLayoutEffect } from "react";

const EDITABLE =
  "input, textarea, [contenteditable]:not([contenteditable='false'])";

function shadowRootOf(node: Node | undefined): ShadowRoot | null {
  return node instanceof Element ? node.shadowRoot : null;
}

// A range inside a shadow root is only given to a caller that names the root.
function selectedRange(): StaticRange | undefined {
  const selection = document.getSelection();
  const shadowRoots: ShadowRoot[] = [];
  for (;;) {
    const range = selection?.getComposedRanges({ shadowRoots })[0];
    if (!range) return undefined;
    const { startContainer, startOffset, endContainer, endOffset } = range;
    const entered = [
      shadowRootOf(startContainer.childNodes[startOffset]),
      shadowRootOf(endContainer.childNodes[endOffset - 1]),
    ].filter((root) => root !== null && !shadowRoots.includes(root));
    if (entered.length === 0) return range.collapsed ? undefined : range;
    shadowRoots.push(...(entered as ShadowRoot[]));
  }
}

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
