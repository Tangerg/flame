import { markdownFences, openBodyEnd, type Fence } from "./markdownFences";
import type { Element, Root } from "hast";
import { rewriteTextNodes } from "./rewriteTextNodes";

interface MarkdownTail {
  markdown: string;
  literal?: boolean;
  /** The code of a fence that is still open. */
  code?: { start: number; text: string };
}

// A line that has only opened a block. It waits for its text: "-" alone would also turn the line
// above into a heading.
const ONLY_OPENED = /^[\s>]*(?:[-+*]|\d{1,9}[.)]?|#{1,6}|-+|=+)?(?:\s+\[[ xX]?\]?)?\s*$/;
const ITEM = /^[ \t>]*(?:[-+*]|\d{1,9}[.)])[ \t]/gm;

function closeInline(
  source: string,
  start: number,
  context: "prose" | "cell" = "prose",
): MarkdownTail {
  const line = source.slice(start);
  const stack: string[] = [];
  for (const match of line.matchAll(/\\.|\x60+|\*{1,3}|_{1,3}/g)) {
    const marker = match[0];
    if (marker.startsWith("\\")) continue;
    const open = stack.at(-1);
    if (open?.startsWith("`")) {
      if (open === marker) stack.pop();
      continue;
    }
    const before = line[match.index - 1] ?? "";
    const after = line[match.index + marker.length] ?? "";
    if (marker.startsWith("_") && /[\p{L}\d]/u.test(before) && /[\p{L}\d]/u.test(after)) continue;
    if (open === marker && before.trim()) {
      stack.pop();
    } else if (!after) {
      source = source.slice(0, start + match.index);
    } else if (after.trim() && (marker[0] !== "_" || !/[\p{L}\d]/u.test(before))) {
      stack.push(marker);
    }
  }
  const last = source.lastIndexOf("\n") + 1;
  if (context === "prose" && ONLY_OPENED.test(source.slice(last))) source = source.slice(0, last);
  const suffix = stack.reverse().join("");
  return {
    markdown: suffix ? source.trimEnd() + suffix : source,
    literal: context === "cell" || suffix.startsWith("`"),
  };
}

// An escaped pipe belongs to its cell. Keep the indices in the source.
function tableDelimiters(row: string) {
  return row.replace(/\\./g, "__");
}

/** Counts cells after excluding escaped pipes and optional edge delimiters. */
export function tableColumnCount(row: string) {
  return tableDelimiters(row.trim())
    .replace(/^\||\|$/g, "")
    .split("|").length;
}

/** A fence that a plugin draws. */
export interface RenderFence {
  /** Stays the same while the fence is written. */
  identity: object;
  language: string;
  /** As much of its body as is sure to be part of it. */
  text: string;
  closed: boolean;
}

/** The fences of a text that plugins draw, by the place of each. */
export type RenderFences = ReadonlyMap<number, RenderFence>;

const NO_FENCES: RenderFences = new Map();

/** How far a text goes with the last fence that a plugin draws. */
export function renderFencesEnd(source: string): number {
  let end = 0;
  for (const { language, body, close } of markdownFences(source)) {
    if (language && body <= source.length) end = close?.end ?? source.length;
  }
  return end;
}

/**
 * The fences plugins draw in a text. KNOWN holds what was read last of each text: a fence, and all
 * of them together, are the same objects until something new comes for one.
 */
export function renderFences(
  source: string,
  known: Map<string, RenderFences>,
  streamId = "",
): RenderFences {
  const before = known.get(streamId) ?? NO_FENCES;
  const fences = new Map<number, RenderFence>();
  for (const { language, marker, start, body, close } of markdownFences(source)) {
    if (!language || body > source.length) continue;
    const text = source.slice(body, close?.start ?? openBodyEnd(source, marker));
    const closed = !!close;
    let fence = before.get(start);
    if (fence?.language !== language) fence = undefined;
    if (fence?.text !== text || fence.closed !== closed) {
      fence = { identity: fence?.identity ?? Object.freeze({}), language, text, closed };
    }
    fences.set(start, fence);
  }
  if (
    fences.size === before.size &&
    fences.entries().every(([start, fence]) => before.get(start) === fence)
  ) {
    return before;
  }
  known.set(streamId, fences);
  return fences;
}

/** Only the parser sees provisional delimiters. Clipboard and item offsets use the source. */
export function streamingMarkdown(source: string): MarkdownTail {
  let fence: Fence | undefined;
  let blockStart = 0;
  for (const range of markdownFences(source)) {
    if (range.close) {
      blockStart = range.close.end;
    } else {
      fence = range;
    }
  }
  if (fence) {
    if ((!fence.language || fence.body > source.length) && source.indexOf("\n", fence.body) < 0) {
      return { markdown: source.slice(0, fence.start), literal: true };
    }
    const markdown = source.slice(0, openBodyEnd(source, fence.marker));
    const text = markdown.slice(fence.body).replace(/\n$/, "");
    return { markdown, code: { start: fence.body, text }, literal: true };
  }
  const paragraphBreak = source.lastIndexOf("\n\n");
  const start = Math.max(blockStart, paragraphBreak < 0 ? 0 : paragraphBreak + 2);
  const lines = source.slice(start).split("\n");
  // A table can start directly below a heading or a line of prose.
  const index =
    tableColumnCount(lines[0]!) > 1 ? 0 : lines.findIndex((line) => /^ {0,3}\|/.test(line));
  if (index >= 0) {
    const header = lines[index]!;
    const leadingPipe = header.trimStart().startsWith("|");
    const rule = lines[index + 1];
    const writingHeader = leadingPipe && rule === undefined;
    const writingRule = lines.length === index + 2 && /^[|:\s-]*$/.test(rule!);
    if (writingHeader || writingRule) {
      // Wait for alignment without hiding a line that already appeared as prose.
      const visible = lines.slice(0, leadingPipe ? index : index + 1);
      return { markdown: source.slice(0, start) + visible.join("\n"), literal: true };
    }
    if (rule && /^\s*\|?\s*:?-+/.test(rule)) {
      const row = lines.at(-1)!;
      const lastPipe = tableDelimiters(row).lastIndexOf("|");
      return closeInline(source, source.length - row.length + lastPipe + 1, "cell");
    }
  }
  // What an item leaves open stays open once the next one begins.
  const item = [...source.slice(start).matchAll(ITEM)].at(-1);
  return closeInline(source, start + (item?.index ?? 0));
}

/** Marks the text that has just come with its place, leaving independently rendered content alone. */
export function markArrivals(tree: Root, first: number, source: string) {
  rewriteTextNodes(
    tree,
    (node) => node.tagName === "pre" || node.tagName === "math" || node.tagName === "svg",
    (value, parent, node) => {
      const inline = parent.type === "element" && parent.tagName === "code";
      // Inline code has a position on the enclosing element, including its backticks.
      let offset = node.position?.start.offset;
      if (inline && offset === undefined && parent.position) {
        const start = parent.position.start.offset;
        if (start !== undefined) offset = source.indexOf(value, start);
      }
      if (offset === undefined || offset < 0 || offset + value.length <= first || !value.trim()) {
        return null;
      }
      const span: Element = {
        type: "element",
        tagName: "span",
        properties: { dataStreamOffset: offset },
        children: [node],
      };
      return [span];
    },
  );
}
