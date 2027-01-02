import {
  closestScrollPort,
  isScrollPort,
  pinsHeader,
} from "../basic/scroll-frame";

type Edges = { left: number; right: number; top: number; bottom: number };

const CLIPPING_OVERFLOW = new Set(["auto", "scroll", "hidden", "clip"]);

export const readingRangeRevealed = "flame-reading-range-revealed";

function composedParent(node: Node): Element | null {
  if ((node instanceof Element || node instanceof Text) && node.assignedSlot) {
    return node.assignedSlot;
  }
  const parent = node.parentNode;
  return parent instanceof ShadowRoot ? parent.host : node.parentElement;
}

// Innermost first, ending with the reader's own scrollport.
function clippingAncestors(range: Range, scroller: HTMLElement): Element[] {
  const clips: Element[] = [];
  for (
    let at = composedParent(range.startContainer);
    at;
    at = composedParent(at)
  ) {
    if (at === scroller) {
      clips.push(at);
      break;
    }
    const style = getComputedStyle(at);
    if (
      CLIPPING_OVERFLOW.has(style.overflowX) ||
      CLIPPING_OVERFLOW.has(style.overflowY)
    ) {
      clips.push(at);
    }
  }
  return clips;
}

function clipEdges(element: Element, visible = false): Edges {
  const box = element.getBoundingClientRect();
  const style = getComputedStyle(element);
  const left = box.left + element.clientLeft;
  const top = box.top + element.clientTop;
  const right = left + element.clientWidth;
  const bottom = top + element.clientHeight;
  const clip = {
    left: left + (parseFloat(style.scrollPaddingLeft) || 0),
    right: right - (parseFloat(style.scrollPaddingRight) || 0),
    top: top + (parseFloat(style.scrollPaddingTop) || 0),
    bottom: bottom - (parseFloat(style.scrollPaddingBottom) || 0),
  };
  // The fade shrinks to zero at a physical edge. Keep the full scroll
  // padding for placement, but don't exclude a readable first or last line.
  if (visible && isScrollPort(element)) {
    const width = element.scrollWidth - element.clientWidth;
    const x = element.scrollLeft + (style.direction === "rtl" ? width : 0);
    const y = element.scrollTop;
    clip.left = Math.min(clip.left, left + Math.max(0, x));
    clip.right = Math.max(clip.right, right - Math.max(0, width - x));
    if (!pinsHeader(element)) {
      clip.top = Math.min(clip.top, top + Math.max(0, y));
    }
    clip.bottom = Math.max(
      clip.bottom,
      bottom - Math.max(0, element.scrollHeight - element.clientHeight - y),
    );
  }
  return clip;
}

function rangeEdges(range: Range): Edges | null {
  let edges: Edges | null = null;
  for (const { left, right, top, bottom } of range.getClientRects()) {
    if (right <= left || bottom <= top) continue;
    if (!edges) {
      edges = { left, right, top, bottom };
      continue;
    }
    edges.left = Math.min(edges.left, left);
    edges.right = Math.max(edges.right, right);
    edges.top = Math.min(edges.top, top);
    edges.bottom = Math.max(edges.bottom, bottom);
  }
  return edges;
}

function edgeDelta(
  start: number,
  end: number,
  min: number,
  max: number,
): number {
  if (start >= min - 0.5 && end <= max + 0.5) return 0;
  return start < min || end - start > max - min
    ? Math.floor(start - min)
    : Math.ceil(end - max);
}

export interface ReadingRangePosition {
  readonly centerY: number;
  readonly innerOffset: number | undefined;
}

