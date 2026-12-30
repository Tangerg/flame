/** A place in a text of numbered lines. */
export interface Passage {
  firstLine: number;
  lastLine: number;
  /** A part of a single line, counted in characters from 1. Whole lines have none. */
  firstColumn?: number;
  lastColumn?: number;
}

const characters = (text: string) => [...text].length;
const breaks = (text: string) => text.split("\n").length - 1;

/** The words at a place, or nothing where the text does not reach that far. */
export function passageText(
  text: string,
  { firstLine, lastLine, firstColumn, lastColumn }: Passage,
): string | undefined {
  const lines = text.split("\n");
  if (firstLine < 1 || lastLine < firstLine || lastLine > lines.length) return;
  if (firstColumn === undefined || lastColumn === undefined) {
    return lines.slice(firstLine - 1, lastLine).join("\n");
  }
  const line = [...lines[firstLine - 1]!];
  if (
    firstLine !== lastLine ||
    firstColumn < 1 ||
    lastColumn < firstColumn ||
    lastColumn > line.length
  ) {
    return;
  }
  return line.slice(firstColumn - 1, lastColumn).join("");
}

/**
 * The place of a part of the text, given by its offsets. More than one line is
 * always taken whole, without the empty ends a selection easily runs over.
 */
export function passageAt(
  text: string,
  start: number,
  end: number,
): Passage | undefined {
  const selected = text.slice(start, end);
  if (!selected.trim()) return;
  const from = start + (/^\s*\n/.exec(selected)?.[0].length ?? 0);
  const to = end - (/\n\s*$/.exec(selected)?.[0].length ?? 0);
  const firstLine = breaks(text.slice(0, from)) + 1;
  const lastLine = firstLine + breaks(text.slice(from, to));
  if (firstLine !== lastLine) return { firstLine, lastLine };
  const lineStart = text.lastIndexOf("\n", from - 1) + 1;
  const lineEnd = text.indexOf("\n", to);
  if (from === lineStart && to === (lineEnd < 0 ? text.length : lineEnd)) {
    return { firstLine, lastLine };
  }
  const firstColumn = characters(text.slice(lineStart, from)) + 1;
  return {
    firstLine,
    lastLine,
    firstColumn,
    lastColumn: firstColumn + characters(text.slice(from, to)) - 1,
  };
}

export const isSamePassage = (
  left: Passage | undefined,
  right: Passage | undefined,
) =>
  left?.firstLine === right?.firstLine &&
  left?.lastLine === right?.lastLine &&
  left?.firstColumn === right?.firstColumn &&
  left?.lastColumn === right?.lastColumn;
