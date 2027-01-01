import { clipboardCode, readingTextPresentation } from "@flame/ui";

/** Marks a Markdown text, in a message or on its own. */
export const MARKDOWN_ROOT = { "data-markdown": "" } as const;

/** The Markdown text that an element stands in. */
export function markdownAround(element: Element): Element | null {
  return element.closest("[data-markdown]");
}

const COPY = "data-copy";
const TEXT = "data-copy-text";

/** Marks what is no part of the text that it stands in. */
export const notCopied = { [COPY]: "none" };

/** Marks what is taken along only as a whole, and as this text. */
export const copiedAs = (text: string) => ({ [TEXT]: text });

/** Marks code. What is selected of it is taken along, or all of a source that it does not show. */
export const copiedAsCode = (source?: string) => ({ [COPY]: "code", [TEXT]: source });

const CODE = `[${COPY}="code"]`;
const UNREAD = `style,script,[hidden],[inert],[aria-hidden="true"],[${COPY}="none"]`;
const BOX = "[role=checkbox]";
/** What cannot be taken apart. */
const WHOLE = `.katex,[data-footnote-ref],${BOX},[${TEXT}]`;
const BLOCK = `p,h1,h2,h3,h4,h5,h6,:not(li)>ul,:not(li)>ol,pre,blockquote,table,section,.katex-display,${CODE}`;
const LINE = "ul,ol,li,tr,div,br";

/** Letters of an excerpt and the node that they stand for. The space between blocks has none. */
export interface Piece {
  text: string;
  node?: Text | Element;
  offset?: number;
}

const elementOf = (node: Node) => (node instanceof Element ? node : node.parentElement);

/** Which letters of a text are selected. */
function selectedPart(text: Text, range?: Range): [from: number, to: number] {
  if (!range) return [0, text.length];
  if (!range.intersectsNode(text)) return [0, 0];
  return [
    text === range.startContainer ? range.startOffset : 0,
    text === range.endContainer ? range.endOffset : text.length,
  ];
}

/**
 * The selection from its first letter to its last one. A triple click reaches into the next block,
 * and what cannot be taken apart is selected whole.
 */
export function selectedExcerpt(selection: Selection): Range | undefined {
  if (!selection.rangeCount) return;
  const selected = selection.getRangeAt(0);
  const root = selected.commonAncestorContainer;
  const nodes = document.createTreeWalker(root);
  let excerpt: Range | undefined;
  for (let node: Node | null = root; node; node = nodes.nextNode()) {
    const isPicture = node instanceof HTMLImageElement && selected.intersectsNode(node);
    const [from, to] = node instanceof Text ? selectedPart(node, selected) : [0, 0];
    if (!isPicture && !node.nodeValue?.slice(from, to).trim()) continue;
    const whole = elementOf(node)?.closest(WHOLE) ?? (isPicture && node);
    if (!excerpt) {
      excerpt = document.createRange();
      if (whole) {
        excerpt.setStartBefore(whole);
      } else {
        excerpt.setStart(node, from);
      }
    }
    if (whole) {
      excerpt.setEndAfter(whole);
    } else {
      excerpt.setEnd(node, to);
    }
  }
  if (excerpt) startWithBox(excerpt);
  return excerpt;
}

/** More than a part of a task has its box, which stands before the first letter. */
function startWithBox(excerpt: Range) {
  const task = elementOf(excerpt.startContainer)?.closest("li");
  const box = task?.firstElementChild;
  if (!box?.matches(BOX) || task?.contains(excerpt.endContainer)) return;
  const between = document.createRange();
  between.setStartAfter(box);
  between.setEnd(excerpt.startContainer, excerpt.startOffset);
  if (!between.toString().trim()) excerpt.setStartBefore(box);
}

/** Whether an excerpt comes from one Markdown text. */
export function isOfMarkdown(excerpt: Range): boolean {
  const element = elementOf(excerpt.commonAncestorContainer);
  return !!element && !!markdownAround(element);
}

/** Whether an excerpt comes from one block of code, which copies by itself. */
export function isOfCode(excerpt: Range): boolean {
  return !!elementOf(excerpt.commonAncestorContainer)?.closest(CODE);
}

/** The text of something that cannot be taken apart. */
function wholeText(element: Element): string {
  const text = element.getAttribute(TEXT);
  if (text !== null) return text;
  if (element.matches(BOX)) return element.ariaChecked === "true" ? "[x] " : "[ ] ";
  const formula = element.querySelector("annotation")?.textContent.trim();
  if (!formula) return `[${element.textContent}]`;
  const mark = element.querySelector("math[display=block]") ? "$$" : "$";
  return mark + formula + mark;
}

function ordinalOf(item: Element): number {
  const list = item.parentElement as HTMLOListElement;
  return list.start + [...list.children].filter((one) => one.localName === "li").indexOf(item);
}

