import { expect, it } from "vitest";
import { presentDiff, worktreeReviewProgress, type Query } from "./diffRead";
import { parseVisualDiff } from "./visualDiff";

it("copies the selected Git patch in the reader and available text patches in the overview", () => {
  const text = [
    "diff --git a/Notes.txt b/Notes.txt",
    "--- a/Notes.txt",
    "+++ b/Notes.txt",
    "@@ -1 +1 @@",
    "-Before",
    "+After",
    "\\ No newline at end of file",
    "",
  ].join("\n");
  const binary =
    "diff --git a/Image.bin b/Image.bin\nBinary files a/Image.bin and b/Image.bin differ\n";
  const rename = [
    "diff --git a/Archive.txt b/Renamed.txt",
    "similarity index 100%",
    "rename from Archive.txt",
    "rename to Renamed.txt",
    "",
  ].join("\n");
  const query: Query = { mode: "worktree" };
  const accepted = {
    ...parseVisualDiff({
      type: "visual",
      baseline: { type: "head", commit: "d8de9942" },
      visual: {
        budget: { files: 10, rows: 100, bytes: 4096 },
        truncated: false,
        manifest: [
          { path: "Image.bin", status: "modified", binary: true },
          { path: "Legacy.txt", status: "modified", nonUtf8Patch: true },
          { path: "Notes.txt", status: "modified", added: 1, removed: 1 },
          { path: "Renamed.txt", status: "renamed", previousPath: "Archive.txt" },
        ],
        patch: binary + text + rename,
      },
    }),
    query,
    at: "2026-12-07T00:00:00Z",
  };
  const reader = (path: string) =>
    presentDiff(
      { loading: false, accepted },
      { view: "file", path, returnTo: "files" },
      query,
    );

  expect(accepted.clipboardPatch).toBe(text + rename);
  expect(accepted.clipboardPartial).toBe(true);
  expect(reader("Notes.txt").filePatch).toBe(text);
  expect(reader("Renamed.txt")).toMatchObject({
    filePatch: rename,
    readableRendering: undefined,
  });
  expect(reader("Image.bin").filePatch).toBeUndefined();
  expect(reader("Legacy.txt").filePatch).toBeUndefined();

  const viewed = new Map([
    ["Notes.txt", { baseline: accepted.diff.baseline, patch: text }],
    ["Renamed.txt", { baseline: accepted.diff.baseline, patch: rename }],
  ]);
  const read = { loading: false, accepted };
  expect(worktreeReviewProgress(read, viewed)).toEqual({ remaining: 0, total: 2 });
  const updated = {
    ...accepted,
    ...parseVisualDiff({
      ...accepted.diff,
      visual: { ...accepted.diff.visual, patch: accepted.diff.visual.patch.replace("+After", "+Other") },
    }),
  };
  expect(worktreeReviewProgress({ loading: false, accepted: updated }, viewed))
    .toEqual({ remaining: 1, total: 2 });
  expect(worktreeReviewProgress({ loading: true, accepted }, viewed)).toBeUndefined();
  expect(worktreeReviewProgress({ ...read, error: { cause: new Error("read failed") } }, viewed))
    .toBeUndefined();
  expect(worktreeReviewProgress({
    loading: false,
    accepted: {
      ...accepted,
      diff: { ...accepted.diff, visual: { ...accepted.diff.visual, truncated: true } },
    },
  }, viewed)).toBeUndefined();
});
