import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useMemo, useRef, type ClipboardEvent, type RefObject } from "react";
import { File, useWorkerPool, type FileOptions } from "@pierre/diffs/react";
import { registerCustomCSSVariableTheme, type FileContents } from "@pierre/diffs";
import { useScheme } from "@/lib/appearance";
import { clipboardCodeElement } from "@/lib/clipboard";
import {
  codeSyntaxColors,
  markQuoteLine,
  markReaderLine,
  selectAllInReader,
  type CodeSourceProps,
} from "@flame/ui";
import {
  codeLines,
  columnContent,
  fileCodeColumn,
  gutterNumberLabels,
  gutterRowNumber,
  rowNumber,
} from "@/lib/highlight/pierreMarkup";

registerCustomCSSVariableTheme("flame-code", codeSyntaxColors);
export const CODE_RENDERING = { preferredHighlighter: "shiki-js" as const, theme: "flame-code" };

const FILE_TARGET_LINE = "data-file-target-line";

// A code block already sits on its frame's card and owns the caption's leading edge.
const CODE_BLOCK_APPEARANCE = `:host { --diffs-bg: transparent; background-color: transparent; }
[data-line] { padding-inline-start: 0; }`;

const styles = stylex.create({
  // Let CodeBody scroll the full width of unwrapped source.
  readerScroll: {
    inlineSize: "max-content",
    minInlineSize: "100%",
    "--diffs-overflow-override": "visible",
  },
});

interface ServedRange {
  startLine: number;
  endLine: number | undefined;
}

// Only the displayed text is absolute. Pierre's attributes still address local rows.
function numberServedLines(code: HTMLElement, { startLine, endLine }: ServedRange): void {
  if (endLine === undefined) return;
  code.style.setProperty("--diffs-min-number-column-width", `${String(endLine).length}ch`);
  for (const label of gutterNumberLabels(code)) {
    const number = gutterRowNumber(label) + startLine - 1;
    const text = number <= endLine ? String(number) : "";
    if (label.textContent !== text) label.textContent = text;
  }
}

// Style only this row so Pierre keeps its ordinary source layout.
function markTargetLine(line: HTMLElement): void {
  line.setAttribute(FILE_TARGET_LINE, "");
  line.style.backgroundColor = "var(--wash-selected)";
  line.style.boxShadow = "inset 2px 0 0 var(--color-accent-text)";
}

function clearTargetLine(line: HTMLElement): void {
  if (!line.hasAttribute(FILE_TARGET_LINE)) return;
  line.removeAttribute(FILE_TARGET_LINE);
  line.style.removeProperty("background-color");
  line.style.removeProperty("box-shadow");
}

// Vertical placement must not pan source behind the sticky gutter.
function centerLine(line: HTMLElement, code: HTMLElement | null): void {
  const left = code?.scrollLeft ?? 0;
  line.scrollIntoView({ block: "center" });
  if (code) code.scrollLeft = left;
}

