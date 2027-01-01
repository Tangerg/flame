import type { Element, Nodes, Root } from "hast";
import type { Root as Source } from "mdast";
import { defaultUrlTransform } from "react-markdown";
import rehypeKatex from "rehype-katex";
import remarkParse from "remark-parse";
import remarkRehype from "remark-rehype";
import { unified } from "unified";
import type { VFile } from "vfile";
import {
  isMarkdownFragment,
  rehypeFootnoteLabels,
  rehypeTypesetting,
  remarkCallouts,
} from "@flame/ui";
import type { Translate } from "@/lib/i18n/index";
import { isInlineImage } from "@/lib/inlineImage";
import { rehypeFileRefs } from "./rehypeFileRefs";
import { remarkDataTables } from "./remarkDataTables";
import { remarkListIndent } from "./remarkListIndent";
import { remarkSyntax } from "./remarkSyntax";
import { remarkTableColumns } from "./remarkTableColumns";

declare module "vfile" {
  interface DataMap {
    /** Where in the whole text the part begins that is read. */
    from: number;
    /** More of the text is to come. */
    pending: boolean;
  }
}

declare module "hast" {
  interface ElementData {
    /** What a table was written as. */
    source?: string;
  }
}

/** What a text is read with. */
export interface MarkdownSetting {
  /** Sets the places in this text apart from those in others on the page. */
  prefix: string;
  /** Whether a table may also be written in HTML. */
  dataTables: boolean;
  t: Translate;
}

/** A title opens a section by itself, so a break right before it goes. */
function remarkSections() {
  return (tree: Source) => {
    tree.children = tree.children.filter(
      ({ type }, index) => type !== "thematicBreak" || tree.children[index + 1]?.type !== "heading",
    );
  };
}

/** Places in a part of the text become places in the text. */
function rehypeFrom() {
  const move = (node: Nodes, by: number) => {
    if (node.position) {
      const { start, end } = node.position;
      start.offset! += by;
      end.offset! += by;
    }
    if (!("children" in node)) return;
    for (const child of node.children) {
      move(child, by);
    }
  };
  return (tree: Root, file: VFile) => {
    if (file.data.from) move(tree, file.data.from);
  };
}

/** Draws the formulas. One that is a block of its own keeps its place. */
function rehypeMath() {
  const draw = rehypeKatex({ strict: false });
  return (tree: Root, file: VFile) => {
    const places = tree.children.map(({ position }) => position);
    draw(tree, file);
    for (const [index, node] of tree.children.entries()) {
      node.position ??= places[index];
    }
  };
}

/** Reads a text in two steps: what it says, and the elements that show it. */
export function markdownProcessor({ prefix, dataTables, t }: MarkdownSetting) {
  const syntax = unified()
    .use(remarkParse)
    .use(remarkTableColumns)
    .use(remarkListIndent)
    .use(remarkSyntax)
    .use(dataTables ? [remarkDataTables] : [])
    .use(remarkCallouts)
    .use(remarkSections)
    .freeze();
  const elements = unified()
    .use(remarkRehype, {
      allowDangerousHtml: true,
      clobberPrefix: prefix,
      footnoteLabel: t("message.markdown.footnotes"),
      footnoteBackLabel: (index, reuse) =>
        t("message.markdown.backReference", {
          reference: `${index + 1}${reuse > 1 ? `-${reuse}` : ""}`,
        }),
    })
    .use(rehypeFrom)
    .use(rehypeFootnoteLabels, prefix)
    .use(rehypeFileRefs)
    .use(rehypeTypesetting)
    .use(rehypeMath)
    .freeze();
  return {
    read: (file: VFile) => syntax.runSync(syntax.parse(file), file) as Source,
    show: (source: Source, file: VFile) => elements.runSync(source, file) as Root,
  };
}

const safeAddress = ({ tagName }: Element, address: string) =>
  (tagName === "img" && isInlineImage(address)) || (tagName === "a" && isMarkdownFragment(address))
    ? address
    : defaultUrlTransform(address);

/** HTML is part of the text, addresses are safe ones, and a table knows its source. */
export function finish(node: Root | Element, text: string) {
  for (const [index, child] of node.children.entries()) {
    if (child.type === "raw") node.children[index] = { ...child, type: "text" };
    if (child.type !== "element") continue;
    const { properties, position } = child;
    for (const name of ["href", "src"]) {
      if (name in properties) properties[name] = safeAddress(child, String(properties[name] ?? ""));
    }
    if (child.tagName === "table" && position) {
      child.data = { source: text.slice(position.start.offset, position.end.offset) };
    }
    finish(child, text);
  }
}
