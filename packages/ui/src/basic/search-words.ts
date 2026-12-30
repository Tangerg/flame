import { Combobox } from "@base-ui/react/combobox";

const COMPACT_WORD_SCRIPT =
  /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]/u;

export function searchWithWordSegmentation<Result>(
  terms: readonly string[],
  find: (terms: readonly string[]) => Result[],
): Result[] {
  const results = find(terms);
  if (results.length || !terms.some((term) => COMPACT_WORD_SCRIPT.test(term))) {
    return results;
  }

  const segmenter = new Intl.Segmenter(
    globalThis.document?.documentElement.lang || undefined,
    { granularity: "word" },
  );
  const words = terms.flatMap((term) =>
    COMPACT_WORD_SCRIPT.test(term)
      ? Array.from(segmenter.segment(term)).flatMap(
          ({ segment, isWordLike }) => (isWordLike ? [segment] : []),
        )
      : [term],
  );
  return find(words);
}

export interface Searchable {
  label: string;
  /** Other names a search finds it by. */
  keywords?: readonly string[];
}

/**
 * Finds what a query names, compared as the reader's language compares text. A full
 * name comes first, then the names and words it begins. Without a query it finds all.
 */
export function useMatches() {
  const matcher = Combobox.useFilter();
  return <Item extends Searchable>(items: readonly Item[], query: string) =>
    query.trim() ? rankedMatches(items, query, matcher) : items;
}

function rankedMatches<Item extends Searchable>(
  items: readonly Item[],
  query: string,
  { contains, startsWith }: ReturnType<typeof Combobox.useFilter>,
): Item[] {
  const terms = query.trim().split(/\s+/u);
  const phrase = terms.join(" ");
  const begins = (name: string, term: string) =>
    startsWith(name, term) ||
    name.split(/[^\p{L}\p{N}]+/u).some((word) => startsWith(word, term));

  function rank({ label, keywords = [] }: Item, sought: readonly string[]) {
    const names = [label, ...keywords];
    if (
      names.some(
        (name) => name.length === phrase.length && startsWith(name, phrase),
      )
    ) {
      return 0;
    }
    if (names.some((name) => begins(name, phrase))) return 1;
    if (terms.length > 1 && names.some((name) => contains(name, phrase))) {
      return 2;
    }
    if (sought.every((term) => names.some((name) => begins(name, term)))) {
      return 3;
    }
    return sought.every((term) => names.some((name) => contains(name, term)))
      ? 4
      : undefined;
  }

  return searchWithWordSegmentation(terms, (sought) => {
    const ranked: Item[][] = [[], [], [], [], []];
    for (const item of items) {
      const place = rank(item, sought);
      if (place !== undefined) ranked[place]!.push(item);
    }
    return ranked.flat();
  });
}
