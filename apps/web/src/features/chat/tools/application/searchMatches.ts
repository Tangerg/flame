/**
 * Finds the plain words a pattern asks for. The pattern itself stays out of the page, where one
 * that is quick for the Runtime can run without end.
 */
export function searchHighlight(pattern: unknown) {
  if (typeof pattern !== "string") return undefined;
  const words = pattern
    .replace(/^\(\?i\)/, "")
    .split("|")
    .map((word) => word.replace(/\\b|^\^|\$$/g, ""))
    .filter((word) => !/\\[a-z]|(?<!\\)[*+?()[\]{}^$]/i.test(word))
    .map((word) => word.replace(/\\(.)/g, "$1"))
    .filter((word) => word !== "");
  if (words.length === 0) return undefined;
  return { words, ignoreCase: pattern.startsWith("(?i)") };
}
