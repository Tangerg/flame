import type { SyntaxPart } from "@flame/ui";
import {
  createCssVariablesTheme,
  createHighlighterCoreSync,
  type GrammarState,
  type LanguageRegistration,
  type ThemedToken,
} from "shiki/core";
import { createJavaScriptRegexEngine } from "shiki/engine/javascript";
import { TOKEN_KINDS } from "./tokenKinds";

export type SyntaxRequest =
  | { type: "learn"; grammar: LanguageRegistration[] }
  /** The source goes on with `text`, or starts with it. */
  | { type: "read"; id: number; language: string; starts: boolean; text: string }
  | { type: "forget"; id: number };

/** The parts of the lines that were read, from the line `first` on. */
export interface SyntaxAnswer {
  id: number;
  first: number;
  lines: SyntaxPart[][];
}

/** The line that is still open, and what comes before it. */
interface OpenLine {
  index: number;
  text: string;
  state?: GrammarState;
}

// A longer line stays plain. Reading it could take seconds.
const LONGEST_LINE = 1000;

const theme = createCssVariablesTheme({ name: "kinds", fontStyle: false });
const highlighter = createHighlighterCoreSync({
  themes: [theme],
  engine: createJavaScriptRegexEngine(),
});
const kinds = new Map(
  Object.entries(TOKEN_KINDS).map(([token, kind]) => [`var(--shiki-${token})`, kind]),
);
const open = new Map<number, OpenLine>();

function partsOf(tokens: readonly ThemedToken[]): SyntaxPart[] {
  const parts: { -readonly [Key in keyof SyntaxPart]: SyntaxPart[Key] }[] = [];
  let at = 0;
  let isApart = true;
  for (const { content, color = "" } of tokens) {
    const start = at;
    at += content.length;
    const kind = kinds.get(color);
    if (kind) {
      const last = parts.at(-1);
      if (last?.kind === kind && !isApart) {
        last.end = at;
      } else {
        parts.push({ start, end: at, kind });
      }
      isApart = false;
    } else if (content.trim()) {
      isApart = true;
    }
  }
  return parts;
}

function read(text: string, lang: string, grammarState?: GrammarState) {
  const { tokens, grammarState: state } = highlighter.codeToTokens(text, {
    lang,
    theme: theme.name!,
    grammarState,
    tokenizeMaxLineLength: LONGEST_LINE,
    // With a limit, a busy computer stops within a line and gives its rest one color.
    tokenizeTimeLimit: 0,
  });
  return { lines: tokens.map(partsOf), state };
}

function readOn(id: number, language: string, text: string): SyntaxAnswer {
  let { index, text: rest, state } = open.get(id) ?? { index: 0, text: "" };
  const first = index;
  const lines: SyntaxPart[][] = [];
  rest += text;
  const end = rest.lastIndexOf("\n");
  if (end >= 0) {
    const finished = read(rest.slice(0, end), language, state);
    lines.push(...finished.lines);
    ({ state } = finished);
    index += finished.lines.length;
    rest = rest.slice(end + 1);
  }
  if (rest) lines.push(...read(rest, language, state).lines);
  open.set(id, { index, text: rest, state });
  return { id, first, lines };
}

onmessage = ({ data }: MessageEvent<SyntaxRequest>) => {
  switch (data.type) {
    case "learn":
      highlighter.loadLanguageSync(data.grammar);
      break;
    case "read":
      if (data.starts) open.delete(data.id);
      postMessage(readOn(data.id, data.language, data.text));
      break;
    case "forget":
      open.delete(data.id);
      break;
  }
};
