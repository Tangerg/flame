import { z } from "zod";
import type { ClaimText } from "./operations";
import { isSameQuote, type Quote } from "./passages";

/** As much as the knowledge base keeps of one conclusion. */
export const MAX_QUOTES = 8;
export const MAX_WORDS = 4096;

/** A conclusion that is being written. */
export interface Draft {
  id: string;
  /** The version it goes on from. A new conclusion has none and starts at 0. */
  base: number;
  statement: string;
  reason: string;
  quotes: readonly Quote[];
}

const KEPT: z.ZodType<Draft> = z.strictObject({
  id: z.string(),
  base: z.number(),
  statement: z.string(),
  reason: z.string(),
  quotes: z.array(
    z.strictObject({
      documentId: z.string(),
      revision: z.number(),
      page: z.number(),
      firstLine: z.number(),
      lastLine: z.number(),
      firstColumn: z.number().optional(),
      lastColumn: z.number().optional(),
      title: z.string(),
      excerpt: z.string(),
      state: z.enum(["changed", "moved"]).optional(),
    }),
  ),
});
export const isBegun = ({ base, statement, reason, quotes }: Draft) =>
  Boolean(base || statement || reason || quotes.length);

export function parseDraft(kept: unknown) {
  const draft = KEPT.safeParse(kept).data;
  return draft && isBegun(draft) ? draft : undefined;
}

export const newDraft = (): Draft => ({
  id: crypto.randomUUID(),
  base: 0,
  statement: "",
  reason: "",
  quotes: [],
});

export const revisionOf = (
  { id, revision, statement = "", reason = "" }: ClaimText,
  quotes: readonly Quote[],
): Draft => ({ id, base: revision, statement, reason, quotes });

/** Adds a passage, in the place of another one if that is given. */
export function withQuote(draft: Draft, quote: Quote, instead = quote): Draft {
  const { quotes } = draft;
  const isReplaced = (kept: Quote) =>
    isSameQuote(kept, quote) || isSameQuote(kept, instead);
  const at = quotes.findIndex(isReplaced);
  return {
    ...draft,
    quotes: quotes
      .filter((kept) => !isReplaced(kept))
      .toSpliced(at < 0 ? quotes.length : at, 0, quote),
  };
}

/** Takes in what was found out about a passage, unless it is no longer there. */
export const withFound = (draft: Draft, quote: Quote, found: Quote) =>
  draft.quotes.some((kept) => isSameQuote(kept, quote))
    ? withQuote(draft, found, quote)
    : draft;
