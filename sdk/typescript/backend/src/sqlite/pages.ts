import type { SQLInputValue, SQLOutputValue } from "node:sqlite";
import type { Database } from "./database.ts";

/**
 * A cursor names a place in the order, which stays when its entry is removed.
 * Portable schemas only know repetitions of a fixed length.
 */
export const CURSOR_PATTERN = /^[0-9]{16}$/;

// A reader waits for a whole page, so one with large entries ends early.
const PAGE_BYTES = 2 * 1024 * 1024;

export interface PageRequest {
  readonly before?: string | undefined;
  readonly limit: number;
}

export interface Page<T> {
  readonly entries: T[];
  readonly next?: string;
}

/**
 * Reads a page newest first. The select ends in a condition and offers the
 * sequence of each entry, and its size where entries can be large.
 */
export function readPage<T>(
  db: Database,
  select: string,
  parameters: readonly SQLInputValue[],
  { before, limit }: PageRequest,
  entry: (row: Record<string, SQLOutputValue>) => T,
): Page<T> {
  const rows = db
    .prepare(`${select} AND sequence<? ORDER BY sequence DESC LIMIT ?`)
    .iterate(
      ...parameters,
      before === undefined ? Number.MAX_SAFE_INTEGER : Number(before),
      limit + 1,
    );
  const entries: T[] = [];
  let last = "";
  let size = 0;
  for (const row of rows) {
    size += Number(row.size ?? 0);
    if (entries.length === limit || (entries.length > 0 && size > PAGE_BYTES)) {
      return { entries, next: last };
    }
    entries.push(entry(row));
    last = String(row.sequence).padStart(16, "0");
  }
  return { entries };
}
