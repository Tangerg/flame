import type { Root } from "mdast";
import type { Processor, Transformer } from "unified";
import { tableColumnCount } from "./streamMarkdown";

/**
 * A model can miscount the separator cells. Only reconsider paragraphs rejected
 * by GFM, leaving authored tables, code fences and nested examples alone.
 */
export function remarkTableColumns(
  this: Processor,
  { pending }: { pending: boolean },
): Transformer<Root> {
  return (tree, file) => {
    const source = file.toString();
    let lines: string[] | undefined;
    for (const node of tree.children) {
      if (node.type !== "paragraph" || !node.position) continue;
      const { start, end } = node.position;
      if (start.offset === undefined || source[start.offset] !== "|" || end.line - start.line < 2) {
        continue;
      }
      const [header, rule, ...rows] = source.slice(start.offset, end.offset).split(/\r?\n/);
      if (
        !header?.trimEnd().endsWith("|") ||
        !rule ||
        !/^\|(?:[ \t]*:?-+:?[ \t]*\|)+[ \t]*$/.test(rule)
      ) {
        continue;
      }
      const width = tableColumnCount(header);
      if (width < 2 || Math.abs(tableColumnCount(rule) - width) !== 1) continue;
      // GFM silently drops excess cells. Never guess when the data disagrees.
      const streaming = pending && end.offset === source.length;
      const consistent = rows.every((row, index) => {
        if (!row.trimStart().startsWith("|")) return false;
        const count = tableColumnCount(row);
        return count === width || (streaming && index === rows.length - 1 && count < width);
      });
      const separator = "|" + "-|".repeat(width);
      if (!consistent || separator.length > rule.length) continue;
      // Keep every source offset intact for selection, copy and streaming text.
      lines ??= source.split("\n");
      lines[start.line] = lines[start.line]!.replace(rule, separator.padEnd(rule.length));
    }
    if (lines) return this.parse(lines.join("\n")) as Root;
  };
}
