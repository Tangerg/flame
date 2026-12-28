import { presentedCodeIn, readingTextPresentation } from "@flame/ui";

// Selection inserts whitespace between cells, paragraphs and code lines.
// Keep those boundaries, but join inline formatting within a word.
const BLOCK = "br,p,li,pre,td,th,h1,h2,h3,h4,h5,h6";
const phrase = (quote: string) => quote.trim().replace(/\s+/gu, " ");

function passageText(message: HTMLElement, selection?: StaticRange) {
  const code = presentedCodeIn(message);
  const runs: { node: Text; offset: number; at: number }[] = [];
  let text = "";
  let separate = false;
  let start: number | undefined;

  function visit(node: Node, codeLine = false) {
    if (node instanceof Text) {
      let end = 0;
      for (const word of node.data.matchAll(/\S+/gu)) {
        if (text && (separate || word.index > end)) text += " ";
        separate = false;
        end = word.index + word[0].length;
        if (
          node === selection?.startContainer &&
          start === undefined &&
          selection.startOffset < end
        )
          start = text.length + Math.max(0, selection.startOffset - word.index);
        if (!selection) runs.push({ node, offset: word.index, at: text.length });
        text += word[0];
      }
      if (end < node.length) separate = true;
      if (node === selection?.startContainer) start ??= text.length;
      return;
    }
    if (
      !(node instanceof Element) ||
      readingTextPresentation(node) ||
      node.matches("style,script,[hidden],[inert]")
    )
      return;
    const block = codeLine || node.matches(BLOCK);
    if (block) separate = true;
    const lines = code.linesAt(node);
    for (const child of lines ?? node.childNodes) {
      if (node === selection?.startContainer && child === node.childNodes[selection.startOffset])
        start = text.length;
      visit(child, !!lines);
    }
    if (block) separate = true;
  }
  visit(message.querySelector('[data-slot="user-message-fold"]') ?? message);
  if (start !== undefined && text[start] === " ") start++;
  return { text, runs, start };
}

function* offsets(text: string, wanted: string) {
  if (!wanted) return;
  // Repeated words can overlap. Advance one UTF-16 unit, as DOM offsets do.
  for (let at = text.indexOf(wanted); at !== -1; at = text.indexOf(wanted, at + 1)) yield at;
}

export function quoteOccurrence(message: HTMLElement, quote: string, selection: StaticRange) {
  const { text, start } = passageText(message, selection);
  if (start === undefined) return;
  let number = 0;
  for (const at of offsets(text, phrase(quote))) {
    number++;
    if (at === start) return number;
    if (at > start) return;
  }
}

export function quotedRange(
  message: HTMLElement,
  quote: string,
  occurrence = 1,
): Range | undefined {
  const { text, runs } = passageText(message);
  const wanted = phrase(quote);
  for (const at of offsets(text, wanted)) {
    if (--occurrence !== 0) continue;
    const end = at + wanted.length;
    const first = runs.findLast((run) => run.at <= at);
    const last = runs.findLast((run) => run.at < end);
    if (!first || !last || first.node.getRootNode() !== last.node.getRootNode()) return;
    const range = message.ownerDocument.createRange();
    range.setStart(first.node, first.offset + at - first.at);
    range.setEnd(last.node, last.offset + end - last.at);
    return range;
  }
}
