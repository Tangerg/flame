import { readExcerpt } from "@/ui/atoms/excerpt";

const phrase = (quote: string) => quote.trim().replace(/\s+/gu, " ");

/** The words of a message with single spaces between them, and where each of them stands. */
function wordsOf(message: HTMLElement, selected?: Range) {
  const words: { node: Node; offset: number; at: number }[] = [];
  let text = "";
  let isApart = false;
  for (const { text: letters, node, offset = 0 } of readExcerpt(message, selected)) {
    let end = 0;
    for (const { 0: word, index } of letters.matchAll(/\S+/gu)) {
      if (text && (isApart || index > end)) text += " ";
      isApart = false;
      end = index + word.length;
      if (node) words.push({ node, offset: offset + index, at: text.length });
      text += word;
    }
    if (end < letters.length) isApart = true;
  }
  return { text, words };
}

function* offsets(text: string, wanted: string) {
  if (!wanted) return;
  // Repeated words can overlap. Advance one UTF-16 unit, as DOM offsets do.
  for (let at = text.indexOf(wanted); at !== -1; at = text.indexOf(wanted, at + 1)) {
    yield at;
  }
}

/** Tells which one of the same words in a message a selection holds. */
export function quoteOccurrence(message: HTMLElement, quote: string, selection: StaticRange) {
  const before = message.ownerDocument.createRange();
  before.setStart(message, 0);
  before.setEnd(selection.startContainer, selection.startOffset);
  const start = wordsOf(message, before).text.length;
  let number = 1;
  for (const at of offsets(wordsOf(message).text, phrase(quote))) {
    if (at >= start) return number;
    number++;
  }
}

export function quotedRange(
  message: HTMLElement,
  quote: string,
  occurrence = 1,
): Range | undefined {
  const { text, words } = wordsOf(message);
  const wanted = phrase(quote);
  for (const at of offsets(text, wanted)) {
    if (--occurrence !== 0) continue;
    const end = at + wanted.length;
    const first = words.findLast((word) => word.at <= at);
    const last = words.findLast((word) => word.at < end);
    if (!first || !last) return;
    const range = message.ownerDocument.createRange();
    if (first.node instanceof Text) {
      range.setStart(first.node, first.offset + at - first.at);
    } else {
      range.setStartBefore(first.node);
    }
    if (last.node instanceof Text) {
      range.setEnd(last.node, last.offset + end - last.at);
    } else {
      range.setEndAfter(last.node);
    }
    return range;
  }
}
