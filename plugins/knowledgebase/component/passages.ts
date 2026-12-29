import type { Translate } from "@flame/component-sdk";
import { isSamePassage, passageAt, passageText, type Passage } from "@flame/ui";
import type { Opened } from "./address";
import type { Citation, ClaimText, Match, Operations } from "./operations";

export function missingPageLabels(title: string, t: Translate) {
  return {
    label: t("material.chooseGap", { title }),
    pageLabel: (page: number) => t("common.page", { page }),
  };
}

/** A passage a conclusion rests on, with its words. */
export interface Quote extends Citation {
  title: string;
  excerpt: string;
  /**
   * The newest version of the material says something else there, or the same at
   * another place, which this is.
   */
  state?: "changed" | "moved";
}

export const isSameQuote = (left: Citation, right: Citation) =>
  left.documentId === right.documentId &&
  left.revision === right.revision &&
  left.page === right.page &&
  isSamePassage(left, right);

/** What a conclusion rests on. */
export const quotesOf = ({ evidence }: ClaimText): Quote[] =>
  evidence.map(({ needsRecheck, source: _, ...quote }) => ({
    ...quote,
    state: needsRecheck ? "changed" : undefined,
  }));

/** Follows a passage into the newest version of its material. */
export async function findAgain(
  operations: Operations,
  project: string,
  quote: Quote,
  signal?: AbortSignal,
): Promise<Quote> {
  const { documentId, page, excerpt: words } = quote;
  const changed: Quote = { ...quote, state: "changed" };
  const { document, text } = await operations.ask(
    "material",
    { project, id: documentId, page },
    signal,
  );
  const { revision, title } = document;
  if (passageText(text, quote) === words) {
    return { ...quote, revision, title, state: undefined };
  }
  const start = text.indexOf(words);
  if (start < 0 || text.includes(words, start + 1)) return changed;
  const passage = passageAt(text, start, start + words.length);
  const excerpt = passage && passageText(text, passage);
  // Several lines are always cited whole, so they may take in more than the words.
  if (excerpt?.trim() !== words.trim()) return changed;
  return {
    documentId,
    revision,
    page,
    ...passage!,
    title,
    excerpt,
    state: "moved",
  };
}

/** Only what a conclusion keeps of it. */
export const citationOf = ({
  documentId,
  revision,
  page,
  firstLine,
  lastLine,
  firstColumn,
  lastColumn,
}: Citation): Citation => ({
  documentId,
  revision,
  page,
  firstLine,
  lastLine,
  firstColumn,
  lastColumn,
});

/** Where the quoted version of the material says it. */
export const evidencePlace = ({
  documentId,
  revision,
  page,
  firstLine,
  lastLine,
  firstColumn,
  lastColumn,
}: Citation): Opened => ({
  part: "materials",
  id: documentId,
  revision,
  page,
  passage: { firstLine, lastLine, firstColumn, lastColumn },
});

export const linesText = ({ firstLine, lastLine }: Passage, t: Translate) =>
  t(firstLine === lastLine ? "place.line" : "place.lines", {
    first: String(firstLine),
    last: String(lastLine),
  });

/** Where something stands. Most texts have a single page, which needs no number. */
export const placeText = (
  { page, ...lines }: Passage & { page: number },
  isPaged: boolean,
  t: Translate,
) =>
  isPaged || page > 1
    ? `${t("common.page", { page })} · ${linesText(lines, t)}`
    : linesText(lines, t);

/** Where a search found something: its first words, up to the end of their page. */
export function foundAt({ start, text }: Match): {
  page: number;
  passage: Passage;
} {
  let { page, line, column } = start;
  const words = text.trimStart();
  for (const character of text.slice(0, text.length - words.length)) {
    if (character === "\f") {
      [page, line, column] = [page + 1, 1, 1];
    } else if (character === "\n") {
      [line, column] = [line + 1, 1];
    } else {
      column += 1;
    }
  }
  const lines = words.split("\f", 1)[0]!.trimEnd().split("\n");
  const passage = { firstLine: line, lastLine: line + lines.length - 1 };
  if (lines.length > 1) return { page, passage };
  const lastColumn = column + [...lines[0]!].length - 1;
  return { page, passage: { ...passage, firstColumn: column, lastColumn } };
}
