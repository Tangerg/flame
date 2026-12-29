import type { AlignType, Html, Root, Table, TableCell, TableRow, Text } from "mdast";
import { parseFragment, type DefaultTreeAdapterTypes as DOM } from "parse5";
import type { Transformer } from "unified";

const TABLE_OPEN = "<table>";

function elements(parent: DOM.ParentNode) {
  const children: DOM.Element[] = [];
  for (const child of parent.childNodes) {
    if (child.nodeName === "#text" && "value" in child && !child.value.trim()) continue;
    if (!("tagName" in child)) return;
    children.push(child);
  }
  return children;
}

// HTML parsing can drop unmatched tags. Check every tag in the original
// against the small, already validated grid before replacing any source.
function intact(table: DOM.Element, html: string, partial: boolean) {
  const tags = html.matchAll(/<\/?[a-z]/gi);
  function matches(at: { startOffset: number } | undefined) {
    return !!at && tags.next().value?.index === at.startOffset;
  }
  function visit(element: DOM.Element): boolean {
    const bounds = element.sourceCodeLocation;
    // Consecutive rows without a section get an implicit tbody.
    const implied = !bounds && element.tagName === "tbody";
    if (!implied && !matches(bounds?.startTag)) return false;
    for (const child of element.childNodes) {
      if ("tagName" in child && !visit(child)) return false;
    }
    return implied || (partial && !bounds?.endTag) || matches(bounds?.endTag);
  }
  return visit(table) && tags.next().done;
}

function tableRows(table: DOM.Element) {
  const sections = elements(table);
  if (!sections) return;
  const rows: DOM.Element[] = [];
  for (const section of sections) {
    if (section.attrs.length || (section.tagName !== "thead" && section.tagName !== "tbody"))
      return;
    const lines = elements(section);
    if (!lines || (section.tagName === "thead" && (rows.length || lines.length !== 1))) return;
    for (const line of lines) {
      if (line.tagName !== "tr" || line.attrs.length || !line.sourceCodeLocation?.endTag) return;
      rows.push(line);
    }
  }
  return rows;
}

function alignment(cell: DOM.Element): AlignType | undefined {
  const [attribute] = cell.attrs;
  if (!attribute) return null;
  if (cell.attrs.length > 1) return;
  const { name, value } = attribute;
  const align =
    name === "align"
      ? value
      : name === "style" && /^text-align\s*:\s*(\w+)\s*;?$/i.exec(value.trim())?.[1];
  if (!align) return;
  const side = align.toLowerCase();
  if (side === "left" || side === "right" || side === "center") return side;
}

function cellText(text: DOM.TextNode, origin: NonNullable<Html["position"]>["start"]): Text {
  const { value, sourceCodeLocation: at } = text;
  if (!at) return { type: "text", value };
  const point = (line: number, column: number, offset: number) => ({
    line: origin.line + line - 1,
    column: line === 1 ? origin.column + column - 1 : column,
    offset: origin.offset === undefined ? undefined : origin.offset + offset,
  });
  return {
    type: "text",
    value,
    position: {
      start: point(at.startLine, at.startCol, at.startOffset),
      end: point(at.endLine, at.endCol, at.endOffset),
    },
  };
}

// Accept just the grid a Markdown table could express. No markup, attributes or
// URLs pass through to the renderer. Ambiguous content stays in the transcript.
function dataTable(
  html: string,
  position: NonNullable<Html["position"]>,
  partial: boolean,
): Table | undefined {
  let invalid = false;
  const fragment = parseFragment(html, {
    sourceCodeLocationInfo: true,
    onParseError: () => {
      invalid = true;
    },
  });
  if (invalid) return;
  const [table, extra] = elements(fragment) ?? [];
  if (!table || extra || table.tagName !== "table" || table.attrs.length) return;
  const lines = tableRows(table);
  if (!lines) return;
  const align: AlignType[] = [];
  const rows: TableRow[] = [];
  for (const line of lines) {
    const cells = elements(line);
    if (!cells?.length || (rows.length && cells.length !== align.length)) return;
    const children: TableCell[] = [];
    for (const [index, cell] of cells.entries()) {
      if (cell.tagName !== (rows.length ? "td" : "th") || !cell.sourceCodeLocation?.endTag) return;
      const side = alignment(cell);
      if (side === undefined || (side && align[index] && align[index] !== side)) return;
      align[index] ??= side;
      const [text, next] = cell.childNodes;
      if (next || (text && !("value" in text))) return;
      children.push({
        type: "tableCell",
        children: text ? [cellText(text, position.start)] : [],
      });
    }
    rows.push({ type: "tableRow", children });
  }
  if (rows.length < (partial ? 1 : 2) || !intact(table, html, partial)) return;
  return { type: "table", align, children: rows, position };
}

export function remarkDataTables({ pending }: { pending: boolean }): Transformer<Root> {
  return (tree, file) => {
    for (const [index, node] of tree.children.entries()) {
      if (!node.position || (node.type !== "html" && node.type !== "paragraph")) continue;
      const tail = pending && index === tree.children.length - 1;
      if (tail) {
        const start = node.position.start.offset;
        const prefix = file.toString().slice(start).trimStart();
        if (prefix.length < TABLE_OPEN.length && TABLE_OPEN.startsWith(prefix.toLowerCase())) {
          tree.children.pop();
          return;
        }
      }
      if (node.type !== "html" || !/^\s*<table\s*>/i.test(node.value)) continue;
      let source = node.value;
      const partial = tail && !/<\/table\s*>/i.test(source);
      if (partial) {
        // Hold an unfinished row until its width and text are known.
        const complete = /^[\s\S]*<\/tr\s*>/i.exec(source);
        if (!complete) {
          tree.children.pop();
          return;
        }
        source = complete[0] + "</table>";
      }
      if (!/<\/table\s*>\s*$/i.test(source)) continue;
      const table = dataTable(source, node.position, partial);
      if (table) tree.children[index] = table;
    }
  };
}
