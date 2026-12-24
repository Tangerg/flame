const SPACE = /\s/u;

function rangeWithin(root: Node, wanted: string): Range | undefined {
  const walker = root.ownerDocument!.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const places: { node: Text; offset: number }[] = [];
  let shown = "";
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    for (let offset = 0; offset < node.length; offset++) {
      const unit = node.data[offset]!;
      if (SPACE.test(unit)) continue;
      shown += unit;
      places.push({ node, offset });
    }
  }
  const at = shown.indexOf(wanted);
  if (at === -1) return;
  const start = places[at]!;
  const end = places[at + wanted.length - 1]!;
  const range = root.ownerDocument!.createRange();
  range.setStart(start.node, start.offset);
  range.setEnd(end.node, end.offset + 1);
  return range;
}

/** Finds quoted words where they were read. A copy has other white space than the page. */
export function quotedRange(message: HTMLElement, quote: string): Range | undefined {
  const wanted = quote.replace(/\s+/gu, "");
  if (!wanted) return;
  const inProse = rangeWithin(message, wanted);
  if (inProse) return inProse;
  for (const element of message.querySelectorAll("*")) {
    const inCode = element.shadowRoot && rangeWithin(element.shadowRoot, wanted);
    if (inCode) return inCode;
  }
}
