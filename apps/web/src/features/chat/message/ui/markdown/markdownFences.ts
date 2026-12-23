export interface Fence {
  marker: string;
  start: number;
  body: number;
  language?: string;
  close?: { start: number; end: number };
}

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
