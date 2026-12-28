type Edges = { left: number; right: number; top: number; bottom: number };

const CLIPPING_OVERFLOW = new Set(["auto", "scroll", "hidden", "clip"]);

function composedParent(node: Node): Element | null {
  if ((node instanceof Element || node instanceof Text) && node.assignedSlot)
    return node.assignedSlot;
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

function clipEdges(element: Element): Edges {
  const box = element.getBoundingClientRect();
  const style = getComputedStyle(element);
  const left = box.left + element.clientLeft;
  const top = box.top + element.clientTop;
  return {
    left: left + (parseFloat(style.scrollPaddingLeft) || 0),
    right:
      left + element.clientWidth - (parseFloat(style.scrollPaddingRight) || 0),
    top: top + (parseFloat(style.scrollPaddingTop) || 0),
    bottom:
      top + element.clientHeight - (parseFloat(style.scrollPaddingBottom) || 0),
  };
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

/** The nested readers that clip a passage, including those inside source highlights. */
export function readingRangeLayout(range: Range, scrollport: HTMLElement) {
  const clips = clippingAncestors(range, scrollport);
  const container = range.commonAncestorContainer;
  const row = (
    container instanceof Element ? container : container.parentElement
  )?.closest("tbody > tr");
  // A match in the first cell may be a line shorter than the rest of the row.
  // Keep the whole record in view when it fits, without scrolling to other columns.
  const passage = (clip: Edges) => {
    const word = rangeEdges(range);
    const bounds = row?.getBoundingClientRect();
    return word && bounds && bounds.height <= clip.bottom - clip.top
      ? { ...word, top: bounds.top, bottom: bounds.bottom }
      : word;
  };
  return {
    clips,
    isReadable() {
      const word = rangeEdges(range);
      return (
        !!word &&
        clips.every((element) => {
          const clip = clipEdges(element);
          return (
            word.left >= clip.left - 0.5 &&
            word.right <= clip.right + 0.5 &&
            word.top >= clip.top - 0.5 &&
            word.bottom <= clip.bottom + 0.5
          );
        })
      );
    },
    // Relative clip edges stay the same when the reader scrolls deliberately.
    frame() {
      return clips.flatMap((element) => {
        const box = element.getBoundingClientRect();
        const clip = clipEdges(element);
        return [
          box.width,
          box.height,
          clip.left - box.left,
          clip.right - box.left,
          clip.top - box.top,
          clip.bottom - box.top,
        ];
      });
    },
    // Only the owner of the outer scrollport can reposition a virtual row.
    reveal(expandFold: (element: HTMLElement, range: Range) => boolean) {
      for (const element of clips) {
        if (element === scrollport) break;
        if (element instanceof HTMLElement && expandFold(element, range))
          continue;
        const clip = clipEdges(element);
        const word = passage(clip);
        if (!word) return null;
        const left = edgeDelta(word.left, word.right, clip.left, clip.right);
        const top = edgeDelta(word.top, word.bottom, clip.top, clip.bottom);
        if (left || top)
          element.scrollTo({
            left: element.scrollLeft + left,
            top: element.scrollTop + top,
            behavior: "instant",
          });
      }
      return passage(clipEdges(scrollport));
    },
  };
}
