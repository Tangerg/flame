import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, type ClipboardEvent } from "react";
import { File, useWorkerPool, type FileOptions } from "@pierre/diffs/react";
import type { FileContents } from "@pierre/diffs";
import { useScheme } from "@/lib/appearance";
import { clipboardCodeElement } from "@/lib/clipboard";
import { markReaderLine, selectAllInReader, type CodeSourceProps } from "@flame/ui";
import { room } from "@flame/ui/tokens.stylex";
import { codeLines, columnContent, fileCodeColumn, numberLines, rowNumber } from "./pierreMarkup";
import { CODE_RENDERING, PIERRE_APPEARANCE } from "./pierreAppearance";

// Pierre's syntax theme also paints its host directly.
const APPEARANCE = `${PIERRE_APPEARANCE}
:host { --diffs-bg: transparent; background-color: transparent; }`;

// The source aligns with its caption.
const PLAIN_APPEARANCE = `${APPEARANCE}
[data-line] { padding-inline-start: 0; }`;

// The pinned gutter covers source text when it scrolls horizontally.
const NUMBERED_APPEARANCE = `${APPEARANCE}
:host { --diffs-fg-number-override: var(--muted); }
[data-gutter] { background-color: ${room.sourceFace}; }`;

const styles = stylex.create({
  // Let CodeBody scroll the full width of unwrapped source.
  unwrapped: {
    inlineSize: "max-content",
    minInlineSize: "100%",
    "--diffs-overflow-override": "visible",
  },
});

function shadowSelection(shadow: ShadowRoot): Range | null {
  const selected = shadow.ownerDocument
    .getSelection()
    ?.getComposedRanges({ shadowRoots: [shadow] })[0];
  if (
    !selected ||
    !shadow.contains(selected.startContainer) ||
    !shadow.contains(selected.endContainer)
  ) {
    return null;
  }
  const range = shadow.ownerDocument.createRange();
  range.setStart(selected.startContainer, selected.startOffset);
  range.setEnd(selected.endContainer, selected.endOffset);
  return range.collapsed ? null : range;
}

function selectsWholeContent(range: Range, content: Element | null | undefined): boolean {
  return (
    !!content &&
    range.startContainer === content &&
    range.startOffset === 0 &&
    range.endContainer === content &&
    range.endOffset === content.childNodes.length
  );
}

// Copies the authored source behind each selected row, so the clipboard keeps
// the author's own text rather than the rendered token spans.
function selectedSourceText(shadow: ShadowRoot, range: Range, source: string): string | undefined {
  const sourceLines: string[] = source.match(/[^\n]*\n|[^\n]+$/g) ?? [];
  const parts: string[] = [];
  for (const line of codeLines(shadow)) {
    if (!range.intersectsNode(line)) continue;
    const slice = shadow.ownerDocument.createRange();
    slice.selectNodeContents(line);
    const beyond = range.compareBoundaryPoints(Range.END_TO_END, slice) > 0;
    if (range.compareBoundaryPoints(Range.START_TO_START, slice) > 0) {
      slice.setStart(range.startContainer, range.startOffset);
    }
    if (range.compareBoundaryPoints(Range.END_TO_END, slice) < 0) {
      slice.setEnd(range.endContainer, range.endOffset);
    }
    const prefix = shadow.ownerDocument.createRange();
    prefix.selectNodeContents(line);
    prefix.setEnd(slice.startContainer, slice.startOffset);
    const text = sourceLines[rowNumber(line) - 1];
    if (text === undefined) throw new Error("code selection has no captured source line");
    const offset = prefix.toString().length;
    parts.push(text.slice(offset, beyond ? text.length : offset + slice.toString().length));
  }
  return parts.length ? parts.join("") : undefined;
}

/** Shows source inside the reader of a code block. */
export function PierreCode({
  source,
  language,
  lineRange,
  wrapped = false,
  selectionContentRef,
  onContentRendered,
}: CodeSourceProps) {
  const start = lineRange?.start;
  const end = lineRange?.end;
  const scheme = useScheme();
  if (!useWorkerPool()) throw new Error("code rendering requires its shared worker pool");
  const file = useMemo<FileContents>(
    () => ({
      name: "source",
      contents: source,
      lang: language,
      cacheKey: JSON.stringify([language, source]),
    }),
    [language, source],
  );
  const root = useRef<ShadowRoot | null>(null);
  const options = useMemo<FileOptions<undefined, undefined>>(
    () => ({
      ...CODE_RENDERING,
      themeType: scheme,
      overflow: wrapped ? "wrap" : "scroll",
      disableFileHeader: true,
      disableLineNumbers: end === undefined,
      unsafeCSS: end === undefined ? PLAIN_APPEARANCE : NUMBERED_APPEARANCE,
      onPostRender: (node, _instance, phase) => {
        if (phase === "unmount") {
          root.current = null;
          if (selectionContentRef) selectionContentRef.current = null;
          onContentRendered?.(node, null);
          return;
        }
        const shadow = node.shadowRoot;
        if (!shadow) throw new Error("code renderer omitted its source root");
        root.current = shadow;
        const code = fileCodeColumn(shadow);
        const numbered = code !== null && start !== undefined && end !== undefined;
        if (numbered) numberLines(code, { start, end });
        for (const line of codeLines(shadow)) {
          markReaderLine(line, rowNumber(line) - 1);
        }
        if (selectionContentRef) {
          selectionContentRef.current = numbered ? columnContent(code) : code;
        }
        onContentRendered?.(node, code);
      },
    }),
    [scheme, wrapped, start, end, selectionContentRef, onContentRendered],
  );
  const copy = (event: ClipboardEvent<HTMLElement>) => {
    const shadow = root.current;
    if (!shadow || event.defaultPrevented) return;
    const range = shadowSelection(shadow);
    if (!range) return;
    if (selectsWholeContent(range, selectionContentRef?.current)) {
      event.preventDefault();
      event.clipboardData.setData(
        "text/html",
        clipboardCodeElement(shadow.ownerDocument, source).outerHTML,
      );
      event.clipboardData.setData("text/plain", source);
      return;
    }
    const text = selectedSourceText(shadow, range, source);
    if (text === undefined) return;
    event.preventDefault();
    event.clipboardData.setData("text/plain", text);
  };
  return (
    // Shadow-root selection needs a select-all boundary inside the host reader's tab stop.
    <div
      role="group"
      {...stylex.props(!wrapped && styles.unwrapped)}
      onCopy={copy}
      onKeyDown={(event) => {
        const content = selectionContentRef?.current ?? root.current;
        if (content) selectAllInReader(event, content);
      }}
    >
      <File file={file} options={options} />
    </div>
  );
}
