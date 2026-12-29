import { diffArrays } from "diff";

export const diffBudget = { maxEditLength: 1024 };

type Part = string | { original: string; revised: string };

export function wordDiff(original: string, revised: string, locale?: string) {
  if (original === revised) return [original];
  const words = new Intl.Segmenter(locale, { granularity: "word" });
  function tokens(value: string) {
    return Array.from(words.segment(value), (piece) => piece.segment);
  }
  const changes = diffArrays(tokens(original), tokens(revised), diffBudget);
  if (!changes) return;
  let shared = 0;
  let deleted = 0;
  let inserted = 0;
  for (const { value, added, removed } of changes) {
    for (const token of value) {
      if (!/[\p{L}\p{N}]/u.test(token)) continue;
      if (removed) {
        deleted++;
      } else if (added) {
        inserted++;
      } else {
        shared++;
      }
    }
  }
  if (shared < deleted && shared < inserted) return [{ original, revised }];
  const parts: Part[] = [];
  let before = "";
  let after = "";
  function flush() {
    if (!before && !after) return;
    parts.push({ original: before, revised: after });
    before = after = "";
  }
  changes.forEach(({ value, removed, added }, i) => {
    const text = value.join("");
    if (removed) {
      before += text;
    } else if (added) {
      after += text;
    } else if (
      before &&
      after &&
      /^[^\S\r\n]+$/u.test(text) &&
      changes[i + 1]?.removed
    ) {
      before += text;
      after += text;
    } else {
      flush();
      parts.push(text);
    }
  });
  flush();
  return parts;
}
