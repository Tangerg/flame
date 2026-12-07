import type {
  Diff,
  DiffBaseline,
  WorkspaceRef,
} from "@flame/runtime-client/wire";
import type { DiffLineRange } from "@flame/ui";
import type { DiffFile, Query, Read } from "./diffRead";
import { parseVisualDiff } from "./visualDiff";

type Accepted = NonNullable<Read["accepted"]>;
type Rendered = NonNullable<ReturnType<Accepted["rendered"]["get"]>>;

export interface ReviewSource {
  file: DiffFile;
  rendered: Rendered;
  query: Query;
  baseline: DiffBaseline;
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
  file: DiffFile | undefined,
): ReviewSource | undefined {
  if (!file || file.binary || !accepted) return;
  const rendered = accepted.rendered.get(file.path);
  if (rendered) {
    return {
      file,
      rendered,
      query: accepted.query,
      baseline: accepted.diff.baseline,
      at: accepted.at,
    };
  }
}

function codeAt(
  source: ReviewSource,
  side: DiffLineRange["side"],
  line: number,
): string | undefined {
  const { file } = source.rendered;
  const before = side === "before";
  for (const hunk of file.hunks) {
    const first = before ? hunk.deletionStart : hunk.additionStart;
    const count = before ? hunk.deletionCount : hunk.additionCount;
    if (line >= first && line < first + count) {
      const offset = before ? hunk.deletionLineIndex : hunk.additionLineIndex;
      return (before ? file.deletionLines : file.additionLines)[
        offset + line - first
      ];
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
  if (
    start <= end &&
    codeAt(source, side, start) !== undefined &&
    codeAt(source, side, end) !== undefined
  ) {
    return { side, start, end };
  }
}

function sameBaseline(first: DiffBaseline, second: DiffBaseline): boolean {
  if (first.type === "emptyTree" || second.type === "emptyTree")
    return first.type === second.type;
  return first.type === second.type && first.commit === second.commit;
}

export function matchesReviewSource(
  source: ReviewSource,
  comparison: ReturnType<typeof parseVisualDiff>,
): boolean {
  return (
    sameBaseline(source.baseline, comparison.diff.baseline) &&
    comparison.rendered.get(source.file.path)?.source === source.rendered.source
  );
}

export async function staleReviewNotes(
  notes: readonly ReviewNote[],
  read: (query: Query) => Promise<Diff>,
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
    if (!matchesReviewSource(source, current)) stale.add(note.id);
  }
  return stale;
}

function codeExcerpt(source: ReviewSource, lines: DiffLineRange) {
  const { start, end, side } = lines;
  return Array.from(
    { length: Math.min(12, end - start + 1) },
    (_, offset) => start + offset,
  ).flatMap((line) => {
    const text = codeAt(source, side, line);
    return text === undefined ? [] : [{ line, text: text.slice(0, 512) }];
  });
}

export function reviewReference(
  workspace: WorkspaceRef,
  notes: readonly ReviewNote[],
  stale: ReadonlySet<string>,
): string {
  return JSON.stringify(
    {
      workspace: workspace.path,
      reviewFeedback: notes.map(({ id, source, text, lines }) => ({
        file: source.file.path,
        previousPath: source.file.previousPath,
        comparison: source.query.mode,
        baseline: source.baseline,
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
