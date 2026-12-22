import type { Element, Root } from "hast";
import { rewriteTextNodes } from "./rewriteTextNodes";

interface MarkdownTail {
  markdown: string;
  literal?: boolean;
  codeStart?: number;
}

function closeInline(source: string, start: number): MarkdownTail {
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
    if (open === marker && before.trim()) stack.pop();
    else if (!after) source = source.slice(0, start + match.index);
    else if (after.trim() && (marker[0] !== "_" || !/[\p{L}\d]/u.test(before))) stack.push(marker);
  }
  const suffix = stack.reverse().join("");
  return {
    markdown: suffix ? source.trimEnd() + suffix : source,
    literal: suffix.startsWith("`"),
  };
}

export function tableColumnCount(row: string) {
  return row
    .trim()
    .replace(/\\./g, "_")
    .replace(/^\||\|$/g, "")
    .split("|").length;
}

interface Fence {
  marker: string;
  start: number;
  body: number;
  language?: string;
  close?: { start: number; end: number };
}

function* markdownFences(source: string): Generator<Fence> {
  let fence: Fence | undefined;
  for (const match of source.matchAll(/^ {0,3}(\x60{3,}|~{3,})([^\n]*)/gm)) {
    const marker = match[1]!;
    const info = match[2]!.trim();
    const end = match.index + match[0].length;
    if (fence) {
      if (marker.startsWith(fence.marker) && !info) {
        yield { ...fence, close: { start: match.index, end } };
        fence = undefined;
      }
    } else if (marker[0] !== "`" || !info.includes("`")) {
      const language = /^([a-z0-9][a-z0-9_+-]*)[ \t]+render$/.exec(info)?.[1];
      fence = { marker, start: match.index, body: end + 1, language };
    }
  }
  if (fence) yield fence;
}

function openBodyEnd(source: string, marker: string) {
  const last = source.lastIndexOf("\n") + 1;
  const tail = source.slice(last).trim();
  return tail && marker.startsWith(tail) ? last : source.length;
}

// Markdown owns nesting. Offsets in the source index start at the line,
// while the parser reports the opening marker after any indentation.
export function rehypeAssistantFences() {
  return (tree: Root) => {
    for (const block of tree.children) {
      if (block.type !== "element" || block.tagName !== "pre") continue;
      const code = block.children[0];
      const start = block.position?.start;
      if (code?.type === "element" && code.tagName === "code" && start?.offset !== undefined)
        code.properties.dataFenceStart = start.offset - start.column + 1;
    }
  };
}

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

// Only the parser sees provisional delimiters. Clipboard and item offsets use the source.
export function streamingMarkdown(source: string): MarkdownTail {
  let fence: Fence | undefined;
  let blockStart = 0;
  for (const range of markdownFences(source)) {
    if (range.close) blockStart = range.close.end;
    else fence = range;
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
  const paragraph = source.slice(start);
  const lines = paragraph.split("\n");
  const header = lines[0]!.trim();
  if (header.startsWith("|") && lines.length === 1)
    return { markdown: source.slice(0, start), literal: true };
  const columns = tableColumnCount(header);
  if (columns > 1 || header.startsWith("|")) {
    if (lines.length === 2 && /^[|:\s-]*$/.test(lines[1]!)) {
      return {
        markdown: source.slice(0, source.lastIndexOf("\n") + 1) + "|" + "---|".repeat(columns),
        literal: true,
      };
    }
    if (/^\s*\|?\s*:?-+/.test(lines[1]!)) return { markdown: source, literal: true };
  }
  return closeInline(source, start);
}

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
        if (offset === undefined || offset < 0 || offset + value.length <= first || !value.trim())
          return null;
        const code = parent.type === "element" && ["code", "th", "td"].includes(parent.tagName);
        const span: Element = {
          type: "element",
          tagName: "span",
          properties: { dataStreamOffset: offset, dataStreamCode: code ? "" : undefined },
          children: [node],
        };
        return [span];
      },
    );
  };
}
