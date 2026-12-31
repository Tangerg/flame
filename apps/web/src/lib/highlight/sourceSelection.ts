import type { ClipboardEvent } from "react";
import { codeLines, columnContent, fileCodeColumn, rowNumber } from "./pierreMarkup";

/** Counts lines and UTF-16 characters from 0. */
interface Place {
  readonly line: number;
  readonly column: number;
}

interface Span {
  readonly start: Place;
  readonly end: Place;
}

export interface SelectedSource {
  readonly text: string;
  readonly startLine: number;
  readonly endLine: number;
}

const START: Place = { line: 0, column: 0 };
const END: Place = { line: Number.POSITIVE_INFINITY, column: 0 };

const readers = new WeakMap<Element, SourceSelection>();

/** The selection of a reader that draws only a part of its source, if the host is one. */
export function selectedSource(host: Element): SelectedSource | undefined {
  return readers.get(host)?.selected();
}

const same = (left: Place, right: Place) =>
  left.line === right.line && left.column === right.column;

function composedRange(root: ShadowRoot): StaticRange | undefined {
  const range = root.ownerDocument.getSelection()?.getComposedRanges({ shadowRoots: [root] })[0];
  return range && root.contains(range.startContainer) && root.contains(range.endContainer)
    ? range
    : undefined;
}

function drawnRows(root: ShadowRoot) {
  const rows = codeLines(root);
  const top = rows[0];
  const bottom = rows[rows.length - 1];
  if (!top || !bottom) return undefined;
  return {
    rows,
    bottom,
    first: rowNumber(top) - 1,
    last: rowNumber(bottom) - 1,
    content: columnContent(fileCodeColumn(root)!)!,
  };
}

type DrawnRows = NonNullable<ReturnType<typeof drawnRows>>;

function placeInRow(node: Node, offset: number): Place | undefined {
  const element = node instanceof Element ? node : node.parentElement;
  const row = element?.closest("[data-line]");
  if (!row) return undefined;
  const before = row.ownerDocument.createRange();
  before.setStart(row, 0);
  before.setEnd(node, offset);
  return { line: rowNumber(row) - 1, column: before.toString().length };
}

// The browser moves an end to the edge of the drawn rows once its line has left them.
function atEdge(place: Place, kept: Place, { first, last, bottom }: DrawnRows): boolean {
  if (kept.line < first) return place.line === first && place.column === 0;
  if (kept.line <= last) return false;
  return place.line === last && place.column >= (bottom.textContent ?? "").trimEnd().length;
}

// Between two rows is where the next one starts.
function placeBetweenRows(node: Node, offset: number, { last }: DrawnRows): Place {
  const next = node.childNodes[offset];
  const row =
    next instanceof Element
      ? next.matches("[data-line]")
        ? next
        : next.querySelector("[data-line]")
      : null;
  return { line: row ? rowNumber(row) - 1 : last + 1, column: 0 };
}

function positionInRow(row: Element, column: number): [Node, number] {
  const walker = row.ownerDocument.createTreeWalker(row, NodeFilter.SHOW_TEXT);
  let left = column;
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const { length } = node as Text;
    if (left <= length) return [node, left];
    left -= length;
  }
  return [row, row.childNodes.length];
}

function sourceOffset(source: string, { line, column }: Place): number {
  let start = 0;
  for (let index = 0; index < line; index++) {
    const end = source.indexOf("\n", start);
    if (end < 0) return source.length;
    start = end + 1;
  }
  const end = source.indexOf("\n", start);
  return Math.min(start + column, end < 0 ? source.length : end);
}

/**
 * A reader draws only the lines near its view, so the browser's selection loses the ones
 * that scroll away. This remembers where a selection starts and ends in the source, reads
 * its text from there, and keeps the browser's selection on the part that is drawn.
 */
export class SourceSelection {
  private span: Span | undefined;
  private root: ShadowRoot | undefined;
  private pressed = false;
  /** Where the selection of the pointer that is still down has started. */
  private origin: Place | undefined;
  private source = "";
  private firstLine = 1;

