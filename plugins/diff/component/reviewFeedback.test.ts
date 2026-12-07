import { expect, it } from "vitest";
import type { Diff } from "@flame/runtime-client/wire";
import {
  matchesReviewSource,
  readLineRange,
  reviewReference,
  reviewSource,
} from "./reviewFeedback";
import { parseVisualDiff } from "./visualDiff";

function comparison(after = "After") {
  return {
    type: "visual",
    baseline: { type: "head", commit: "1234567" },
    visual: {
      budget: { files: 10, rows: 100, bytes: 4096 },
      truncated: false,
      manifest: [
        { path: "Notes.txt", status: "modified", added: 1, removed: 1 },
      ],
      patch: [
        "diff --git a/Notes.txt b/Notes.txt",
        "index 1111111..2222222 100644",
        "--- a/Notes.txt",
        "+++ b/Notes.txt",
        "@@ -7 +12 @@",
        "-Before",
        `+${after}`,
        "",
      ].join("\n"),
    },
  } satisfies Extract<Diff, { type: "visual" }>;
}

const snapshot = comparison();
const source = reviewSource(
  {
    ...parseVisualDiff(snapshot),
    query: { mode: "worktree", path: "Notes.txt" },
    at: "2026-12-07T00:00:00Z",
  },
  snapshot.visual.manifest[0],
)!;

it("keeps the selected side, captured source and comparison with the feedback", () => {
  expect(readLineRange(source, "after", "7")).toBeUndefined();
  expect(readLineRange(source, "before", "7–9")).toBeUndefined();
  const lines = readLineRange(source, "before", "7");
  const reference = reviewReference(
    { path: "/workspace" },
    [{ id: "first", source, text: "Keep the old wording.", lines }],
    new Set(),
  );
  expect(JSON.parse(reference)).toMatchObject({
    workspace: "/workspace",
    reviewFeedback: [
      {
        file: "Notes.txt",
        comparison: "worktree",
        baseline: snapshot.baseline,
        afterBlob: "2222222",
        lines: { side: "before", start: 7, end: 7 },
        excerpt: [{ line: 7, text: "Before\n" }],
        comment: "Keep the old wording.",
      },
    ],
  });
});

it("detects changed patches and baselines against the captured comparison", () => {
  expect(matchesReviewSource(source, parseVisualDiff(snapshot))).toBe(true);
  expect(
    matchesReviewSource(source, parseVisualDiff(comparison("Different"))),
  ).toBe(false);
  expect(
    matchesReviewSource(
      source,
      parseVisualDiff({
        ...snapshot,
        baseline: { type: "head", commit: "7654321" },
      }),
    ),
  ).toBe(false);
});
