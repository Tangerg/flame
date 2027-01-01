import { visit } from "unist-util-visit";

const HAN = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]/gu;
const LATIN_WORD = /\p{Script=Latin}+/gu;
const OPENING = 400;

/** Judged by the opening, so a reply keeps its setting while the rest arrives. */
export function isHanText(text: string): boolean {
  const opening = text.slice(0, OPENING);
  const han = opening.match(HAN)?.length ?? 0;
  return han * 2 > (opening.match(LATIN_WORD)?.length ?? 0);
}

const OPEN = "（【《「『〈〔";
const CLOSE = "）】》」』〉〕，。、；：";
const UNIT =
  "(?:(?:[KMGT]i?B|B|[mµn]?s|min|h|px|pt|fps|[kMG]?Hz|°C)(?![\\p{L}\\p{N}])|小时|分钟|毫秒|[年月日天周秒条个次行页项种步份章节件位倍])";
const PIECE = new RegExp(
  `(?<end>[${CLOSE}](?=[${CLOSE}${OPEN}]))|(?<start>(?<=[${OPEN}]|^)[${OPEN}])|(?<keep>\\d ${UNIT})`,
  "gu",
);
type Point = { line: number; column: number; offset?: number };
type TextNode = {
  type: "text";
  value: string;
  position?: { start: Point; end: Point };
};
type Parent = { tagName?: string; children: unknown[] };
type Code = { properties: Record<string, unknown>; children: [TextNode?] };
const BLOCK = /^(?:p|li|t[dh]|h[1-6])$/;
const SHORT_CODE = 24;

function part({ position }: TextNode, value: string, index: number): TextNode {
  const offset = position?.start.offset;
  return {
    type: "text",
    value,
    position: position && {
      ...position,
      start: {
        ...position.start,
        offset: offset === undefined ? undefined : offset + index,
      },
    },
  };
}

/**
 * Closes the gap between neighbouring full-width marks, keeps a quantity with its unit and a
 * short command on one line of its cell.
 */
export function rehypeTypesetting() {
  // WebKit has no text-spacing-trim. Where it exists, a second trim would overlap the marks.
  const trims = !CSS.supports("text-spacing-trim", "trim-start");
  return (tree: Parameters<typeof visit>[0]): void => {
    visit(tree, (node, index, parent) => {
      const { tagName } = node as { tagName?: string };
      if (tagName === "code" && (parent as Parent).tagName === "td") {
        const { properties, children } = node as unknown as Code;
        if ((children[0]?.value.length ?? 0) <= SHORT_CODE) {
          properties.dataKeep = "";
        }
      }
      if (tagName === "pre" || tagName === "code" || tagName === "math") {
        return "skip";
      }
      if (node.type !== "text" || index === undefined || !parent) return;
      const text = node as TextNode;
      const opensBlock = !index && BLOCK.test((parent as Parent).tagName ?? "");
      const parts: unknown[] = [];
      let from = 0;
      for (const match of text.value.matchAll(PIECE)) {
        const { keep, start, end } = match.groups!;
        if (!keep && !trims) continue;
        // A mark that opens its text is flush only when the text opens a block.
        if (start && !match.index && !opensBlock) continue;
        if (match.index > from) {
          parts.push(part(text, text.value.slice(from, match.index), from));
        }
        parts.push({
          type: "element",
          tagName: "span",
          properties: keep
            ? { dataKeep: "" }
            : { dataTrim: end ? "end" : "start" },
          children: [part(text, match[0], match.index)],
        });
        from = match.index + match[0].length;
      }
      if (!parts.length) return;
      if (from < text.value.length) {
        parts.push(part(text, text.value.slice(from), from));
      }
      (parent as Parent).children.splice(index, 1, ...parts);
      return index + parts.length;
    });
  };
}