function shadowSelection(shadow: ShadowRoot): Range | null {
  const selected = shadow.ownerDocument
    .getSelection()
    ?.getComposedRanges({ shadowRoots: [shadow] })[0];
  if (
    !selected ||
    !shadow.contains(selected.startContainer) ||
    !shadow.contains(selected.endContainer)
  )
    return null;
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
// the file's own text rather than the rendered token spans.
function selectedSourceText(
  shadow: ShadowRoot,
  range: Range,
  source: string,
  { startLine, endLine }: ServedRange,
): string | undefined {
  const sourceLines: string[] = source.match(/[^\n]*\n|[^\n]+$/g) ?? [];
  // A served range can end on an empty authored line.
  if (endLine !== undefined && (source === "" || source.endsWith("\n"))) sourceLines.push("");
  const parts: string[] = [];
  for (const line of codeLines(shadow)) {
    const index = rowNumber(line) - 1;
    if ((endLine !== undefined && startLine + index > endLine) || !range.intersectsNode(line))
      continue;
    const slice = shadow.ownerDocument.createRange();
    slice.selectNodeContents(line);
    const beyond = range.compareBoundaryPoints(Range.END_TO_END, slice) > 0;
    if (range.compareBoundaryPoints(Range.START_TO_START, slice) > 0)
      slice.setStart(range.startContainer, range.startOffset);
    if (range.compareBoundaryPoints(Range.END_TO_END, slice) < 0)
      slice.setEnd(range.endContainer, range.endOffset);
    const prefix = shadow.ownerDocument.createRange();
    prefix.selectNodeContents(line);
    prefix.setEnd(slice.startContainer, slice.startOffset);
    const text = sourceLines[index];
    if (text === undefined) throw new Error("code selection has no captured source line");
    const offset = prefix.toString().length;
    parts.push(text.slice(offset, beyond ? text.length : offset + slice.toString().length));
  }
  return parts.length ? parts.join("") : undefined;
}

// Lines past the served read only display; they carry no quote or reader address.
function markServedLine(line: HTMLElement, number: number, index: number, served: boolean): void {
  if (served) {
    markQuoteLine(line, number);
    markReaderLine(line, index);
    return;
  }
  line.removeAttribute("data-quote-line");
  line.removeAttribute("data-reader-line");
}

function releaseReaderRefs(
  ...refs: Array<RefObject<HTMLElement | Element | null> | undefined>
): void {
  for (const ref of refs) if (ref) ref.current = null;
}

function trackSourceScroll(code: HTMLElement, identity: object) {
  let width = code.clientWidth;
  let position = code.scrollLeft;
  let projected = position;
  let active = true;

  const onScroll = () => {
    // Layout can clamp the native position before ResizeObserver measures the column.
    if (width <= 0 || code.clientWidth !== width || code.scrollWidth <= width) return;
    const left = code.scrollLeft;
    if (left === projected) return;
    position = left;
    projected = left;
  };

  const measure = () => {
    if (!active || !code.isConnected) return;
    const nextWidth = code.clientWidth;
    if (nextWidth === width) return;
    width = nextWidth;
    if (width <= 0) return;
    // Let the browser project the saved position into its actual fractional range.
    if (code.scrollLeft !== position) code.scrollTo({ left: position, behavior: "instant" });
    projected = code.scrollLeft;
  };

  const observer = new ResizeObserver(measure);
  observer.observe(code);
  code.addEventListener("scroll", onScroll, { passive: true });
  return {
    code,
    identity,
    measure,
    disconnect() {
      active = false;
      observer.disconnect();
      code.removeEventListener("scroll", onScroll);
    },
  };
}

export function PierreFile({
  presentation = "standalone",
  source,
  language,
  path = "source",
  lineRange,
  targetLine,
  intent,
  shouldCenterTarget,
  wrapped = false,
  selectionContentRef,
  onContentRendered,
  sourceScrollRef,
}: {
  presentation?: "code-block" | "standalone";
  source: string;
  language?: string;
  path?: string;
  lineRange?: { start: number; end: number };
  targetLine?: number;
  intent?: object | null;
  shouldCenterTarget?: () => boolean;
  wrapped?: boolean;
  selectionContentRef?: CodeSourceProps["selectionContentRef"];
  onContentRendered?: CodeSourceProps["onContentRendered"];
  sourceScrollRef?: RefObject<HTMLElement | null>;
}) {
  const isCodeBlock = presentation === "code-block";
  const startLine = lineRange?.start ?? 1;
  const endLine = lineRange?.end;
  const scheme = useScheme();
  const pool = useWorkerPool();
  if (!pool) throw new Error("code rendering requires its shared worker pool");
  const file = useMemo<FileContents>(
    () => ({
      name: path,
      contents: source,
      lang: language,
      cacheKey: JSON.stringify([path, language, source]),
    }),
    [path, language, source],
  );
  const root = useRef<ShadowRoot | null>(null);
  const presentedIntent = useRef<{ file: FileContents; intent: object } | null>(null);
  const served = useMemo<ServedRange>(() => ({ startLine, endLine }), [startLine, endLine]);
  const sourceIdentity = useMemo(
    () => (isCodeBlock ? null : { file, served }),
    [file, isCodeBlock, served],
  );
  const codeScroll = useRef<ReturnType<typeof trackSourceScroll> | null>(null);
  useLayoutEffect(() => {
    // A new source can be waiting on Pierre before its next post-render callback.
    const previous = codeScroll.current;
    if (previous && previous.identity !== sourceIdentity) {
      previous.disconnect();
      codeScroll.current = null;
    }
  }, [sourceIdentity]);
  const options = useMemo<FileOptions<undefined, undefined>>(
    () => ({
      ...CODE_RENDERING,
      themeType: scheme,
      overflow: wrapped ? "wrap" : "scroll",
      disableFileHeader: true,
      disableLineNumbers: endLine === undefined,
      unsafeCSS: isCodeBlock ? CODE_BLOCK_APPEARANCE : undefined,
      onPostRender: (node, _instance, phase) => {
        if (phase === "unmount") {
          codeScroll.current?.disconnect();
          codeScroll.current = null;
          root.current = null;
          releaseReaderRefs(selectionContentRef, sourceScrollRef);
          onContentRendered?.(node, null);
          return;
        }
        const shadow = node.shadowRoot;
        if (!shadow) throw new Error("code renderer omitted its source root");
        root.current = shadow;
        const code = fileCodeColumn(shadow);
        if (code) numberServedLines(code, served);
        for (const line of codeLines(shadow)) {
          const index = rowNumber(line) - 1;
          const number = startLine + index;
          const isServed = endLine === undefined || number <= endLine;
          markServedLine(line, number, index, isServed);
          if (!isServed || number !== targetLine || !intent) {
            clearTargetLine(line);
            continue;
          }
          markTargetLine(line);
          if (presentedIntent.current?.file !== file || presentedIntent.current.intent !== intent) {
            if (shouldCenterTarget?.() ?? true) centerLine(line, code);
            presentedIntent.current = { file, intent };
          }
        }
        const previous = codeScroll.current;
        if (previous?.code === code && previous.identity === sourceIdentity) {
          previous.measure();
        } else {
          previous?.disconnect();
          codeScroll.current =
            sourceIdentity && code ? trackSourceScroll(code, sourceIdentity) : null;
        }
        if (selectionContentRef) {
          selectionContentRef.current = code && endLine !== undefined ? columnContent(code) : code;
        }
        if (sourceScrollRef) sourceScrollRef.current = code;
        onContentRendered?.(node, code);
      },
    }),
    [
      isCodeBlock,
      scheme,
      wrapped,
      served,
      startLine,
      endLine,
      targetLine,
      intent,
      shouldCenterTarget,
      file,
      sourceIdentity,
      selectionContentRef,
      onContentRendered,
      sourceScrollRef,
    ],
  );
  const copy = (event: ClipboardEvent<HTMLElement>) => {
    const shadow = root.current;
    if (!shadow || event.defaultPrevented) return;
    const range = shadowSelection(shadow);
    if (!range) return;
    if (selectsWholeContent(range, selectionContentRef?.current)) {
      event.preventDefault();
      if (isCodeBlock)
        event.clipboardData.setData(
          "text/html",
          clipboardCodeElement(shadow.ownerDocument, source).outerHTML,
        );
      event.clipboardData.setData("text/plain", source);
      return;
    }
    const text = selectedSourceText(shadow, range, source, served);
    if (text === undefined) return;
    event.preventDefault();
    event.clipboardData.setData("text/plain", text);
  };
  return (
    // Shadow-root selection needs a select-all boundary inside the host reader's tab stop.
    <div
      role="group"
      {...stylex.props(isCodeBlock && !wrapped && styles.readerScroll)}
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