/**
 * Reads what a part of the page says, or what is selected of it: a formula in TeX, a table as cells
 * with tabs between them, and lists with their marks.
 */
export function readExcerpt(root: Node, range?: Range): Piece[] {
  const pieces: Piece[] = [];
  let gap = "";
  let margin = "";
  let mark: Piece | undefined;
  let isCode = !!elementOf(root)?.closest(`pre,${CODE}`);
  let isCell = false;

  function setApart(by: string) {
    if (isCell) {
      gap ||= by && " ";
    } else if (gap === " " || by.length > gap.length) {
      gap = by || gap;
    }
  }

  function write(piece: Piece) {
    if (!piece.text) return;
    if (pieces.length && gap) {
      pieces.push({ text: gap === " " ? gap : gap + margin.slice(mark?.text.length) });
    }
    gap = "";
    if (mark) pieces.push(mark);
    mark = undefined;
    pieces.push(piece);
  }

  function readText(node: Text) {
    const first = node.data.search(/\S/);
    if (first < 0 && !isCode) {
      gap ||= " ";
      return;
    }
    const [from, to] = selectedPart(node, range);
    // The mark of an item belongs to its first letter.
    if (first >= 0 && (first < from || first >= to)) mark = undefined;
    write({ text: node.data.slice(from, to), node, offset: from });
  }

  function readRow(row: HTMLTableRowElement) {
    const cells = [...row.cells].filter((cell) => !range || range.intersectsNode(cell));
    for (const [index, cell] of cells.entries()) {
      if (index) write({ text: "\t" });
      isCell = true;
      cell.childNodes.forEach(read);
      isCell = false;
      gap = "";
    }
  }

  function readItem(item: HTMLLIElement) {
    const isNumbered = item.parentElement instanceof HTMLOListElement;
    const own = isNumbered ? `${ordinalOf(item)}. ` : "- ";
    mark = { text: (mark?.text ?? "") + own, node: item };
    margin += " ".repeat(own.length);
    item.childNodes.forEach(read);
    mark = undefined;
  }

  function read(node: Node) {
    if (node instanceof Text) {
      readText(node);
      return;
    }
    if (!(node instanceof Element) || node.matches(UNREAD) || readingTextPresentation(node)) return;
    const around = node.matches(BLOCK) ? "\n\n" : node.matches(LINE) ? "\n" : "";
    const outside = { margin, isCode };
    if (node.matches(`table,pre,${CODE}`)) margin = "";
    isCode ||= node.matches(`pre,${CODE}`);
    setApart(around);
    if (node.matches(WHOLE)) {
      if (!range || range.intersectsNode(node)) {
        write({ text: wholeText(node), node });
      } else {
        mark = undefined;
      }
    } else if (node instanceof HTMLTableRowElement) {
      readRow(node);
    } else if (node instanceof HTMLLIElement && node !== root) {
      readItem(node);
    } else {
      node.childNodes.forEach(read);
    }
    setApart(around);
    ({ margin, isCode } = outside);
  }

  read(root);
  return pieces;
}

export function excerptText(excerpt: Range): string {
  const pieces = readExcerpt(excerpt.commonAncestorContainer, excerpt);
  return pieces
    .map(({ text }) => text)
    .join("")
    .trimEnd();
}

/** An excerpt as rich text, in the list or the table that it comes from. */
export function excerptHTML(excerpt: Range): string {
  const part = document.createElement("div");
  part.append(excerpt.cloneContents());
  let around = elementOf(excerpt.commonAncestorContainer);
  while (around?.matches("ul,ol,table,thead,tbody,tr")) {
    const copy = document.createElement(around.localName);
    copy.append(...part.childNodes);
    part.append(copy);
    around = around.parentElement;
  }

  // A list whose first items stay behind goes on counting.
  const path: Node[] = [];
  for (let at: Node | null = excerpt.startContainer; at && at !== around; at = at.parentNode) {
    path.unshift(at);
  }
  let twin: Node | null = part;
  for (const list of path) {
    twin = twin?.firstChild ?? null;
    if (!(list instanceof HTMLOListElement && twin instanceof HTMLOListElement)) continue;
    const first = [...list.children].find((item) => excerpt.intersectsNode(item));
    if (first) twin.start = ordinalOf(first);
  }

  for (const element of part.querySelectorAll("*")) {
    if (element.matches(UNREAD) || readingTextPresentation(element)) element.remove();
  }
  for (const whole of part.querySelectorAll(WHOLE)) {
    const text = wholeText(whole);
    whole.replaceWith(whole.matches(CODE) ? clipboardCode(text) : text);
  }
  for (const code of part.querySelectorAll(CODE)) {
    code.replaceWith(clipboardCode(code.textContent));
  }
  return part.innerHTML;
}
