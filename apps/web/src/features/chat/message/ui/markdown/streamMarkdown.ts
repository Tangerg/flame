import { markdownFences, openBodyEnd, type Fence } from "./markdownFences";
import type { Element, Root } from "hast";
import { rewriteTextNodes } from "./rewriteTextNodes";

interface MarkdownTail {
  markdown: string;
  literal?: boolean;
  codeStart?: number;
}

// A line that has only opened a block. It waits for its text: "-" alone would also turn the line
// above into a heading.
const ONLY_OPENED = /^[\s>]*(?:[-+*]|\d{1,9}[.)]?|#{1,6}|-+|=+)?(?:\s+\[[ xX]?\]?)?\s*$/;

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

/**
 * Markdown owns nesting. Offsets in the source index start at the line,
 * while the parser reports the opening marker after any indentation.
 */
export function rehypeAssistantFences() {
  return (tree: Root) => {
    for (const block of tree.children) {
      if (block.type !== "element" || block.tagName !== "pre") continue;
      const code = block.children[0];
      const start = block.position?.start;
      if (code?.type === "element" && code.tagName === "code" && start?.offset !== undefined) {
        code.properties.dataFenceStart = start.offset - start.column + 1;
      }
    }
  };
}

/** Pairs each renderable fence with a stable identity and the body prefix safe to publish. */
export function renderFences(
  source: string,
  identity: (start: number, language: string) => object,
) {
  const blocks = new Map<
    number,
    { identity: object; language: string; text: string; closed: boolean }
  >();
  let through = 0;
  for (const { language, marker, start, body, close } of markdownFences(source)) {
    if (!language || body > source.length) continue;
    const end = close?.start ?? openBodyEnd(source, marker);
    blocks.set(start, {
      identity: identity(start, language),
      language,
      text: source.slice(body, end),
      closed: !!close,
    });
    through = close?.end ?? source.length;
  }
  return { blocks, through };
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
    return {
      markdown: source.slice(0, openBodyEnd(source, fence.marker)),
      codeStart: fence.body,
      literal: true,
    };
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
  return closeInline(source, start);
}

/** Maps newly revealed text to source positions, leaving independently rendered content alone. */
export function rehypeStreamText(first: number, source: string) {
  return (tree: Root) => {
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
  };
}
