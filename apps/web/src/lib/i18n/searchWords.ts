import { activeLocale, localeToBcp47 } from "./index";

const COMPACT_WORD_SCRIPT = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]/u;

export function searchWithWordSegmentation<Result>(
  terms: readonly string[],
  find: (terms: readonly string[]) => Result[],
): Result[] {
  const results = find(terms);
  if (results.length || !terms.some((term) => COMPACT_WORD_SCRIPT.test(term))) return results;

  const segmenter = new Intl.Segmenter(localeToBcp47(activeLocale()), { granularity: "word" });
  const words = terms.flatMap((term) =>
    COMPACT_WORD_SCRIPT.test(term)
      ? Array.from(segmenter.segment(term)).flatMap(({ segment, isWordLike }) =>
          isWordLike ? [segment] : [],
        )
      : [term],
  );
  return find(words);
}
