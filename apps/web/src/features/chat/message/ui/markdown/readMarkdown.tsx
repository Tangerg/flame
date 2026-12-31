import type { Element, Nodes, Root, RootContent } from "hast";
import { toJsxRuntime } from "hast-util-to-jsx-runtime";
import type { Root as Source } from "mdast";
import { cloneElement, useState, type ComponentProps, type ReactElement } from "react";
import { defaultUrlTransform } from "react-markdown";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import rehypeKatex from "rehype-katex";
import remarkParse from "remark-parse";
import remarkRehype from "remark-rehype";
import { unified } from "unified";
import { EXIT, visit } from "unist-util-visit";
import { VFile } from "vfile";
import {
  isMarkdownFragment,
  rehypeFootnoteLabels,
  rehypeTypesetting,
  remarkCallouts,
} from "@flame/ui";
import type { Translate } from "@/lib/i18n/index";
import { isInlineImage } from "@/lib/inlineImage";
import type { RevealedText } from "@/ui/atoms/stream-reveal";
import {
  fenceCode,
  fenceText,
  markdownComponents,
  MarkdownFence,
  MarkdownStream,
  type BlockStream,
} from "./markdownComponents";
import { rehypeFileRefs } from "./rehypeFileRefs";
import { remarkDataTables } from "./remarkDataTables";
import { remarkSyntax } from "./remarkSyntax";
import { remarkTableColumns } from "./remarkTableColumns";
import { markArrivals, streamingMarkdown } from "./streamMarkdown";

