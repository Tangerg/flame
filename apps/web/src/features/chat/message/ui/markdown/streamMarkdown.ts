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

// Only the parser sees provisional delimiters. Clipboard and item offsets use the source.
export function streamingMarkdown(source: string): MarkdownTail {
  let fence: { marker: string; start: number; body: number } | undefined;
  let blockStart = 0;
  for (const match of source.matchAll(/^ {0,3}(\x60{3,}|~{3,})([^\n]*)/gm)) {
    const marker = match[1]!;
    const end = match.index + match[0].length;
    if (fence) {
      if (marker.startsWith(fence.marker) && !match[2]!.trim()) {
        fence = undefined;
        blockStart = end;
      }
    } else if (marker[0] !== "`" || !match[2]!.includes("`")) {
      fence = { marker, start: match.index, body: end + 1 };
    }
  }
  if (fence) {
    if (source.indexOf("\n", fence.body) < 0) {
      return { markdown: source.slice(0, fence.start), literal: true };
    }
    const last = source.lastIndexOf("\n") + 1;
    const tail = source.slice(last).trimStart();
    return {
      markdown: tail && fence.marker.startsWith(tail) ? source.slice(0, last) : source,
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