  opened(source: string, firstLine: number): void {
    this.source = source;
    this.firstLine = firstLine;
  }

  connect(host: HTMLElement): () => void {
    const document = host.ownerDocument;
    const press = ({ button, ctrlKey, shiftKey }: PointerEvent) => {
      // A press that opens a menu leaves the selection as it is.
      if (button !== 0 || ctrlKey) return;
      this.pressed = true;
      this.origin = undefined;
      if (!shiftKey) this.span = undefined;
    };
    const release = () => {
      if (!this.pressed) return;
      this.pressed = false;
      this.draw();
    };
    readers.set(host, this);
    host.addEventListener("pointerdown", press, true);
    window.addEventListener("pointerup", release);
    window.addEventListener("pointercancel", release);
    document.addEventListener("selectionchange", this.read);
    return () => {
      readers.delete(host);
      host.removeEventListener("pointerdown", press, true);
      window.removeEventListener("pointerup", release);
      window.removeEventListener("pointercancel", release);
      document.removeEventListener("selectionchange", this.read);
    };
  }

  rendered(root: ShadowRoot): void {
    this.root = root;
    this.draw();
  }

  selectAll(): void {
    this.span = { start: START, end: END };
    this.draw();
  }

  selected(): SelectedSource | undefined {
    const { span, source, firstLine } = this;
    if (!span) return undefined;
    const { start, end } = span;
    const text = source.slice(sourceOffset(source, start), sourceOffset(source, end));
    if (text === "") return undefined;
    const startLine = firstLine + start.line;
    const breaks = text.split("\n").length - 1;
    return { text, startLine, endLine: startLine + breaks - (text.endsWith("\n") ? 1 : 0) };
  }

  copy(event: ClipboardEvent): void {
    const selected = event.defaultPrevented ? undefined : this.selected();
    if (!selected) return;
    event.preventDefault();
    event.clipboardData.setData("text/plain", selected.text);
  }

  private readonly read = () => {
    const range = this.root && composedRange(this.root);
    const drawn = this.root && drawnRows(this.root);
    if (!range || !drawn) {
      this.span = undefined;
      return;
    }
    const resolve = (node: Node, offset: number, kept: Place | undefined): Place => {
      const place = placeInRow(node, offset);
      if (!place) return kept ?? placeBetweenRows(node, offset, drawn);
      return kept && atEdge(place, kept, drawn) ? kept : place;
    };
    this.span = {
      start: resolve(range.startContainer, range.startOffset, this.span?.start),
      end: resolve(range.endContainer, range.endOffset, this.span?.end),
    };
    if (this.pressed) this.origin ??= this.span.start;
  };

  private draw(): void {
    const { root, span, pressed, origin } = this;
    const drawn = root && drawnRows(root);
    if (!drawn || !span || (!pressed && same(span.start, span.end))) return;
    const { rows, first, last, content } = drawn;
    if (span.end.line < first || span.start.line > last) return;
    const shows = (node: Node, offset: number, end: Place) => {
      const place = placeInRow(node, offset);
      if (end.line < first || end.line > last) return !place || atEdge(place, end, drawn);
      return place !== undefined && same(place, end);
    };
    const range = composedRange(root);
    const startShown = range && shows(range.startContainer, range.startOffset, span.start);
    const endShown = range && shows(range.endContainer, range.endOffset, span.end);
    const backward = pressed && origin !== undefined && !same(origin, span.start);
    // A pointer that is still down moves one end by itself. New rows can take the other away.
    if (pressed ? (backward ? endShown : startShown) : startShown && endShown) return;
    const position = ({ line, column }: Place): [Node, number] =>
      line < first
        ? [content, 0]
        : line > last
          ? [content, content.childNodes.length]
          : positionInRow(rows[line - first]!, column);
    const [base, extent] = backward ? [span.end, span.start] : [span.start, span.end];
    root.ownerDocument.getSelection()?.setBaseAndExtent(...position(base), ...position(extent));
  }
}
