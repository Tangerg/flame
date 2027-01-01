import type { ClipboardEvent, KeyboardEvent } from "react";
import { isImeKey } from "./keyboard";

const EDITABLE =
  "input, textarea, select, [contenteditable]:not([contenteditable='false'])";
const SOURCE = "data-reader-source";
const LINE = "data-reader-line";
const MARKED = `[${SOURCE}], [${LINE}]`;
const WEBKIT_LINE_SCROLL = 40;

/**
 * A reader marks its source root and every presented line, so a copied range
 * maps back to the exact source text instead of the rendered DOM text.
 */
export const readerSourceProps = { [SOURCE]: "" } as const;

export function markReaderSource(element: Element): void {
  element.setAttribute(SOURCE, "");
}

export function readerLineProps(index: number) {
  return { [LINE]: index };
}

function lineIndex(line: Element): number {
  return Number(line.getAttribute(LINE));
}

function isEditableTarget(reader: HTMLElement, target: EventTarget): boolean {
  const editable = (target as Element).closest(EDITABLE);
  return editable !== null && reader.contains(editable);
}

/**
 * The event owner is the focused reader; `content` is the presented source inside
 * it, so framing such as a reader's path label stays outside the selected range.
 */
export function selectAllInReader(
  event: KeyboardEvent<HTMLElement>,
  content: Element | ShadowRoot = event.currentTarget,
): void {
  if (
    event.defaultPrevented ||
    isImeKey(event.nativeEvent) ||
    event.altKey ||
    event.shiftKey ||
    (!event.ctrlKey && !event.metaKey) ||
    event.key.toLowerCase() !== "a"
  ) {
    return;
  }
  const reader = event.currentTarget;
  const root = content.getRootNode();
  const ownsContent =
    reader.contains(content) ||
    (root instanceof ShadowRoot && reader.contains(root.host));
  if (!ownsContent || isEditableTarget(reader, event.target)) return;
  const selection = reader.ownerDocument.getSelection();
  if (!selection) return;
  event.preventDefault();
  selection.selectAllChildren(content);
}

function editingHost(node: Node): HTMLElement | null {
  const element = node instanceof Element ? node : node.parentElement;
  if (
    !(element instanceof HTMLElement) ||
    !element.isConnected ||
    !element.isContentEditable
  ) {
    return null;
  }
  let host = element;
  while (host.parentElement?.isContentEditable) {
    host = host.parentElement;
  }
  return host;
}

export function nearestVerticalScrollport(
  viewport: HTMLElement,
): HTMLElement | null {
  for (
    let region: HTMLElement | null = viewport;
    region;
    region = region.parentElement
  ) {
    const { display, overflowY, overscrollBehaviorY } =
      getComputedStyle(region);
    if (display === "contents" || display === "inline") continue;
    const userScrollable = overflowY === "auto" || overflowY === "scroll";
    // An overflowing scrollport still owns the key at either edge.
    if (
      userScrollable &&
      region.clientHeight > 0 &&
      region.scrollHeight > region.clientHeight
    ) {
      return region;
    }
    if (
      (userScrollable || overflowY === "hidden") &&
      (overscrollBehaviorY === "contain" || overscrollBehaviorY === "none")
    ) {
      return null;
    }
  }
  return null;
}

export function isReaderKey(
  event: KeyboardEvent<HTMLElement>,
  viewport: HTMLElement,
): boolean {
  return (
    event.cancelable &&
    !event.defaultPrevented &&
    event.target === viewport &&
    viewport.ownerDocument.activeElement === viewport &&
    !event.altKey &&
    !event.ctrlKey &&
    !event.metaKey &&
    !event.shiftKey &&
    !isImeKey(event.nativeEvent)
  );
}

function readerArrowAxis(
  event: KeyboardEvent<HTMLElement>,
  viewport: HTMLElement,
): "top" | "left" | null {
  const { key } = event;
  const vertical = key === "ArrowUp" || key === "ArrowDown";
  if (
    (!vertical && key !== "ArrowLeft" && key !== "ArrowRight") ||
    !isReaderKey(event, viewport)
  ) {
    return null;
  }
  return vertical ? "top" : "left";
}

function scrollReaderByArrow(
  event: KeyboardEvent<HTMLElement>,
  scroller: HTMLElement | null,
  axis: "top" | "left",
): void {
  event.preventDefault();
  const delta =
    event.key === "ArrowUp" || event.key === "ArrowLeft"
      ? -WEBKIT_LINE_SCROLL
      : WEBKIT_LINE_SCROLL;
  // A relative scroll preserves the step while the reader measures content.
  scroller?.scrollBy({ [axis]: delta, behavior: "instant" });
}

export function scrollReaderWithLocalArrow(
  event: KeyboardEvent<HTMLElement>,
  verticalScroll: "local" | "nearest" = "local",
): void {
  const viewport = event.currentTarget;
  const axis = readerArrowAxis(event, viewport);
  if (!axis) return;
  if (viewport.ownerDocument.getSelection()?.isCollapsed === false) return;

  if (axis === "top" && verticalScroll === "nearest") {
    const scroller = nearestVerticalScrollport(viewport);
    if (scroller) scrollReaderByArrow(event, scroller, axis);
    return;
  }

  const { clientHeight, clientWidth, scrollHeight, scrollWidth } = viewport;
  const verticalOverflow = clientHeight > 0 && scrollHeight > clientHeight;
  const horizontalOverflow = clientWidth > 0 && scrollWidth > clientWidth;
  // A horizontal key can otherwise jump to a distant WebKit caret in a tall reader.
  if (verticalOverflow || (axis === "left" && horizontalOverflow)) {
    scrollReaderByArrow(event, viewport, axis);
  }
}

