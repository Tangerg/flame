import { clipboardCodeElement } from "@/lib/clipboard";

const ROOT_ATTR = "data-markdown-copy-root";
export const MARKDOWN_COPY_ROOT = { [ROOT_ATTR]: "" } as const;
const ROOT_SELECTOR = `[${ROOT_ATTR}]`;

const COPY_ATTR = "data-markdown-copy";

const COPY_TEXT_ATTR = "data-markdown-copy-text";

const COPY_SELECTOR = `[${COPY_ATTR}]`;

const EXCLUDED_SELECTOR = `[${COPY_ATTR}="exclude"], .sr-only, [aria-hidden="true"]`;

const BLOCK_ELEMENTS = new Set([
  "BLOCKQUOTE",
  "DIV",
  "H1",
  "H2",
  "H3",
  "H4",
  "H5",
  "H6",
  "LI",
  "P",
  "PRE",
]);

interface MarkdownClipboardPayload {
  plainText: string;
  htmlText: string;
}

function closestCopyElement(node: Node): Element | null {
  const element = node instanceof Element ? node : node.parentElement;
  return element?.closest(COPY_SELECTOR) ?? null;
}

function textFromNode(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? "";
  if (!(node instanceof Element)) return "";

  if (node.tagName === "TABLE") {
    return Array.from(node.querySelectorAll("tr"))
      .map((row) =>
        Array.from(row.children)
          .filter((cell) => cell.tagName === "TH" || cell.tagName === "TD")
          .map((cell) => Array.from(cell.childNodes).map(textFromNode).join("").trim())
          .join("\t"),
      )
      .join("\n");
  }
  if (node.tagName === "BR") return "\n";

  const text = Array.from(node.childNodes).map(textFromNode).join("");
  return BLOCK_ELEMENTS.has(node.tagName) ? `${text}\n` : text;
}

function sanitizeFragment(fragment: DocumentFragment): void {
  for (const excluded of Array.from(fragment.querySelectorAll(EXCLUDED_SELECTOR))) {
    excluded.remove();
  }
  for (const block of Array.from(fragment.querySelectorAll(`[${COPY_ATTR}="code-block"]`))) {
    const text = block.getAttribute(COPY_TEXT_ATTR) ?? block.textContent ?? "";
    block.replaceWith(clipboardCodeElement(fragment.ownerDocument, text));
  }
  for (const mention of fragment.querySelectorAll(`[${COPY_ATTR}="file-mention"]`)) {
    mention.replaceWith(mention.getAttribute(COPY_TEXT_ATTR) ?? mention.textContent ?? "");
  }
}

function markdownSelectionPayload(
  root: HTMLElement,
  selection: Selection,
): MarkdownClipboardPayload | null {
  const range = selection.getRangeAt(0);
  if (!root.contains(range.startContainer) || !root.contains(range.endContainer)) return null;

  const startBlock = closestCopyElement(range.startContainer);
  const endBlock = closestCopyElement(range.endContainer);
  let fileMention: Element | null = null;
  if (startBlock && startBlock === endBlock && root.contains(startBlock)) {
    const kind = startBlock.getAttribute(COPY_ATTR);
    if (kind === "exclude") return null;
    if (kind === "code-block") {
      const plainText = startBlock.getAttribute(COPY_TEXT_ATTR) ?? range.toString();
      const htmlText = clipboardCodeElement(root.ownerDocument, plainText).outerHTML;
      return { plainText, htmlText };
    }
    if (kind === "file-mention") fileMention = startBlock;
  }

  const fragment = range.cloneContents();
  // cloneContents omits the common ancestor. Restore only the table structure
  // around a multi-cell selection so both TSV and rich paste retain the grid.
  let ancestor: Node | null = range.commonAncestorContainer;
  while (
    ancestor instanceof HTMLTableRowElement ||
    ancestor instanceof HTMLTableSectionElement ||
    ancestor instanceof HTMLTableElement
  ) {
    const wrapper = root.ownerDocument.createElement(ancestor.localName);
    wrapper.append(fragment);
    fragment.append(wrapper);
    ancestor = ancestor.parentNode;
  }
  if (fileMention) fragment.replaceChildren(fileMention.cloneNode(true));
  sanitizeFragment(fragment);
  const plainText = Array.from(fragment.childNodes).map(textFromNode).join("").trim();
  if (!plainText) return null;
  const wrapper = root.ownerDocument.createElement("div");
  wrapper.append(fragment.cloneNode(true));
  return { plainText, htmlText: wrapper.innerHTML };
}

export function installMarkdownCopy(document: Document): () => void {
  const onCopy = (event: ClipboardEvent) => {
    if (event.defaultPrevented || !event.clipboardData) return;
    const selection = document.getSelection();
    if (!selection || selection.rangeCount === 0 || selection.isCollapsed) return;
    const start = selection.getRangeAt(0).startContainer;
    const element = start instanceof Element ? start : start.parentElement;
    const root = element?.closest<HTMLElement>(ROOT_SELECTOR);
    if (!root) return;
    const payload = markdownSelectionPayload(root, selection);
    if (!payload) return;
    event.clipboardData.setData("text/html", payload.htmlText);
    event.clipboardData.setData("text/plain", payload.plainText);
    event.preventDefault();
  };
  document.addEventListener("copy", onCopy, true);
  return () => document.removeEventListener("copy", onCopy, true);
}
