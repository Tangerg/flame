/** Source offsets in UTF-16. An absent close marks a fence still receiving text. */
export interface Fence {
  marker: string;
  start: number;
  body: number;
  language?: string;
  close?: { start: number; end: number };
}

/**
 * A closing fence can start with up to three spaces. Hold the entire
 * possible delimiter, even if the indentation arrived in its own chunk.
 * Withdrawing a published prefix would replace an active editor.
 */
export function openBodyEnd(source: string, marker: string) {
  const start = source.lastIndexOf("\n") + 1;
  const tail = source.slice(start).replace(/^ {0,3}/, "");
  return marker.startsWith(tail) ? start : source.length;
}

/** Yields matching fences in source order, including an unfinished final block. */
export function* markdownFences(source: string): Generator<Fence> {
  let fence: Fence | undefined;
  for (const match of source.matchAll(/^ {0,3}(\x60{3,}|~{3,})([^\n]*)/gm)) {
    const marker = match[1]!;
    const info = match[2]!.trim();
    const end = match.index + match[0].length;
    if (fence) {
      if (marker.startsWith(fence.marker) && !info) {
        yield { ...fence, close: { start: match.index, end } };
        fence = undefined;
      }
    } else if (marker[0] !== "`" || !info.includes("`")) {
      const language = /^([a-z0-9][a-z0-9_+-]*)[ \t]+render$/.exec(info)?.[1];
      fence = { marker, start: match.index, body: end + 1, language };
    }
  }
  if (fence) yield fence;
}
