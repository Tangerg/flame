// @pierre/diffs renders every source row as [data-line] inside a [data-code]
// column. A file wraps the column in [data-file] and its selectable text in
// [data-content]; a diff stamps rows with their [data-line-index] pair.
// Flame reads that shadow DOM only through these queries.

export function codeLines(root: ParentNode): NodeListOf<HTMLElement> {
  return root.querySelectorAll<HTMLElement>("[data-code] [data-line]");
}

export function fileCodeColumn(root: ParentNode): HTMLElement | null {
  return root.querySelector<HTMLElement>("[data-file] > [data-code]");
}

export function columnContent(column: Element): Element | null {
  return column.querySelector(":scope > [data-content]");
}

/**
 * Shows the numbers that lines have in the file they were cut from. Pierre's
 * attributes still address the rows of the text it was given.
 */
export function numberLines(
  column: HTMLElement,
  { start, end }: { start: number; end: number },
): void {
  column.style.setProperty("--diffs-min-number-column-width", `${String(end).length}ch`);
  for (const label of column.querySelectorAll(
    "[data-gutter] [data-column-number] > [data-line-number-content]",
  )) {
    const number = Number(label.parentElement?.getAttribute("data-column-number")) + start - 1;
    const text = number <= end ? String(number) : "";
    if (label.textContent !== text) label.textContent = text;
  }
}

export function diffColumns(root: ParentNode): NodeListOf<Element> {
  return root.querySelectorAll("[data-code]");
}

export function isUnifiedColumn(column: Element): boolean {
  return column.hasAttribute("data-unified");
}

export function isDeletionColumn(column: Element): boolean {
  return column.hasAttribute("data-deletions");
}

/** A row's number and its text, each a cell of its own. */
export function indexedCells(column: Element): NodeListOf<Element> {
  return column.querySelectorAll("[data-line-index]");
}

export function indexedLines(column: Element): NodeListOf<Element> {
  return column.querySelectorAll("[data-line][data-line-index]");
}

export function indexedLine(root: ParentNode, index: string): Element | null {
  return root.querySelector(`[data-code] [data-line][data-line-index="${CSS.escape(index)}"]`);
}

export function rowAround(element: Element | null): Element | null {
  return element?.closest("[data-line]") ?? null;
}

/** An element when it is a row, or else the first row in it. */
export function firstRow(element: Element): Element | null {
  return element.matches("[data-line]") ? element : element.querySelector("[data-line]");
}

/** Pierre numbers rows from 1 within the rendered text, not the source file. */
export function rowNumber(line: Element): number {
  return Number(line.getAttribute("data-line"));
}

export function rowIndexPair(line: Element): string {
  return line.getAttribute("data-line-index") ?? "";
}

export function isDeletionRow(line: Element): boolean {
  return (
    line.closest("code[data-deletions]") !== null ||
    line.getAttribute("data-line-type")?.endsWith("deletion") === true
  );
}
