import { VISUAL_WORKSPACE_ID } from "./agentFixtureFacts";

import type { Diff, ComparisonMode, FileChange } from "@flame/runtime-client/wire";

export const ACTIVE_DIFF_FILE = "apps/web/src/features/shell/workbench/panel/DockResizer.tsx";
type VisualRead = Diff & { files: NonNullable<Diff["files"]> };
const LARGE_FILE_LINES = 4999;
const SDK_FILE = "sdk/go/protocol/session.go";
const DOCK_LINES = [
  "@@ -104,8 +104,20 @@ export function DockResizer",
  " const rail = railRef.current;",
  "-const width = clampDockWidth(persistedWidth, row.clientWidth);",
  "-const origin = event.clientX;",
  "-let dragging = true;",
  '-window.addEventListener("pointermove", move);',
  '-window.addEventListener("pointerup", finish);',
  "-row.style.setProperty(DOCK_WIDTH_PROPERTY, `${width}px`);",
  "+const currentWidth = readDockWidth(row);",
  "+const nextWidth = clampDockWidth(currentWidth + delta, row.clientWidth);",
  "+row.style.setProperty(DOCK_WIDTH_PROPERTY, `${nextWidth}px`);",
  '+rail.setAttribute("aria-valuenow", String(nextWidth));',
  "+const origin = captureCurrentScope();",
  "+const session = new PointerSession(event, rail, {",
  "+  move(delta) {",
  "+    if (!origin.current()) return;",
  "+    preview(currentWidth + delta.x);",
  "+  },",
  "+  complete() {",
  "+    if (origin.current()) commit(nextWidth);",
  "+  },",
  "+  cancel() {",
  "+    if (origin.current()) preview(currentWidth);",
  "+  },",
  "+  retire() {},",
  "+});",
  " return session;",
];
const SDK_LINES = [
  "@@ -48,5 +48,9 @@ func (session *Session) Commit",
  " func (session *Session) Commit(ctx context.Context) error {",
  "-\tvalues := session.values",
  "-\tsession.persist(values)",
  "-\treturn session.store.Save(ctx, session)",
  "+\tsnapshot := session.snapshot()",
  "+\tif err := snapshot.Validate(); err != nil {",
  "+\t\treturn err",
  "+\t}",
  "+\tif err := ctx.Err(); err != nil { return err }",
  "+\tsession.accept(snapshot)",
  "+\treturn session.records.Commit(ctx, snapshot)",
  " }",
];

interface CapturedFile {
  change: Pick<FileChange, "path" | "kind" | "addedLines" | "deletedLines" | "oldPath"> & {
    binary?: boolean;
  };
  body: readonly string[];
}

function patchFile({ change, body }: CapturedFile) {
  const old = change.oldPath ?? change.path;
  const added = change.kind === "added" || change.kind === "untracked";
  const deleted = change.kind === "deleted";
  const lines = [`diff --git ${JSON.stringify(`a/${old}`)} ${JSON.stringify(`b/${change.path}`)}`];
  if (added) lines.push("new file mode 100644");
  if (deleted) lines.push("deleted file mode 100644");
  if (change.oldPath) {
    lines.push(
      `similarity index ${body.length ? 80 : 100}%`,
      `rename from ${change.oldPath}`,
      `rename to ${change.path}`,
    );
  }
  if (change.binary) {
    lines.push(
      `Binary files ${added ? "/dev/null" : `a/${old}`} and ${deleted ? "/dev/null" : `b/${change.path}`} differ`,
    );
  } else if (body.length) {
    lines.push(
      `--- ${added ? "/dev/null" : JSON.stringify(`a/${old}`)}`,
      `+++ ${deleted ? "/dev/null" : JSON.stringify(`b/${change.path}`)}`,
      ...body,
    );
  } else if (change.kind === "modified") {
    lines.push("old mode 100644", "new mode 100755");
  }
  return [...lines, ""].join("\n");
}

interface ReadSelection {
  firstPath?: string;
  path?: string;
}
const HEAD: VisualRead["comparison"] = {
  mode: "all",
  before: "head",
  after: "worktree",
  workspaceId: VISUAL_WORKSPACE_ID,
  repositoryId: "repo",
  revision: "head_1",
  head: "1234567890abcdef1234567890abcdef12345678",
  indexDigest: "a".repeat(64),
};
const MERGE_BASE: VisualRead["comparison"] = {
  ...HEAD,
  mode: "base",
  before: "mergeBase",
  baseCommit: "abcdef1234567890abcdef1234567890abcdef12",
  revision: "base_1",
};
function visualRead(
  files: readonly CapturedFile[],
  comparison: VisualRead["comparison"],
  path?: string,
): VisualRead {
  return {
    comparison,
    format: "unified",
    files: files
      .filter((file) => !path || file.change.path === path)
      .map((file) => ({
        change: {
          id: file.change.path,
          staged: false,
          unstaged: true,
          nonUtf8: false,
          binary: false,
          ...file.change,
        },
        ...(file.change.kind === "conflict"
          ? { reason: "conflict" as const }
          : file.change.binary
            ? { reason: "binary" as const }
            : { text: patchFile(file) }),
      })),
  };
}
function dockFile(path: string): CapturedFile {
  return { change: { path, kind: "modified", addedLines: 18, deletedLines: 6 }, body: DOCK_LINES };
}

