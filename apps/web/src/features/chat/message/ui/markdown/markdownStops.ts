import type { Stop, StopReader, TextState } from "@/ui/atoms/stream-reveal";
import { markdownFences, openBodyEnd, type Fence } from "./markdownFences";

/** A longer word comes in parts, and brackets around more than this hold no link. */
const LONGEST_WORD = 160;

const graphemes = new Intl.Segmenter(undefined, { granularity: "grapheme" });

const SPACE = /\s/;
const WIDE =
  /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\u3000-\u303f\uff01-\uffee]/u;
const OPENS = /[\p{Ps}\p{Pi}]/u;
const CLOSES = /[\p{Pe}\p{Pf}、。，．！？：；…,.!?:;％%]/u;
const MARK = /[*_~|#]/;

// What a line begins with that only says what the rest of it is, and lines that say nothing else.
const LINE_MARKS =
  /[ \t>]*(?:(?:[-+*]|\d{1,9}[.)]|#{1,6})(?:[ \t]+|(?=\n)|$))*(?:\d{1,9}$|\[[ xX]\][ \t]+|\[![A-Za-z]+\](?:[ \t]+|(?=\n))|\[\^[^\]\s]+\]:[ \t]*)?/y;
const RULE = /[ \t>]*(?:([*_=])[ \t]*(?:\1[ \t]*)*|[-:|][-:| \t]*)(?=\n|$)/y;
const DEFINITION = /[ \t>]*\[(?!\^)[^\]\n]+\]:[ \t]*(?:\S+(?:[ \t]+["'(][^\n]*)?[ \t]*)?(?=\n|$)/y;

const TABLE_LINE = /^[ \t>]*\|/;
const TABLE_RULE = /^[ \t>]*\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/;
const TABLE_RULE_BEGUN = /^[ \t>|:-]*$/;

/** What may begin something that is not read letter by letter. */
const SPECIAL = /\\[!-/:-@[-`{-~]|`+|!?\[|\$+|\n/g;
const TITLE = /\s+(?:(?:"[^"]*"|'[^']*'|\([^()]*\))\s*)?\)/y;
const TITLE_BEGUN = /\s+(?:(?:"[^"]*"|'[^']*'|\([^()]*\))\s*|"[^"]*|'[^']*|\([^()]*)?$/y;
// Prices and the names of variables have a dollar sign too.
const AMOUNT = /\$(?:\d[\d.,]*|[A-Za-z]{2,}\w*)(?=[^\w$\\^{}.,])/y;
const FORMULA_ENDS = new Map([
  ["$$", "$$"],
  ["\\(", "\\)"],
  ["\\[", "\\]"],
]);
/** What may end a formula, and what a backslash belongs to. */
const IN_FORMULA = /\\[^$]|\$\$|\n[ \t]*(?=\n)/g;

/** Something that is read at once. */
interface Token {
  end: number;
  /** What a reader sees of it. There is nothing of a mark. */
  seen: string;
}

/** It has begun like something that is read at once, and its end has not come. */
const UNFINISHED = "unfinished";
type Found = Token | typeof UNFINISHED | undefined;

/** Stands for what a reader sees and cannot read. It comes with the letter behind it. */
const PICTURE = "\ufffc";

function matchAt(pattern: RegExp, source: string, at: number): string | undefined {
  pattern.lastIndex = at;
  return pattern.exec(source)?.[0];
}

/** The link or the image that begins AT its first sign. */
function linkAt(source: string, at: number): Found {
  const isImage = source[at] === "!";
  const begin = at + (isImage ? 2 : 1);
  let end = begin;
  // An interval such as [0, 24) closes with the other bracket.
  const open = ["]"];
  for (; open.length; end++) {
    const letter = source[end];
    if (letter === undefined) return UNFINISHED;
    if (letter === "\n" || end - begin > LONGEST_WORD) return undefined;
    if (letter === "\\") {
      end++;
    } else if (letter === "[") {
      open.push("]");
    } else if (letter === "(") {
      open.push(")");
    } else if ((letter === "]" || letter === ")") && open.pop() !== letter) {
      return undefined;
    }
  }
  const seen = isImage ? PICTURE : source.slice(begin, end - 1);
  if (end >= source.length) return UNFINISHED;
  if (source[end++] !== "(") return undefined;
  for (let depth = 1; depth; end++) {
    if (end >= source.length) return UNFINISHED;
    // An address has no space in it. Only a title can follow.
    if (SPACE.test(source[end]!)) {
      const title = matchAt(TITLE, source, end);
      if (title) return { end: end + title.length, seen };
      return matchAt(TITLE_BEGUN, source, end) === undefined ? undefined : UNFINISHED;
    }
    if (source[end] === "\\") {
      end++;
    } else if (source[end] === "(") {
      depth++;
    } else if (source[end] === ")") {
      depth--;
    }
  }
  return { end, seen };
}

/** The formula that begins AT a mark of two signs, by the rules of `remarkFormulas`. */
function formulaAt(source: string, at: number, mark: string, isWhole: boolean): Found {
  IN_FORMULA.lastIndex = at + mark.length;
  for (const { 0: sign, index } of source.matchAll(IN_FORMULA)) {
    if (sign.startsWith("\n")) return undefined;
    if (sign !== FORMULA_ENDS.get(mark)) continue;
    const space = matchAt(/[ \t]*/y, source, index + sign.length)!;
    const end = index + sign.length + space.length;
    // What stands behind it decides whether it stands on lines of its own.
    return isWhole || end < source.length ? { end, seen: PICTURE } : UNFINISHED;
  }
  return UNFINISHED;
}

/** The formula that begins AT a single dollar sign. */
function dollarsAt(source: string, at: number, isWhole: boolean): Found {
  if (/\w/.test(source[at - 1] ?? "") || matchAt(AMOUNT, source, at)) return undefined;
  for (let end = at + 1; end - at < LONGEST_WORD; end++) {
    const letter = source[end];
    if (letter === undefined) return UNFINISHED;
    if (letter === "\n" || (end === at + 1 && SPACE.test(letter))) return undefined;
    if (letter !== "$") continue;
    if (/[\s\\]/.test(source[end - 1]!) || /[\w$]/.test(source[end + 1] ?? "")) return undefined;
    return isWhole || end + 1 < source.length ? { end: end + 1, seen: PICTURE } : UNFINISHED;
  }
  return undefined;
}

/** The head of the table that begins AT its first line. The rule below makes it one. */
function tableHeadAt(source: string, at: number): Found {
  const headEnd = source.indexOf("\n", at);
  if (headEnd < 0) return UNFINISHED;
  const ruleEnd = source.indexOf("\n", headEnd + 1);
  const rule = source.slice(headEnd + 1, ruleEnd < 0 ? undefined : ruleEnd);
  if (ruleEnd < 0) return TABLE_RULE_BEGUN.test(rule) ? UNFINISHED : undefined;
  if (!TABLE_RULE.test(rule)) return undefined;
  return { end: ruleEnd + 1, seen: source.slice(at, headEnd + 1) };
}

/** What the line begins with that starts AT a place. */
function lineAt(source: string, at: number): Found {
  const hidden = matchAt(DEFINITION, source, at) ?? matchAt(RULE, source, at);
  if (hidden !== undefined) return { end: at + hidden.length, seen: "" };
  const end = at + matchAt(LINE_MARKS, source, at)!.length;
  if (source[end] === "|") {
    const before = source.slice(source.lastIndexOf("\n", at - 2) + 1, at);
    const head = TABLE_LINE.test(before) ? undefined : tableHeadAt(source, end);
    if (head) return head;
  }
  return { end, seen: "" };
}

/** Where the code ends that is written FROM a place, behind so many TICKS. */
function codeSpanEnd(source: string, from: number, ticks: string): Token {
  const paragraphEnd = source.indexOf("\n\n", from);
  const limit = paragraphEnd < 0 ? source.length : paragraphEnd;
  let close = source.indexOf(ticks, from);
  while (close >= 0 && close < limit) {
    let end = close;
    while (source[end] === "`") {
      end++;
    }
    if (end - close === ticks.length) return { end: close, seen: ticks };
    close = source.indexOf(ticks, end);
  }
  return { end: limit, seen: "" };
}

function* lettersOf(source: string, from: number, to: number, isCode = false): Generator<Token> {
  for (const { segment, index } of graphemes.segment(source.slice(from, to))) {
    const seen = !isCode && MARK.test(segment) ? "" : segment;
    yield { end: from + index + segment.length, seen };
  }
}

/** Reads a text from the start of a line on, up to what is not finished. */
function* tokensOf(source: string, begin: number, isWhole: boolean): Generator<Token> {
  let at = begin;
  while (at < source.length) {
    if (!at || source[at - 1] === "\n") {
      const line = lineAt(source, at);
      if (line === UNFINISHED && !isWhole) return;
      if (typeof line === "object") {
        yield line;
        at = line.end;
      }
    }
    for (let isInLine = true; isInLine && at < source.length;) {
      SPECIAL.lastIndex = at;
      const special = SPECIAL.exec(source);
      yield* lettersOf(source, at, special?.index ?? source.length);
      if (!special) return;
      at = special.index;
      const [mark] = special;
      if (mark.startsWith("`")) {
        const from = at + mark.length;
        const { end, seen: ticks } = codeSpanEnd(source, from, mark);
        yield* lettersOf(source, from, end, true);
        at = end + ticks.length;
        continue;
      }
      const found = FORMULA_ENDS.has(mark)
        ? formulaAt(source, at, mark, isWhole)
        : mark === "$"
          ? dollarsAt(source, at, isWhole)
          : mark.endsWith("[")
            ? linkAt(source, at)
            : undefined;
      if (found === UNFINISHED && !isWhole) return;
      const token =
        typeof found === "object"
          ? found
          : { end: at + mark.length, seen: mark.startsWith("\\") ? mark[1]! : mark };
      yield token;
      at = token.end;
      isInLine = mark !== "\n";
    }
  }
}

/** Whether a reader takes what comes AFTER for the next word. Space belongs to the word before it. */
function isBorder(before: string, after: string): boolean {
  if (SPACE.test(after)) return false;
  if (SPACE.test(before)) return true;
  return !OPENS.test(before) && !CLOSES.test(after) && (WIDE.test(before) || WIDE.test(after));
}

/** Whether nothing that comes can still belong to a word that ends with LAST. */
function endsWord(last: string): boolean {
  return SPACE.test(last) || (WIDE.test(last) && !OPENS.test(last));
}

function* proseStops(
  source: string,
  begin: number,
  state: TextState,
  byLetter: boolean,
): Generator<Stop> {
  const isWhole = state === "complete";
  let word: (Stop & { last: string }) | undefined;
  for (const { end, seen } of tokensOf(source, begin, isWhole)) {
    if (!seen) continue;
    if (
      word &&
      word.last !== PICTURE &&
      (byLetter || word.letters >= LONGEST_WORD || isBorder(word.last, seen[0]!))
    ) {
      yield word;
      word = undefined;
    }
    if (!word && !seen.trim()) continue;
    word = { end, letters: (word?.letters ?? 0) + seen.length, last: seen.at(-1)! };
  }
  if (isWhole) {
    yield { end: source.length, letters: word?.letters ?? 0 };
  } else if (word && (state === "resting" || endsWord(word.last))) {
    yield word;
  }
}

/** Code begins with its first whole line. What a plugin draws goes to it as it comes. */
function* fenceStops(
  source: string,
  { body, language, marker, close }: Fence,
  from: number,
  isWhole: boolean,
): Generator<Stop> {
  const end = close?.end ?? (isWhole ? source.length : undefined);
  const codeEnd = close?.start ?? openBodyEnd(source, marker);
  if (language && body <= source.length) {
    yield { end: end ?? codeEnd, letters: 0 };
    return;
  }
  const secondLine = source.indexOf("\n", body) + 1;
  if (secondLine && secondLine <= codeEnd) {
    yield { end: secondLine, letters: secondLine - body };
    const begin = Math.max(secondLine, from);
    // The space at the start of a line comes with what stands behind it.
    for (const { 0: letter, index } of source.slice(begin, codeEnd).matchAll(/\s*\S/gu)) {
      yield { end: begin + index + letter.length, letters: 1 };
    }
  }
  if (end !== undefined) yield { end, letters: 0 };
}

/**
 * Names the places where a text may end. A link, a formula, the head of a table and the marks of a
 * line come with what they show, so that nothing of them has to be taken back.
 */
function* markdownStops(
  source: string,
  from: number,
  state: TextState,
  byLetter: boolean,
): Generator<Stop> {
  // A line is read from its start to know what stands in it.
  const line = from && source.lastIndexOf("\n", from - 1) + 1;
  let at = 0;
  for (const fence of markdownFences(source)) {
    const { start, close } = fence;
    if (start > from) {
      yield* proseStops(source.slice(0, start), Math.max(at, line), "complete", byLetter);
    }
    at = close?.end ?? source.length;
    if (at > from) yield* fenceStops(source, fence, from, state === "complete");
  }
  if (at < source.length) yield* proseStops(source, Math.max(at, line), state, byLetter);
}

function* behind(from: number, stops: Iterable<Stop>): Generator<Stop> {
  for (const stop of stops) {
    if (stop.end > from) yield stop;
  }
}

/** Lets a text come word by word. */
export const wordStops: StopReader = (source, from, state) =>
  behind(from, markdownStops(source, from, state, false));

/** Lets a text come letter by letter. */
export const letterStops: StopReader = (source, from, state) =>
  behind(from, markdownStops(source, from, state, true));
