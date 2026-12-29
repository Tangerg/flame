import type { Translate } from "@/lib/i18n/index";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { fileRangeText, fmtDuration } from "@/lib/format";
import { toolActionLabel, type ToolDetail } from "./toolLabel";
import { toolActivity } from "./activitySummary";
import { recordedPath, toolFileChanges, type FileChange } from "./fileChanges";

/** Action and optional target shown in an activity row. */
export interface ToolIntent {
  label: ToolDetail;
  detail?: ToolDetail;
}

/** Emphasis for a tool outcome in the transcript. */
export type ToolMetaTone = "muted" | "danger";

/** A labelled fact about the tool result or elapsed time. */
export interface ToolMetaItem {
  id: string;
  label: string;
  tone: ToolMetaTone;
}

/** Compare the submitted command to the one that received approval. */
export function settledApproval(tool: ToolCall): "approved" | "declined" | "edited" | undefined {
  if (!tool.approvalDecision) return undefined;
  if (tool.approvalDecision === "deny") return "declined";
  if (tool.editedArgs !== undefined) return "edited";
  if (tool.command !== undefined) {
    const original = tool.args.command;
    if (typeof original === "string" && original !== tool.command) return "edited";
  }
  return "approved";
}

/** What a finished call changed, with paths as the workspace knows them. */
export function changedFiles(tool: ToolCall, workspacePath?: string): FileChange[] {
  if (tool.status !== "ok") return [];
  return toolFileChanges(tool).map((change) => ({
    ...change,
    path: recordedPath(change.path, workspacePath),
    from: change.from && recordedPath(change.from, workspacePath),
  }));
}

export function reviewFileName(
  t: Translate,
  { path, from, status }: FileChange,
  workspacePath?: string,
) {
  return {
    path: recordedPath(path, workspacePath),
    previous: from
      ? { path: recordedPath(from, workspacePath), label: t("fileChange.renamedFrom") }
      : undefined,
    status:
      status === "added"
        ? t("fileChange.added")
        : status === "deleted"
          ? t("fileChange.deleted")
          : undefined,
  };
}

const CHANGE_LABEL = {
  added: "tool.done.addedPath",
  modified: "tool.done.changedPath",
  moved: "tool.done.movedPath",
  deleted: "tool.done.deletedPath",
} as const;

/** Use the effective target and recorded changes to describe a call. */
export function toolIntent(t: Translate, tool: ToolCall, workspacePath?: string): ToolIntent {
  const [changed, ...others] = changedFiles(tool, workspacePath);
  if (changed && others.length > 0) {
    return {
      label: { kind: "prose", value: t("tool.done.changedFiles", { count: others.length + 1 }) },
    };
  }
  if (changed) {
    return {
      label: { kind: "prose", value: t(CHANGE_LABEL[changed.status]) },
      detail: { kind: "path", value: changed.path },
    };
  }
  const tense = tool.status === "running" ? "doing" : tool.status === "ok" ? "done" : "action";
  const [requested, ...more] = toolFileChanges(tool);
  if (more.length > 0) {
    return {
      label: {
        kind: "prose",
        value: t(tense === "doing" ? "tool.doing.changeFiles" : "tool.action.changeFiles", {
          count: more.length + 1,
        }),
      },
    };
  }
  const command = text(tool.command);
  const described = command !== undefined && tool.fnKind === "prose" && tool.fn !== command.value;
  const argument: ToolDetail | undefined =
    tool.fn === tool.name
      ? undefined
      : tool.fnKind === "path"
        ? { kind: "path", value: recordedPath(tool.fn, workspacePath) }
        : { kind: tool.fnKind ?? "machine", value: tool.fn };
  const label = described
    ? { kind: "prose" as const, value: tool.fn }
    : toolActionLabel(t, tool, tense);
  const path: ToolDetail | undefined = requested && {
    kind: "path",
    value: recordedPath(requested.path, workspacePath),
  };
  const detail = command ?? (described ? undefined : (argument ?? path));
  return detail && detail.value === label.value ? { label } : { label, detail };
}

const SLOW_CALL_MILLIS = 1000;

/** Show result totals independently of whether the search finished. */
export function toolMetaItems(t: Translate, tool: ToolCall): ToolMetaItem[] {
  const items: ToolMetaItem[] = [];
  if (tool.exitCode != null && tool.exitCode !== 0) {
    items.push(
      // A command that a signal ended has no code of its own.
      tool.exitCode < 0
        ? { id: "exit", label: t("tool.meta.stopped"), tone: "muted" }
        : { id: "exit", label: t("tool.meta.exit", { code: tool.exitCode }), tone: "danger" },
    );
  }
  if (tool.search) {
    const { complete, total } = tool.search;
    if (total > 0 || complete) {
      items.push({
        id: "hits",
        label:
          total === 0
            ? t("tool.meta.noMatches")
            : builtinToolName(tool) === "glob"
              ? t("tool.meta.files", { count: total })
              : t("tool.meta.matches", { count: total }),
        tone: "muted",
      });
    }
    if (!complete) {
      items.push({ id: "coverage", label: t("tool.meta.partialSearch"), tone: "muted" });
    }
  }
  if (tool.readWithoutLines) {
    items.push({ id: "lines", label: t("tool.meta.noLinesRead"), tone: "muted" });
  } else if (tool.range != null) {
    items.push({
      id: "range",
      label: fileRangeText(t, {
        startLine: tool.range.start,
        endLine: tool.range.end,
        totalLines: tool.lines ?? undefined,
      }),
      tone: "muted",
    });
  }
  const activity = toolActivity(tool);
  const waitedFor = activity === "run" || activity === "delegate" || activity === "call";
  if (waitedFor && tool.durationMillis != null && tool.durationMillis >= SLOW_CALL_MILLIS) {
    items.push({ id: "duration", label: fmtDuration(t, tool.durationMillis), tone: "muted" });
  }
  return items;
}

/** Keep a group visible while its outcome needs attention. */
export function toolGroupNeedsAttention(tools: readonly ToolCall[]): boolean {
  return tools.some(
    ({ status }) => status === "running" || status === "err" || status === "unknown",
  );
}

function text(value: string | undefined): ToolDetail | undefined {
  return value === undefined || value === "" ? undefined : { kind: "machine", value };
}
