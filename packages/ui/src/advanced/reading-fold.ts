const unfold = Symbol();
type Fold = HTMLElement & { [unfold]?: (range: Range) => void };

function containsRange(fold: HTMLElement, range: Range): boolean {
  let content = range.commonAncestorContainer;
  while (!fold.contains(content)) {
    const root = content.getRootNode();
    if (!(root instanceof ShadowRoot)) return false;
    content = root.host;
  }
  return true;
}

/** Lets a passage inside a fold be shown. `open` runs before the passage is measured again. */
export function registerReadingFold(
  element: HTMLElement,
  open: (range: Range) => void,
): () => void {
  const fold: Fold = element;
  fold[unfold] = (range) => {
    if (containsRange(element, range)) open(range);
  };
  return () => {
    delete fold[unfold];
  };
}

/** Whether the element is a fold. With a passage in it, the fold opens as far as that needs. */
export function revealMessageFold(
  element: HTMLElement,
  range?: Range,
): boolean {
  const open = (element as Fold)[unfold];
  if (!open) return false;
  if (range) open(range);
  return true;
}
