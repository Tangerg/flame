import { type SearchResult } from "@/features/chat/public/tools/toolResult";

export interface MatchedLine {
  number?: number;
  text: string;
}

export interface MatchedFile {
  path: string;
  lines: MatchedLine[];
}

export function matchesByFile(hits: SearchResult["hits"]): MatchedFile[] {
  const files = new Map<string, MatchedFile>();
  for (const { path, line, text } of hits) {
    const file = files.get(path) ?? { path, lines: [] };
    files.set(path, file);
    if (text !== undefined) file.lines.push({ number: line, text: text.trim() });
  }
  return [...files.values()];
}

/**
 * Finds the plain words a pattern asks for. The pattern itself stays out of the page, where one
 * that is quick for the Runtime can run without end.
 */
export function wordFinder(pattern: unknown): RegExp | undefined {
  if (typeof pattern !== "string") return undefined;
  const words = pattern
    .replace(/^\(\?i\)/, "")
    .split("|")
    .map((word) => word.replace(/\\b|^\^|\$$/g, ""))
    .filter((word) => !/\\[a-z]|(?<!\\)[*+?()[\]{}^$]/i.test(word))
    .map((word) => word.replace(/\\(.)/g, "$1"))
    .filter((word) => word !== "");
  if (words.length === 0) return undefined;
  const literal = words.map((word) => word.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&"));
  return new RegExp(`(${literal.join("|")})`, pattern.startsWith("(?i)") ? "i" : "");
}