/**
 * A handler on the reader's frame names the reader itself as the `viewport`.
 */
export function scrollReaderWithForeignSelection(
  event: KeyboardEvent<HTMLElement>,
  axes: "vertical" | "both",
  verticalScroll: "local" | "nearest" = "local",
  viewport: HTMLElement = event.currentTarget,
): void {
  const axis = readerArrowAxis(event, viewport);
  if (!axis || (axis === "left" && axes === "vertical")) return;
  const selection = viewport.ownerDocument.getSelection();
  if (selection?.rangeCount !== 1) return;
  const { startContainer, endContainer } = selection.getRangeAt(0);
  const host = editingHost(startContainer);
  if (
    !host ||
    viewport.contains(host) ||
    host.contains(viewport) ||
    editingHost(endContainer) !== host
  ) {
    return;
  }

  // WebKit can send the default arrow action to the editor retaining the selection.
  const scroller =
    axis === "top" && verticalScroll === "nearest"
      ? nearestVerticalScrollport(viewport)
      : viewport;
  scrollReaderByArrow(event, scroller, axis);
}

function rangeWithin(content: Element): Range | null {
  const selection = content.ownerDocument.getSelection();
  if (selection?.rangeCount !== 1) return null;
  const range = selection.getRangeAt(0);
  return content.contains(range.startContainer) &&
    content.contains(range.endContainer)
    ? range
    : null;
}

function lineAt(content: Element, node: Node): HTMLElement | null {
  const element =
    node.nodeType === Node.ELEMENT_NODE
      ? (node as Element)
      : node.parentElement;
  const line = element?.closest<HTMLElement>(`[${LINE}]`) ?? null;
  return line && content.contains(line) ? line : null;
}

// A boundary in no line stands before the next one, or at the end.
function boundaryOffset(
  content: Element,
  text: string,
  node: Node,
  offset: number,
): number {
  // A reader can leave out the lines that stand before those in view.
  const isSource =
    node === content || (node instanceof Element && node.hasAttribute(SOURCE));
  if (isSource && offset === 0) return 0;
  const rest = content.ownerDocument.createRange();
  rest.setStart(node, offset);
  rest.setEnd(content, content.childNodes.length);
  for (const line of content.querySelectorAll(`[${LINE}]`)) {
    if (rest.comparePoint(line, 0) >= 0) {
      return lineOffset(content, text, line, line, 0);
    }
  }
  return text.length;
}

function lineOffset(
  content: Element,
  text: string,
  line: Element,
  node: Node,
  offset: number,
): number {
  const index = lineIndex(line);
  const lines = text.split("\n");
  // Some readers put the break into its line.
  if (line.textContent.replace(/\n$/, "") !== lines[index]) {
    throw new Error("reader line does not match its presented source");
  }
  const prefix = content.ownerDocument.createRange();
  prefix.setStart(line, 0);
  prefix.setEnd(node, offset);
  const within = prefix.toString().length;
  let start = 0;
  for (let i = 0; i < index; i++) {
    start += lines[i]!.length + 1;
  }
  return start + within;
}

function sourceOffset(
  content: Element,
  text: string,
  node: Node,
  offset: number,
): number {
  const line = lineAt(content, node);
  return line
    ? lineOffset(content, text, line, node, offset)
    : boundaryOffset(content, text, node, offset);
}

function selectsWholeContent(range: Range, content: Element): boolean {
  return (
    range.startContainer === content &&
    range.startOffset === 0 &&
    range.endContainer === content &&
    range.endOffset === content.childNodes.length
  );
}

/**
 * The selected part of a marked reader, as offsets in its text. Marked virtual
 * lines contain exactly their presented text, with or without their break. DOM
 * UTF-16 offsets therefore address the same source, including styled spans,
 * Unicode and blank lines.
 */
export function selectedSourceRange(
  content: Element,
  text: string,
): readonly [start: number, end: number] | null {
  const range = rangeWithin(content);
  if (!range || range.collapsed) return null;
  if (selectsWholeContent(range, content)) return [0, text.length];
  if (!content.matches(MARKED) && !content.querySelector(MARKED)) return null;
  const start = sourceOffset(
    content,
    text,
    range.startContainer,
    range.startOffset,
  );
  const end = sourceOffset(content, text, range.endContainer, range.endOffset);
  if (start > end) {
    throw new Error("reader selection does not map to its presented source");
  }
  return [start, end];
}

/** Copies the selected part of `text` and returns it. */
export function copyReaderSelection(
  event: ClipboardEvent<HTMLElement>,
  text: string,
  content: Element = event.currentTarget,
): string | undefined {
  const reader = event.currentTarget;
  if (
    event.defaultPrevented ||
    !reader.contains(content) ||
    isEditableTarget(reader, event.target)
  ) {
    return;
  }
  const selected = selectedSourceRange(content, text);
  if (!selected) return;
  const copied = text.slice(...selected);
  event.preventDefault();
  event.clipboardData.setData("text/plain", copied);
  return copied;
}

function shadowRootOf(node: Node | undefined): ShadowRoot | null {
  return node instanceof Element ? node.shadowRoot : null;
}

/**
 * What is selected on the page, if anything. A range inside a shadow root is only
 * given to a caller that names the root, so this enters each one it ends in.
 */
export function selectedRange(): StaticRange | undefined {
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
