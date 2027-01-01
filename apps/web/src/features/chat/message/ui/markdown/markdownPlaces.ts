import type { Element } from "hast";

/** Something read from a text. What the reader adds by itself stands nowhere in it. */
export type Placed = Pick<Element, "position">;

/** Where the line begins that something begins in. */
export function lineStart({ position }: Placed): number | undefined {
  return position && position.start.offset! - position.start.column + 1;
}

export function isBlankBetween(before: Placed, next: Placed): boolean {
  return next.position!.start.line - before.position!.end.line > 1;
}
