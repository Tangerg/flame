import type { FileChange, Comparison } from "@flame/runtime-client/wire";
import type { DiffLineRange } from "@flame/ui";
import { matchesFileVersion, type Read } from "./diffRead";
import { parseVisualDiff, type Query, type readVisualDiff } from "./visualDiff";

type Accepted = NonNullable<Read["accepted"]>;
type Rendered = NonNullable<ReturnType<Accepted["rendered"]["get"]>>;

export interface ReviewSource {
  file: FileChange;
  rendered: Rendered;
  query: Query;
  comparison: Comparison;
  at: string;
}

export interface ReviewNote {
  id: string;
  source: ReviewSource;
  lines?: DiffLineRange;
  text: string;
}

export function reviewSource(
  accepted: Accepted | undefined,
  file: FileChange | undefined,
): ReviewSource | undefined {
  if (!file || file.binary || !accepted) return;
  const rendered = accepted.rendered.get(file.path);
  if (rendered) {
    return {
      file,
      rendered,
      query: accepted.query,
      comparison: accepted.comparison,
      at: accepted.at,
    };
  }
}

function locateLines(
  source: ReviewSource,
  { side, start, end }: DiffLineRange,
) {
  if (start > end) return;
  const { file } = source.rendered;
  const before = side === "before";
  // Separate hunks omit source lines even when both endpoints are visible.
  for (const hunk of file.hunks) {
    const first = before ? hunk.deletionStart : hunk.additionStart;
    const count = before ? hunk.deletionCount : hunk.additionCount;
    if (start >= first && end < first + count) {
      const offset = before ? hunk.deletionLineIndex : hunk.additionLineIndex;
      return {
        lines: before ? file.deletionLines : file.additionLines,
        index: offset + start - first,
      };
    }
  }
}

export function readLineRange(
  source: ReviewSource,
  side: DiffLineRange["side"],
  input: string,
): DiffLineRange | undefined {
  const match = /^([1-9]\d*)(?:\s*[-–]\s*([1-9]\d*))?$/.exec(input.trim());
  if (!match) return;
  const start = Number(match[1]);
  const end = Number(match[2] ?? match[1]);
  const range = { side, start, end };
  return locateLines(source, range) ? range : undefined;
}

export async function staleReviewNotes(
  notes: readonly ReviewNote[],
  read: (query: Query) => ReturnType<typeof readVisualDiff>,
): Promise<ReadonlySet<string>> {
  const comparisons = new Map<string, ReturnType<typeof parseVisualDiff>>();
  const stale = new Set<string>();
  for (const note of notes) {
    const { source } = note;
    const key = JSON.stringify([source.query.mode, source.query.path]);
    let current = comparisons.get(key);
    if (!current) {
      current = parseVisualDiff(await read(source.query));
      comparisons.set(key, current);
    }
    const version = {
      comparison: source.comparison,
      patch: source.rendered.source,
    };
    if (!matchesFileVersion(current, source.file.path, version))
      stale.add(note.id);
  }
  return stale;
}

function codeExcerpt(source: ReviewSource, range: DiffLineRange) {
  const location = locateLines(source, range);
  if (!location) throw new Error("review range is outside the captured diff");
  const { lines, index } = location;
  const count = Math.min(12, range.end - range.start + 1);
  return lines.slice(index, index + count).map((text, offset) => ({
    line: range.start + offset,
    text: text.slice(0, 512),
  }));
}

export function reviewReference(
  workspace: string,
  notes: readonly ReviewNote[],
  stale: ReadonlySet<string>,
): string {
  return JSON.stringify(
    {
      workspace,
      reviewFeedback: notes.map(({ id, source, text, lines }) => ({
        file: source.file.path,
        oldPath: source.file.oldPath,
        comparison: source.comparison,
        changeId: source.file.id,
        capturedAt: source.at,
        beforeBlob: source.rendered.file.prevObjectId,
        afterBlob: source.rendered.file.newObjectId,
        lines,
        excerpt: lines ? codeExcerpt(source, lines) : undefined,
        locationMayBeStale: stale.has(id) || undefined,
        comment: text,
      })),
    },
    null,
    2,
  );
}