export function reviewDiff({ firstPath = ACTIVE_DIFF_FILE, path }: ReadSelection = {}): VisualRead {
  return visualRead(
    [
      dockFile(firstPath),
      {
        change: { path: SDK_FILE, kind: "modified", addedLines: 7, deletedLines: 3 },
        body: SDK_LINES,
      },
    ],
    HEAD,
    path,
  );
}

const RENAME_PATH = "docs/layout/导航说明.md";
const PREVIOUS_PATH = "docs/layout/旧导航.md";
const BINARY_PATH = "assets/flame-logo.png";
export function branchReviewDiff(path?: string): VisualRead {
  return visualRead(
    [
      dockFile(ACTIVE_DIFF_FILE),
      {
        change: {
          path: RENAME_PATH,
          oldPath: PREVIOUS_PATH,
          kind: "renamed",
          addedLines: 0,
          deletedLines: 0,
        },
        body: [],
      },
      {
        change: { path: BINARY_PATH, kind: "modified", binary: true },
        body: [],
      },
    ],
    MERGE_BASE,
    path,
  );
}
export const BRANCH_REVIEW_DIFF = branchReviewDiff();

export function scaledReview(
  fileCount: number,
  { firstPath, path }: ReadSelection = {},
): VisualRead {
  const files: CapturedFile[] = [];
  for (let index = 0; index < Math.min(fileCount, 5000); index++) {
    const name =
      index === 0 && firstPath
        ? firstPath
        : `src/generated/module-${String(index).padStart(3, "0")}.ts`;
    const lines = ["@@ -1,18 +1,18 @@"];
    for (let line = 1; line <= 12; line++) {
      const code =
        index % 10 === 0
          ? `export const value${line} = ${JSON.stringify("x".repeat(320))};`
          : `export const value${line} = compute(${index}, ${line});`;
      lines.push(` ${code}`);
      if (line % 2 === 0) lines.push(`-${code} // before`, `+${code} // after`);
    }
    files.push({
      change: { path: name, kind: "modified", addedLines: 6, deletedLines: 6 },
      body: lines,
    });
  }
  return visualRead(files, HEAD, path);
}

export function evidenceDiff(
  path?: string,
  mode: ComparisonMode = "all",
  refreshed = false,
): VisualRead {
  const files: CapturedFile[] = [
    {
      change: { path: ACTIVE_DIFF_FILE, kind: "modified", addedLines: 2, deletedLines: 2 },
      body: [
        "@@ -1,4 +1,4 @@",
        " alpha中🙂omega\r",
        "-old\tvalue\r",
        mode === "base" ? "+branch\tvalue\r" : "+new\tvalue\r",
        " \r",
        "-tail-before",
        "\\ No newline at end of file",
        mode === "base" ? (refreshed ? "+refreshed-after" : "+branch-after") : "+tail-after",
        "\\ No newline at end of file",
      ],
    },
    {
      change: {
        path: "docs/新名字.md",
        oldPath: "docs/旧名字.md",
        kind: "renamed",
        addedLines: 0,
        deletedLines: 0,
      },
      body: [],
    },
    { change: { path: "assets/image.bin", kind: "modified", binary: true }, body: [] },
  ];
  if (mode === "all") {
    files.push({
      change: { path: "empty.txt", kind: "untracked", addedLines: 0, deletedLines: 0 },
      body: [],
    });
  }
  return visualRead(files, mode === "base" ? MERGE_BASE : HEAD, path);
}

export function conflictDiff(): VisualRead {
  return visualRead([{ change: { path: ACTIVE_DIFF_FILE, kind: "conflict" }, body: [] }], HEAD);
}

export function largeFileDiff(path?: string): VisualRead {
  return visualRead(
    [
      {
        change: {
          path: ACTIVE_DIFF_FILE,
          kind: "untracked",
          addedLines: LARGE_FILE_LINES,
          deletedLines: 0,
        },
        body: [
          `@@ -0,0 +1,${LARGE_FILE_LINES} @@`,
          ...Array.from(
            { length: LARGE_FILE_LINES },
            (_, index) => `+export const item${index + 1} = ${index + 1};`,
          ),
        ],
      },
    ],
    HEAD,
    path,
  );
}
