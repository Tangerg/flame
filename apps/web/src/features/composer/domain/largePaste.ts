const LARGE_PASTE_LINES = 12;

const LARGE_PASTE_CHARS = 1600;

export function isLargePaste(text: string): boolean {
  return text.length >= LARGE_PASTE_CHARS || text.split("\n").length >= LARGE_PASTE_LINES;
}
