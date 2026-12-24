const LONGEST = 60;

/** A record's first words, for a title or a label that has to name it. */
export function shortName(text: string) {
  const words = text.replace(/\s+/gu, " ").trim();
  return words.length > LONGEST
    ? `${words.slice(0, LONGEST).trimEnd()}…`
    : words;
}
