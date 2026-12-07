import { expect, it } from "vitest";
import { presentDiff, type Query } from "./diffRead";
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
});