/** The nested readers that clip a passage, including those inside source highlights. */
export function readingRangeLayout(range: Range, scrollport: HTMLElement) {
  const clips = clippingAncestors(range, scrollport);
  const container = range.commonAncestorContainer;
  const source =
    container instanceof Element ? container : container.parentElement;
  const row = source?.closest("tbody > tr");
  const header = source?.closest("thead");
  const pinned =
    header && getComputedStyle(header).position === "sticky"
      ? closestScrollPort(header)
      : undefined;
  const inner = clips.find((clip) => clip !== scrollport && isScrollPort(clip));
  const cell = source?.closest("td, th");
  const table = cell?.closest("table");
  const label = cell?.parentElement?.firstElementChild;
  // A pinned row label can appear or disappear as the reading pane resizes.
  const readingClip = (element: Element, visible = false) => {
    const clip = clipEdges(element, visible);
    if (element !== inner || !cell || !label || label === cell) return clip;
    const style = getComputedStyle(label);
    if (style.position !== "sticky") return clip;
    const bounds = label.getBoundingClientRect();
    // The matched cell can have a smaller inset than the pinned label.
    // Losing a visible match here would stop following it during resize.
    const inset = getComputedStyle(cell);
    if (style.left !== "auto") {
      clip.left = Math.max(
        clip.left,
        bounds.right + parseFloat(inset.paddingLeft),
      );
    } else if (style.right !== "auto") {
      clip.right = Math.min(
        clip.right,
        bounds.left - parseFloat(inset.paddingRight),
      );
    }
    return clip;
  };
  // A match in the first cell may be a line shorter than the rest of the row.
  // Keep the whole record in view when it fits, without scrolling to other columns.
  const passage = (clip: Edges) => {
    const word = rangeEdges(range);
    if (!word) return null;
    const centerY = (word.top + word.bottom) / 2;
    const bounds = row?.getBoundingClientRect();
    return bounds && bounds.height <= clip.bottom - clip.top
      ? { ...word, top: bounds.top, bottom: bounds.bottom, centerY }
      : { ...word, centerY };
  };
  return {
    /** Tells when a reader around the passage takes another size or scrolls. */
    observe({ resized, scrolled }: { resized(): void; scrolled(): void }) {
      const sizes = new ResizeObserver(resized);
      // Columns can take their width after the readers around them have theirs.
      for (const element of [table, scrollport.firstElementChild, ...clips]) {
        if (element) sizes.observe(element);
      }
      // An inner reader's scroll event does not cross its shadow boundary.
      for (const clip of clips) {
        clip.addEventListener("scroll", scrolled, { passive: true });
      }
      return () => {
        sizes.disconnect();
        for (const clip of clips) {
          clip.removeEventListener("scroll", scrolled);
        }
      };
    },
    visiblePosition(
      previous?: ReadingRangePosition,
    ): ReadingRangePosition | undefined {
      const word = rangeEdges(range);
      if (!word) return;
      for (const element of clips) {
        const clip = readingClip(element, true);
        if (
          word.left < clip.left - 0.5 ||
          word.right > clip.right + 0.5 ||
          (element !== pinned && word.top < clip.top - 0.5) ||
          word.bottom > clip.bottom + 0.5
        ) {
          return;
        }
      }
      const centerY = (word.top + word.bottom) / 2;
      const innerOffset = inner
        ? Math.round(centerY - inner.getBoundingClientRect().top)
        : undefined;
      if (previous) {
        // Recapturing native scroll rounding on each split accumulates drift.
        const delta = centerY - previous.centerY;
        if (Math.abs(delta) <= 1) {
          return { centerY: previous.centerY, innerOffset };
        }
        // A shorter conversation can run out of room in the direction
        // needed to restore the hit. Keep its height until the split returns.
        if (innerOffset === previous.innerOffset) {
          const { scrollTop, scrollHeight, clientHeight } = scrollport;
          const room =
            delta < 0 ? scrollTop : scrollHeight - clientHeight - scrollTop;
          if (room <= 1) return previous;
        }
      }
      return { centerY, innerOffset };
    },
    frame() {
      const frame = clips.flatMap((element) => {
        const box = element.getBoundingClientRect();
        // The jump button changes outer scroll padding during a Find jump.
        // It changes visibility without resizing the conversation.
        if (element === scrollport) return [box.width, box.height];
        const clip = readingClip(element);
        return [
          box.width,
          box.height,
          clip.left - box.left,
          clip.right - box.left,
          clip.top - box.top,
          clip.bottom - box.top,
        ];
      });
      // Column sizing can snap the hit behind the pinned label after
      // the viewport has already reached its new width.
      if (table) frame.push(table.getBoundingClientRect().width);
      return frame;
    },
    // Only the owner of the outer scrollport can reposition a virtual row.
    reveal(
      expandFold: (element: HTMLElement, range: Range) => boolean,
      block: "nearest" | "center" | ReadingRangePosition = "nearest",
    ) {
      for (const element of clips) {
        if (element === scrollport) break;
        if (element instanceof HTMLElement && expandFold(element, range)) {
          continue;
        }
        const clip = readingClip(element);
        const word = passage(clip);
        if (!word) return null;
        const left = edgeDelta(word.left, word.right, clip.left, clip.right);
        let top = edgeDelta(word.top, word.bottom, clip.top, clip.bottom);
        if (element === pinned) {
          top = 0;
        } else if (
          element === inner &&
          block !== "nearest" &&
          element.scrollHeight > element.clientHeight &&
          word.bottom - word.top <= clip.bottom - clip.top
        ) {
          // A neighboring cell can wrap. Keep the hit at eye level while
          // leaving enough room to read the rest of its row.
          const target =
            block === "center" || block.innerOffset === undefined
              ? (clip.top + clip.bottom) / 2
              : element.getBoundingClientRect().top + block.innerOffset;
          top = Math.max(
            Math.ceil(word.bottom - clip.bottom),
            Math.min(
              Math.round(word.centerY - target),
              Math.floor(word.top - clip.top),
            ),
          );
        }
        if (left || top) {
          element.scrollTo({
            left: element.scrollLeft + left,
            top: element.scrollTop + top,
            behavior: "instant",
          });
          // A second layout can restore the old position before the native scroll event.
          element.dispatchEvent(new Event(readingRangeRevealed));
        }
      }
      return passage(clipEdges(scrollport));
    },
  };
}
