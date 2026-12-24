import { splitGitFilePatches } from "@flame/component-sdk/git-patch";
import { processFile } from "@pierre/diffs";
import { isJSONObject, parseJSON } from "@frame/sdk/json";
import { createTwoFilesPatch } from "diff";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { editReplacements } from "@/features/chat/public/tools/toolResult";
import { basename } from "@/lib/path";

type RecordedChange = NonNullable<ToolCall["changes"]>[number];

export interface FileChange extends Pick<RecordedChange, "path" | "status" | "from"> {
  added?: number;
  removed?: number;
  /** A Git patch of this file alone. */
  patch?: string;
  /** The patch holds only the replaced text, so its line numbers are not the file's. */
  excerpt?: true;
}

const requested = new WeakMap<ToolCall, readonly FileChange[]>();

/** What a call asks to change, whatever comes of it. */
export function requestedFileChanges(tool: ToolCall): readonly FileChange[] {
  const known = requested.get(tool);
  if (known) return known;
  const changes = readRequest(tool);
  requested.set(tool, changes);
  return changes;
}

/** What a finished call changed, as its result confirms. */
export function recordedFileChanges(tool: ToolCall): readonly FileChange[] {
  if (tool.status !== "ok") return [];
  const changes = requestedFileChanges(tool);
  if (builtinToolName(tool) === "edit") return editReplacements(tool.result) ? changes : [];
  return (tool.changes ?? []).map(({ path, status, from }) => ({
    ...changes.find((change) => change.path === path),
    path,
    status,
    from,
  }));
}

function readRequest(tool: ToolCall): readonly FileChange[] {
  const name = builtinToolName(tool);
  if (name !== "edit" && name !== "apply_patch") return [];
  const args = toolArguments(tool);
  if (name === "apply_patch")
    return typeof args?.patch === "string" ? patchedFiles(args.patch) : [];
  if (tool.fnKind !== "path") return [];
  const change: FileChange = { path: tool.fn, status: "modified" };
  const { old_string: before, new_string: after } = args ?? {};
  if (typeof before !== "string" || typeof after !== "string") return [change];
  const times = editReplacements(tool.result) ?? 1;
  return [{ ...change, ...replacement(basename(tool.fn), before, after, times) }];
}

function replacement(
  file: string,
  before: string,
  after: string,
  times: number,
): Partial<FileChange> {
  // The name only tells the language, so one that a patch header would quote can go.
  const name = /^[\w.-]+$/.test(file) ? file : "text";
  const patch = createTwoFilesPatch(
    `a/${name}`,
    `b/${name}`,
    withLineEnd(before),
    withLineEnd(after),
    undefined,
    undefined,
    // Bound the quadratic search on unrelated texts.
    { maxEditLength: 1024 },
  );
  if (!patch) return {};
  const { added, removed } = countLines(patch);
  return { patch, excerpt: true, added: added * times, removed: removed * times };
}

const withLineEnd = (text: string) => (text === "" || text.endsWith("\n") ? text : `${text}\n`);

function patchedFiles(source: string): FileChange[] {
  try {
    return splitGitFilePatches(source).map((patch) => {
      const { name, prevName, type, ...lines } = countLines(patch);
      return {
        path: name,
        from: prevName,
        status:
          type === "new"
            ? "added"
            : type === "deleted"
              ? "deleted"
              : prevName === undefined
                ? "modified"
                : "moved",
        patch,
        ...lines,
      };
    });
  } catch {
    // The call reports what is wrong with its patch, and its arguments stay readable.
    return [];
  }
}

function countLines(patch: string) {
  const file = processFile(patch, {
    isGitDiff: true,
    throwOnError: true,
    disableLineMatching: true,
  });
  if (!file) throw new Error("patch holds no file");
  let added = 0;
  let removed = 0;
  for (const hunk of file.hunks) {
    added += hunk.additionLines;
    removed += hunk.deletionLines;
  }
  return { name: file.name, prevName: file.prevName, type: file.type, added, removed };
}

export function toolArguments(tool: Pick<ToolCall, "args">): Record<string, unknown> | null {
  try {
    const parsed: unknown = parseJSON(tool.args || "{}");
    return isJSONObject(parsed) ? parsed : null;
  } catch {
    return null;
  }
}

/** The lines several changes add and remove, unless one of them could not be read. */
export function changedLines(
  changes: readonly FileChange[],
): { added: number; removed: number } | undefined {
  if (changes.length === 0) return undefined;
  const total = { added: 0, removed: 0 };
  for (const { added, removed } of changes) {
    if (added === undefined || removed === undefined) return undefined;
    total.added += added;
    total.removed += removed;
  }
  return total;
}
