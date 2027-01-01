import type { Element, RootContent } from "hast";
import type { ListItem, Root as Source, RootContent as SourceBlock, TableRow } from "mdast";
import { cloneElement, useState, type ComponentProps, type ReactElement } from "react";
import { EXIT, visit } from "unist-util-visit";
import { VFile } from "vfile";
import type { RevealedText } from "@/ui/atoms/stream-reveal";
import { MarkdownBlock, MarkdownSeries } from "./MarkdownBlock";
import { fenceCode, fenceText } from "./markdownComponents";
import { isBlankBetween, lineStart, type Placed } from "./markdownPlaces";
import { finish, markdownProcessor, type MarkdownSetting } from "./markdownProcessor";
import { markArrivals, streamingMarkdown } from "./streamMarkdown";

export interface MarkdownInput extends MarkdownSetting {
  view: RevealedText;
  /** More of the text is to come. */
  pending: boolean;
}

type BlockProps = ComponentProps<typeof MarkdownBlock>;
type SeriesProps = ComponentProps<typeof MarkdownSeries>;

/** A list or a table that goes on, with those of its items or rows that stay. */
interface OpenSeries extends Pick<SeriesProps, "node" | "head" | "parts"> {
  kind: ReturnType<typeof kindOf>;
  /** Whether its items stay paragraphs, whatever comes. */
  staysLoose: boolean;
  /** The lines of a table that make those below them rows. */
  opening: string;
}

/** What of a text stays as it is, whatever comes, and where the rest begins. */
interface Settled {
  blocks: readonly ReactElement[];
  /** The block that the rest goes on with. */
  series?: OpenSeries;
  from: number;
}

interface MarkdownReading {
  input: MarkdownInput;
  processor: ReturnType<typeof markdownProcessor>;
  blocks: readonly ReactElement[];
  settled: Settled;
  /** Where the code begins that the last block shows just as it stands, once all else is at rest. */
  codeStart?: number;
}

const NOTHING: Settled = { blocks: [], from: 0 };

const isBreak = (node: RootContent) => node.type === "text" && !node.position;

const isElement = (node: RootContent): node is Element => node.type === "element";

/** A definition has its say about the text before it, so a text with one is read as a whole. */
function hasDefinition(source: Source) {
  let found = false;
  visit(source, ({ type }) => {
    if (type !== "definition" && type !== "footnoteDefinition") return;
    found = true;
    return EXIT;
  });
  return found;
}

/** What a list or a table has to stay for it to go on as it is. */
function kindOf(block: SourceBlock | undefined) {
  if (block?.type === "table") return "table";
  if (block?.type !== "list") return;
  // A blank line in an item or behind it makes paragraphs of them all.
  return block.spread || block.children.some(({ spread }) => spread) ? "loose list" : "list";
}

/** Whether the first line of a block is enough to set it off from what is right above it. */
function opensItself(block: SourceBlock) {
  // The rule below the head of a table is complete once there is a row.
  if (block.type === "table") return block.children.length > 1;
  return block.type !== "paragraph" && block.type !== "html";
}

/**
 * Whether a block and the one before it have no say in each other, whatever comes. The parser lets
 * those next to indented code have one. A break waits for the block behind it, which may still turn
 * into a title.
 */
function standsAlone(before: SourceBlock | undefined, block: SourceBlock, text: string) {
  if (!before?.position || !block.position || before.type === "thematicBreak") return false;
  const isSetOff =
    before.type === "heading" ||
    before.type === "code" ||
    opensItself(block) ||
    isBlankBetween(before, block);
  return (
    isSetOff && [before.position, block.position].every(({ start }) => text[start.offset!]!.trim())
  );
}

/** The text that is left to read, and the place where it would begin. */
function restOf(text: string, { series, from }: Settled) {
  const opening = series?.opening ?? "";
  return { rest: opening + text.slice(from), origin: from - opening.length };
}

/** What stays once the REST, behind what was SETTLED, is read and drawn. */
function settle(
  settled: Settled,
  { children }: Source,
  drawn: readonly ReactElement[],
  { rest, origin }: ReturnType<typeof restOf>,
  arrived: number,
): Settled {
  // Whether the whole line has come that something begins in.
  const hasBegun = (node: Placed) => {
    const start = lineStart(node);
    return start !== undefined && origin + start <= arrived && rest.includes("\n", start);
  };
  const begun = children.findLastIndex(
    (block, index) => hasBegun(block) && standsAlone(children[index - 1], block, rest),
  );
  const open = Math.max(begun, 0);
  const block = children[open];
  const parts: readonly (ListItem | TableRow)[] =
    block?.type === "list"
      ? block.children
      : block?.type === "table"
        ? block.children.slice(1)
        : [];
  const done = Math.max(parts.findLastIndex(hasBegun), 0);
  if (!block || (!open && !done)) return settled;

  const blocks = [...settled.blocks, ...drawn.slice(0, open)];
  const start = lineStart(block)!;
  if (!done) return { blocks, from: origin + start };
  const before = open ? undefined : settled.series;
  const series = (drawn[open] as ReactElement<SeriesProps>).props;
  return {
    blocks,
    series: {
      node: series.node,
      head: series.head,
      parts: series.parts.slice(0, done - parts.length),
      kind: kindOf(block),
      staysLoose:
        !!before?.staysLoose ||
        parts
          .slice(0, done)
          .some(
            (part, index) =>
              ("spread" in part && !!part.spread) || isBlankBetween(part, parts[index + 1]!),
          ),
      opening: rest.slice(start, lineStart(parts[0]!)),
    },
    from: origin + lineStart(parts[done]!)!,
  };
}