declare module "vfile" {
  interface DataMap {
    /** Where in the whole text the part begins that is read. */
    from: number;
    /** More of the text is to come. */
    pending: boolean;
    /** It holds a definition. */
    defines: boolean;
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

export interface MarkdownInput extends MarkdownSetting {
  view: RevealedText;
  /** More of the text is to come. */
  pending: boolean;
}

interface MarkdownReading {
  input: MarkdownInput;
  processor: ReturnType<typeof markdownProcessor>;
  blocks: readonly ReactElement<ComponentProps<typeof MarkdownBlock>>[];
  /** How many of the blocks stay as they are, whatever comes, and where the next one begins. */
  final: number;
  from: number;
  /** A definition has its say about the text before it, so a text with one is read as a whole. */
  defines: boolean;
  /** Where the code begins that the last block shows just as it stands, once all else is at rest. */
  codeStart?: number;
}

/** A title opens a section by itself, so a break right before it goes. */
function remarkSections() {
  return (tree: Source) => {
    tree.children = tree.children.filter(
      ({ type }, index) => type !== "thematicBreak" || tree.children[index + 1]?.type !== "heading",
    );
  };
}

function remarkDefinitions() {
  return (tree: Source, file: VFile) => {
    visit(tree, ({ type }) => {
      if (type !== "definition" && type !== "footnoteDefinition") return;
      file.data.defines = true;
      return EXIT;
    });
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

function markdownProcessor({ prefix, dataTables, t }: MarkdownSetting) {
  return unified()
    .use(remarkParse)
    .use(remarkTableColumns)
    .use(remarkSyntax)
    .use(dataTables ? [remarkDataTables] : [])
    .use(remarkCallouts)
    .use(remarkSections)
    .use(remarkDefinitions)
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
}

const safeAddress = ({ tagName }: Element, address: string) =>
  (tagName === "img" && isInlineImage(address)) || (tagName === "a" && isMarkdownFragment(address))
    ? address
    : defaultUrlTransform(address);

/** HTML is part of the text, addresses are safe ones, and a table knows its source. */
function finish(node: Root | Element, text: string) {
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

/** Where the first line of a block begins. What the parser adds at the end stands nowhere. */
function startOf({ position }: RootContent): number | undefined {
  return position && position.start.offset! - position.start.column + 1;
}

const isBreak = (node: RootContent) => node.type === "text" && !node.position;

const isElement = (node: RootContent | undefined, tagName: string): node is Element =>
  node?.type === "element" && node.tagName === tagName;

/**
 * Whether a block and the one before it have no say in each other. The parser lets those with no
 * blank line between them have one, and those next to indented code. A break waits for the block
 * behind it, which may still turn into a title.
 */
function standsAlone(before: RootContent | undefined, block: RootContent, text: string) {
  if (!before?.position || !block.position || isElement(before, "hr")) return false;
  const start = block.position.start.offset!;
  return (
    text.slice(before.position.end.offset, start).split("\n").length > 2 &&
    [before.position.start.offset!, start].every((at) => text[at]!.trim())
  );
}

/** The code of a fence that stands at the edge, where each line of it is read as it was written. */
function codeIn(block: RootContent | undefined) {
  const code = fenceCode(block);
  return code && block?.position?.start.column === 1 ? fenceText(code) : undefined;
}

const AS_ELEMENTS = {
  Fragment,
  jsx,
  jsxs,
  components: markdownComponents,
  ignoreInvalidStyle: true,
  passKeys: true,
  passNode: true,
} as const;

/** One block of a text, with the break before it. */
function MarkdownBlock({
  node,
  opensText,
  stream,
}: {
  node: RootContent;
  opensText: boolean;
  stream?: BlockStream;
}) {
  const code = fenceCode(node);
  return (
    <>
      {!opensText && "\n"}
      {code ? (
        // A plugin may draw a fence with a note on it.
        <MarkdownFence
          code={code}
          stream={stream}
          start={code.data?.meta ? startOf(node) : undefined}
        />
      ) : (
        <MarkdownStream value={stream}>
          {toJsxRuntime({ type: "root", children: [node] }, AS_ELEMENTS)}
        </MarkdownStream>
      )}
    </>
  );
}

const isSameSetting = (a: MarkdownSetting, b: MarkdownSetting) =>
  a.prefix === b.prefix && a.dataTables === b.dataTables && a.t === b.t;

/**
 * Reads the text FROM a place, behind the blocks that are KEPT. Blocks are final once a whole line
 * behind them begins one that stands alone.
 */
function readTail(
  input: MarkdownInput,
  processor: MarkdownReading["processor"],
  kept: MarkdownReading["blocks"] = [],
  from = 0,
): MarkdownReading {
  const { pending } = input;
  const { text, arrivals } = input.view;
  const rest = text.slice(from);
  const { markdown, code } = pending ? streamingMarkdown(rest) : { markdown: rest };
  const file = new VFile({ value: markdown, data: { from, pending } });
  const tree = processor.runSync(processor.parse(file), file) as Root;
  const defines = file.data.defines ?? false;
  if (defines && from) return readTail(input, processor);

  const arrived = arrivals[0]?.start ?? text.length;
  if (arrivals.length) markArrivals(tree, arrived, text);
  finish(tree, text);
  const nodes = tree.children.filter((node) => !isBreak(node));
  const open = nodes.findLastIndex((node, index) => {
    const start = startOf(node);
    return (
      start !== undefined &&
      start <= arrived &&
      text.includes("\n", start) &&
      standsAlone(nodes[index - 1], node, text)
    );
  });
  const codeStart = code && from + code.start;
  const isLiteral = !!code && codeIn(nodes.at(-1)) === code.text;
  const stream =
    code || arrivals.length
      ? { arrivals, codeStart, code: isLiteral ? code.text : undefined }
      : undefined;
  const blocks = nodes.map((node, index) => {
    const isWritten = !!code && index === nodes.length - 1;
    const isAtRest = !isWritten && !!node.position && node.position.end.offset! <= arrived;
    return (
      <MarkdownBlock
        key={startOf(node) ?? "end"}
        node={node}
        opensText={!kept.length && !index}
        stream={isAtRest ? undefined : stream}
      />
    );
  });
  return {
    input,
    processor,
    blocks: [...kept, ...blocks],
    final: kept.length + Math.max(open, 0),
    from: open > 0 ? startOf(nodes[open]!)! : from,
    defines,
    codeStart: isLiteral && codeStart! <= arrived ? codeStart : undefined,
  };
}

/** Code that is being written only gets longer, so there is nothing to read again. */
function growCode(input: MarkdownInput, before: MarkdownReading): MarkdownReading | undefined {
  const { view, pending } = input;
  const { blocks, from, codeStart } = before;
  const last = blocks.at(-1);
  if (!pending || codeStart === undefined || !last) return;
  const { code } = streamingMarkdown(view.text.slice(from));
  if (!code || from + code.start !== codeStart) return;
  const stream = { arrivals: view.arrivals, codeStart, code: code.text };
  return { ...before, input, blocks: [...blocks.slice(0, -1), cloneElement(last, { stream })] };
}

/** Reads a text, going on from what was read of it BEFORE. Text comes at its end only. */
function readMarkdown(input: MarkdownInput, before?: MarkdownReading): MarkdownReading {
  if (!before || !isSameSetting(before.input, input)) {
    return readTail(input, markdownProcessor(input));
  }
  const { processor, blocks, final, from, defines } = before;
  if (!input.view.text.startsWith(before.input.view.text)) return readTail(input, processor);
  return (
    growCode(input, before) ??
    (defines
      ? readTail(input, processor)
      : readTail(input, processor, blocks.slice(0, final), from))
  );
}

/** The blocks of a text. As it grows, those that are final stay the elements they are. */
export function useMarkdown(input: MarkdownInput): readonly ReactElement[] {
  const [reading, setReading] = useState(() => readMarkdown(input));
  const { view, pending } = reading.input;
  if (view === input.view && pending === input.pending && isSameSetting(reading.input, input)) {
    return reading.blocks;
  }
  const next = readMarkdown(input, reading);
  setReading(next);
  return next.blocks;
}
