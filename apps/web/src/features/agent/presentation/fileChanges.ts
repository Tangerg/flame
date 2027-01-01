import {
  FILE_HEADERS_ONLY,
  formatPatch,
  parsePatch,
  structuredPatch,
  type StructuredPatch,
} from "diff";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import type { BuiltinToolName } from "@/foundation/protocolValues.generated";
import { basename, workspaceFilePath } from "@/lib/path";

type RecordedChange = NonNullable<ToolCall["changes"]>[number];

/** One changed path and the diff that can be attributed to it. */
export interface FileChange extends Pick<RecordedChange, "path" | "status" | "from"> {
  added?: number;
  removed?: number;
  /** A unified diff of this file alone. */
  patch?: string;
  /** The patch holds only the replaced text, so its line numbers are not the file's. */
  excerpt?: true;
}

const byCall = new WeakMap<ToolCall, readonly FileChange[]>();

/** Inspect the proposal until success. Only the receipt can name files that changed. */
export function toolFileChanges(tool: ToolCall): readonly FileChange[] {
  const known = byCall.get(tool);
  if (known) return known;
  const changes = readChanges(tool);
  byCall.set(tool, changes);
  return changes;
}

/** What the arguments of an editing tool would change. */
export function requestedFileChanges(
  name: BuiltinToolName | undefined,
  args: Record<string, unknown>,
): readonly FileChange[] {
  if (name === "apply_patch") {
    return typeof args.patch === "string" ? patchedFiles(args.patch) : [];
  }
  return name === "edit" && typeof args.path === "string" ? [replacedText(args.path, args)] : [];
}

/** The texts that an edit would exchange, as its arguments hold them. */
export function requestedReplacement(args: Record<string, unknown>) {
  const { old_string: before, new_string: after, replace_all: all } = args;
  return typeof before === "string" &&
    before &&
    typeof after === "string" &&
    (all === undefined || typeof all === "boolean")
    ? { before, after, all: all === true }
    : undefined;
}

function replacedText(path: string, args: Record<string, unknown>, times = 1): FileChange {
  const change: FileChange = { path, status: "modified" };
  const { old_string: before, new_string: after } = args;
  if (typeof before !== "string" || typeof after !== "string") return change;
  return { ...change, ...replacement(basename(path), before, after, times) };
}

function readChanges(tool: ToolCall): readonly FileChange[] {
  const name = builtinToolName(tool);
  if (name !== "edit" && name !== "apply_patch") return [];
  const { replacements } = tool;
  const args = tool.editedArgs ?? tool.args;
  if (name === "apply_patch") {
    const files = typeof args.patch === "string" ? patchedFiles(args.patch) : [];
    if (tool.status !== "ok") return files;
    return (tool.changes ?? []).map(({ path, status, from, hunks }) => ({
      ...files.find(
        (file) =>
          file.path === path &&
          file.from === from &&
          file.status === status &&
          file.hunks === hunks,
      ),
      path,
      status,
      from,
    }));
  }
  if (tool.fnKind !== "path") return [];
  if (tool.status === "ok" && !replacements) return [];
  return [replacedText(tool.fn, args, replacements)];
}

function replacement(
  file: string,
  before: string,
  after: string,
  times: number,
): Partial<FileChange> {
  // The name only tells the language, so one that a patch header would quote can go.
  const name = /^[\w.-]+$/.test(file) ? file : "text";
  // A replacement can stop mid-line. Terminate both fragments together so a
  // changed line break survives without claiming either fragment ends the file.
  const complete = (!before || before.endsWith("\n")) && (!after || after.endsWith("\n"));
  const fragment = (text: string) => (!text || complete ? text : `${text}\n`);
  const patch = structuredPatch(
    `a/${name}`,
    `b/${name}`,
    fragment(before),
    fragment(after),
    undefined,
    undefined,
    // Bound the quadratic search on unrelated texts.
    { maxEditLength: 1024 },
  );
  if (!patch?.hunks.length) return {};
  const { added, removed } = countLines(patch);
  return {
    patch: formatPatch(patch, FILE_HEADERS_ONLY),
    excerpt: true,
    added: added * times,
    removed: removed * times,
  };
}

/** Use a workspace-relative path when the target belongs to the workspace. */
export function recordedPath(path: string, workspacePath?: string): string {
  const absolute = path.startsWith("/");
  const parts: string[] = [];
  for (const part of path.split("/")) {
    if (part === "..") {
      if (parts.length === 0 && !absolute) return path;
      parts.pop();
    } else if (part !== "" && part !== ".") {
      parts.push(part);
    }
  }
  const clean = `${absolute ? "/" : ""}${parts.join("/")}`;
  return workspaceFilePath(workspacePath, clean) || path;
}

function patchPath(name: string | undefined) {
  if (!name || name === "/dev/null") return undefined;
  return recordedPath(name.replace(/^[ab]\//, ""));
}

function patchedFiles(source: string): (FileChange & Pick<RecordedChange, "hunks">)[] {
  try {
    // Unified diffs may have no Git headers. Inside a hunk even --- and +++
    // can be source lines, so only a patch parser can tell the files apart.
    return parsePatch(source).map((file) => {
      const before = file.isCreate ? undefined : patchPath(file.oldFileName);
      const after = file.isDelete ? undefined : patchPath(file.newFileName);
      const path = after ?? before;
      if (!path) throw new Error("patch holds no file");
      const from = before && after && before !== after ? before : undefined;
      return {
        path,
        from,
        status: !before ? "added" : !after ? "deleted" : from ? "moved" : "modified",
        hunks: file.hunks.length,
        patch: file.hunks.length ? formatPatch(file, FILE_HEADERS_ONLY) : undefined,
        ...countLines(file),
      };
    });
  } catch {
    // The call reports what is wrong with its patch, and its arguments stay readable.
    return [];
  }
}

function countLines(file: StructuredPatch) {
  let added = 0;
  let removed = 0;
  for (const { lines } of file.hunks) {
    for (const line of lines) {
      if (line.startsWith("+")) {
        added++;
      } else if (line.startsWith("-")) {
        removed++;
      }
    }
  }
  return { added, removed };
}

/** Only show a total when some lines changed and every file could be counted. */
export function changedLines(
  changes: readonly FileChange[],
): { added: number; removed: number } | undefined {
  const total = { added: 0, removed: 0 };
  for (const { added, removed } of changes) {
    if (added === undefined || removed === undefined) return undefined;
    total.added += added;
    total.removed += removed;
  }
  return total.added || total.removed ? total : undefined;
}