/** The code of a fence that stands at the edge, where each line of it is read as it was written. */
function codeIn(block: RootContent | undefined) {
  const code = fenceCode(block);
  return code && block?.position?.start.column === 1 ? fenceText(code) : undefined;
}

/** The items of a list or the rows of a table. In HTML rows have no places, so those stay whole. */
function partsOf(node: RootContent): { head?: Element; parts: Element[] } | undefined {
  if (!isElement(node)) return;
  const children = node.children.filter(isElement);
  if (node.tagName === "ul" || node.tagName === "ol") return { parts: children };
  const [head, body] = children;
  if (node.tagName !== "table" || !head?.position) return;
  return { head, parts: body?.children.filter(isElement) ?? [] };
}

const isSameSetting = (a: MarkdownSetting, b: MarkdownSetting) =>
  a.prefix === b.prefix && a.dataTables === b.dataTables && a.t === b.t;

/** Reads what is left of a text behind what has SETTLED. */
function readRest(
  input: MarkdownInput,
  processor: MarkdownReading["processor"],
  settled = NOTHING,
): MarkdownReading {
  const { pending } = input;
  const { text, arrivals } = input.view;
  const { rest, origin } = restOf(text, settled);
  const { markdown, code } = pending ? streamingMarkdown(rest) : { markdown: rest };
  const file = new VFile({ value: markdown, data: { from: origin, pending } });
  const source = processor.read(file);
  const isWhole = hasDefinition(source);
  if (isWhole && settled !== NOTHING) return readRest(input, processor);
  const before = settled.series;
  if (before) {
    const [first] = source.children;
    if (before.staysLoose && first?.type === "list") first.spread = true;
    if (kindOf(first) !== before.kind) {
      return readRest(input, processor, { blocks: settled.blocks, from: lineStart(before.node)! });
    }
  }

  const tree = processor.show(source, file);
  if (before) {
    // It begins where it began, and with the number that it had there.
    const { position, properties } = before.node;
    const first = tree.children[0] as Element;
    first.position!.start = position!.start;
    first.properties = properties;
  }
  const arrived = arrivals[0]?.start ?? text.length;
  if (arrivals.length) markArrivals(tree, arrived, text);
  finish(tree, text);
  const nodes = tree.children.filter((node) => !isBreak(node));
  const codeStart = code && origin + code.start;
  const isLiteral = !!code && codeIn(nodes.at(-1)) === code.text;
  const stream =
    code || arrivals.length
      ? { arrivals, codeStart, code: isLiteral ? code.text : undefined }
      : undefined;
  // A fence that an item leaves open ends only behind the start of the next one.
  const draw = (node: RootContent, next?: RootContent, opensText?: boolean) => {
    const places = [node.position?.end.offset, next && lineStart(next)];
    const isWritten = !!code && !next;
    const isAtRest = !isWritten && places.some((place) => place !== undefined && place <= arrived);
    return (
      <MarkdownBlock
        key={lineStart(node) ?? "end"}
        node={node}
        opensText={opensText}
        stream={isAtRest ? undefined : stream}
      />
    );
  };
  const drawn = nodes.map((node, index) => {
    const opensText = !index && !settled.blocks.length;
    const next = nodes[index + 1];
    const series = partsOf(node);
    if (!series) return draw(node, next, opensText);
    const { head, parts } = series;
    const own = parts.map((part, at) => draw(part, parts[at + 1] ?? next));
    const kept = index ? undefined : before;
    return (
      <MarkdownSeries
        key={lineStart(node)}
        node={{ ...(node as Element), children: [] }}
        head={kept?.head ?? (head && draw(head, parts[0] ?? next))}
        parts={kept ? [...kept.parts, ...own] : own}
        opensText={opensText}
      />
    );
  });
  return {
    input,
    processor,
    blocks: [...settled.blocks, ...drawn],
    settled: isWhole ? NOTHING : settle(settled, source, drawn, { rest, origin }, arrived),
    codeStart: isLiteral && codeStart! <= arrived ? codeStart : undefined,
  };
}

/** Code that is being written only gets longer, so there is nothing to read again. */
function growCode(input: MarkdownInput, before: MarkdownReading): MarkdownReading | undefined {
  const { view, pending } = input;
  const { blocks, settled, codeStart } = before;
  if (!pending || codeStart === undefined) return;
  const { rest, origin } = restOf(view.text, settled);
  const { code } = streamingMarkdown(rest);
  if (!code || origin + code.start !== codeStart) return;
  const stream = { arrivals: view.arrivals, codeStart, code: code.text };
  const last = cloneElement(blocks.at(-1) as ReactElement<BlockProps>, { stream });
  return { ...before, input, blocks: [...blocks.slice(0, -1), last] };
}

/** Reads a text, going on from what was read of it BEFORE. Text comes at its end only. */
function readMarkdown(input: MarkdownInput, before?: MarkdownReading): MarkdownReading {
  if (!before || !isSameSetting(before.input, input)) {
    return readRest(input, markdownProcessor(input));
  }
  const { processor, settled } = before;
  if (!input.view.text.startsWith(before.input.view.text)) return readRest(input, processor);
  return growCode(input, before) ?? readRest(input, processor, settled);
}

/** The blocks of a text. As it grows, what is done of them stays the elements it is. */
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
