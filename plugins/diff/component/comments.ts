import type { ComparisonMode } from "@flame/runtime-client/wire";
import type { DiffLineRange } from "@flame/ui";
import type { VisualDiff } from "./visualDiff";

type FileDiff = NonNullable<ReturnType<VisualDiff["patches"]["get"]>>;

/** What a comment is about, held by what the lines say rather than by their numbers alone. */
export interface CommentSubject {
  /** The comparison it was written in. */
  readonly mode: ComparisonMode;
  readonly path: string;
  readonly lines?: DiffLineRange;
  readonly code?: readonly string[];
}

export interface ReviewComment extends CommentSubject {
  readonly id: string;
  readonly text: string;
}

export interface CommentPlace {
  readonly path: string;
  readonly lines?: DiffLineRange;
  /** The lines it was written about no longer read as they did. */
  readonly outdated: boolean;
}

const QUOTED_LINES = 12;
const QUOTED_LINE_LENGTH = 512;

function shownParts(file: FileDiff, side: DiffLineRange["side"]) {
  return file.hunks.map((hunk) =>
    side === "before"
      ? {
          first: hunk.deletionStart,
          code: file.deletionLines.slice(
            hunk.deletionLineIndex,
            hunk.deletionLineIndex + hunk.deletionCount,
          ),
        }
      : {
          first: hunk.additionStart,
          code: file.additionLines.slice(
            hunk.additionLineIndex,
            hunk.additionLineIndex + hunk.additionCount,
          ),
        },
  );
}

/** Captures the lines as shown. A range ends where the diff leaves lines out. */
export function commentSubject(
  { comparison, patches }: VisualDiff,
  path: string,
  lines?: DiffLineRange,
): CommentSubject {
  const subject = { mode: comparison.mode, path };
  if (!lines) return subject;
  const file = patches.get(path);
  const part =
    file &&
    shownParts(file, lines.side).find(
      ({ first, code }) =>
        lines.start >= first && lines.start < first + code.length,
    );
  if (!part) throw new Error("review lines are outside the diff");
  const { first, code } = part;
  const end = Math.min(lines.end, first + code.length - 1);
  return {
    ...subject,
    lines: { ...lines, end },
    code: code.slice(lines.start - first, end - first + 1),
  };
}

function nearestMatch(
  file: FileDiff,
  { side, start }: DiffLineRange,
  wanted: readonly string[],
): number | undefined {
  let nearest: number | undefined;
  for (const { first, code } of shownParts(file, side)) {
    for (let at = 0; at + wanted.length <= code.length; at++) {
      const line = first + at;
      if (
        (nearest === undefined ||
          Math.abs(line - start) < Math.abs(nearest - start)) &&
        wanted.every((text, offset) => code[at + offset] === text)
      ) {
        nearest = line;
      }
    }
  }
  return nearest;
}

/** Where a comment belongs in a later reading, following its lines when they moved. */
export function placeComment(
  { files, patches }: VisualDiff,
  { path, lines, code }: CommentSubject,
): CommentPlace | undefined {
  const change =
    files.find((file) => file.path === path) ??
    files.find((file) => file.oldPath === path);
  if (!change) return;
  if (!lines || !code) return { path: change.path, outdated: false };
  const file = patches.get(change.path);
  const start = file && nearestMatch(file, lines, code);
  if (start === undefined) return { path: change.path, outdated: true };
  return {
    path: change.path,
    lines: { side: lines.side, start, end: start + code.length - 1 },
    outdated: false,
  };
}

const SCOPES: Record<ComparisonMode, string> = {
  all: "the uncommitted changes",
  staged: "the staged changes",
  unstaged: "the unstaged changes",
  base: "the changes on this branch",
};

function quoted(code: readonly string[]): string {
  const lines = code
    .slice(0, QUOTED_LINES)
    .map((line) => line.replace(/\r?\n$/, ""))
    .map((line) =>
      line.length > QUOTED_LINE_LENGTH
        ? `${line.slice(0, QUOTED_LINE_LENGTH)}…`
        : line,
    );
  if (code.length > QUOTED_LINES) lines.push("…");
  return lines.map((line) => `> ${line}`).join("\n");
}

function described(comment: ReviewComment, accepted: VisualDiff): string {
  const current =
    comment.mode === accepted.comparison.mode
      ? placeComment(accepted, comment)
      : undefined;
  const lines = current?.lines ?? comment.lines;
  const location = [current?.path ?? comment.path];
  if (lines) {
    location.push(
      lines.start === lines.end
        ? `${lines.start}`
        : `${lines.start}-${lines.end}`,
    );
  }
  const notes = [
    lines?.side === "before" && "in the version before the change",
    current?.outdated && "these lines have changed since",
  ].filter(Boolean);
  return [
    location.join(":") + (notes.length ? ` (${notes.join("; ")})` : ""),
    ...(comment.code ? [quoted(comment.code)] : []),
    comment.text,
  ].join("\n");
}

/** What the model reads: each place, the code as it was commented on, and the comment. */
export function commentsText(
  folder: string,
  comments: readonly ReviewComment[],
  accepted: VisualDiff,
): string {
  return [...Map.groupBy(comments, ({ mode }) => mode)]
    .map(([mode, written]) =>
      [
        `Review comments on ${SCOPES[mode]} in ${folder}`,
        ...written.map((comment) => described(comment, accepted)),
      ].join("\n\n"),
    )
    .join("\n\n");
}
