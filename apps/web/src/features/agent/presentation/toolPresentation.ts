import { type Translate } from "@/lib/i18n/index";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { fileRangeText, fmtDuration } from "@/lib/format";
import { toolActionLabel, type ToolDetail } from "@/features/agent/presentation/toolLabel";
import { toolActivity } from "@/features/agent/presentation/activitySummary";
import {
  recordedFileChanges,
  requestedFileChanges,
  toolArguments,
  type FileChange,
} from "@/features/agent/presentation/fileChanges";

export interface ToolIntent {
  label: ToolDetail;
  detail?: ToolDetail;
}

export type ToolMetaTone = "muted" | "danger";

export interface ToolMetaItem {
  id: string;
  label: string;
  tone: ToolMetaTone;
}

/** How the owner answered a call that asked first. An answer that changed nothing goes without saying. */
export function settledApproval(
  t: Translate,
  tool: ToolCall,
): { label: string; asProposed?: true } | undefined {
  if (!tool.approvalDecision) return undefined;
  if (tool.approvalDecision === "deny") return { label: t("approval.settled.declined") };
  if (tool.command !== undefined) {
    const original = toolArguments(tool)?.command;
    if (typeof original === "string" && original !== tool.command)
      return { label: t("approval.settled.edited") };
  }
  return { label: t("approval.settled.approved"), asProposed: true };
}

/** What a finished call changed, with paths as the workspace knows them. */
export function changedFiles(tool: ToolCall, workspacePath?: string): FileChange[] {
  return recordedFileChanges(tool).map((change) => ({
    ...change,
    path: recordedPath(change.path, workspacePath),
  }));
}

function recordedPath(path: string, workspacePath?: string): string {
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
  const prefix = workspacePath && workspacePath.replace(/\/*$/, "/");
  return (prefix && clean.startsWith(prefix) ? clean.slice(prefix.length) : clean) || path;
}

const CHANGE_LABEL = {
  added: "tool.done.addedPath",
  modified: "tool.done.changedPath",
  moved: "tool.done.movedPath",
  deleted: "tool.done.deletedPath",
} as const;

export function toolIntent(t: Translate, tool: ToolCall, workspacePath?: string): ToolIntent {
  const [changed, ...others] = changedFiles(tool, workspacePath);
  if (changed && others.length > 0)
    return {
      label: { kind: "prose", value: t("tool.done.changedFiles", { count: others.length + 1 }) },
    };
  if (changed)
    return {
      label: { kind: "prose", value: t(CHANGE_LABEL[changed.status]) },
      detail: { kind: "path", value: changed.path },
    };
  const tense = tool.status === "running" ? "doing" : tool.status === "ok" ? "done" : "action";
  const [requested, ...more] = requestedFileChanges(tool);
  if (more.length > 0)
    return {
      label: {
        kind: "prose",
        value: t(tense === "doing" ? "tool.doing.changeFiles" : "tool.action.changeFiles", {
          count: more.length + 1,
        }),
      },
    };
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

export function toolMetaItems(t: Translate, tool: ToolCall): ToolMetaItem[] {
  const items: ToolMetaItem[] = [];
  if (tool.exitCode != null && tool.exitCode !== 0)
    items.push(
      // A command that a signal ended has no code of its own.
      tool.exitCode < 0
        ? { id: "exit", label: t("tool.meta.stopped"), tone: "muted" }
        : { id: "exit", label: t("tool.meta.exit", { code: tool.exitCode }), tone: "danger" },
    );
  if (tool.hits != null)
    items.push({
      id: "hits",
      label:
        tool.hits === 0
          ? t("tool.meta.noMatches")
          : builtinToolName(tool) === "glob"
            ? t("tool.meta.files", { count: tool.hits })
            : t("tool.meta.matches", { count: tool.hits }),
      tone: "muted",
    });
  if (tool.readWithoutLines)
    items.push({ id: "lines", label: t("tool.meta.noLinesRead"), tone: "muted" });
  else if (tool.range != null)
    items.push({
      id: "range",
      label: fileRangeText(t, {
        startLine: tool.range.start,
        endLine: tool.range.end,
        totalLines: tool.lines ?? undefined,
      }),
      tone: "muted",
    });
  const activity = toolActivity(tool);
  const waitedFor = activity === "run" || activity === "delegate" || activity === "call";
  if (waitedFor && tool.durationMillis != null && tool.durationMillis >= SLOW_CALL_MILLIS)
    items.push({ id: "duration", label: fmtDuration(t, tool.durationMillis), tone: "muted" });
  return items;
}

export function toolGroupNeedsAttention(tools: readonly ToolCall[]): boolean {
  return tools.some(
    ({ status }) => status === "running" || status === "err" || status === "unknown",
  );
}

function text(value: string | undefined): ToolDetail | undefined {
  return value === undefined || value === "" ? undefined : { kind: "machine", value };
}
