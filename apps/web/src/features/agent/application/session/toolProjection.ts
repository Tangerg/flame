import { decodeToolResult } from "@flame/runtime-client";
import type { Item, ItemBody } from "@flame/runtime-client/wire";
import { BUILTIN_TOOLS } from "@/foundation/protocolValues.generated";
import type { MediaPart } from "@/features/agent/public/contentBlock";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { isJSONObject } from "@frame/sdk/json";
import { mediaPart, type RecordedMedia } from "./recordedMedia";

type ToolPresentation = Pick<ToolCall, "name" | "category" | "source" | "changes"> & {
  arguments: Record<string, unknown>;
  /** The command that a call follows up on. */
  followed?: string;
};

function asRecord(v: unknown): Record<string, unknown> | undefined {
  return isJSONObject(v) ? v : undefined;
}

function asString(v: unknown): string | undefined {
  return typeof v === "string" ? v : undefined;
}

function asNumber(v: unknown): number | undefined {
  return typeof v === "number" && Number.isFinite(v) ? v : undefined;
}

function firstLine(v: unknown): string | undefined {
  const s = asString(v)?.trim();
  return s ? s.split("\n", 1)[0] : undefined;
}

function nameLabel(tool: ToolPresentation): LabelSource | undefined {
  const a = tool.arguments;
  const machine = (text: string | undefined) =>
    text === undefined ? undefined : { text, kind: "machine" as const };
  switch (builtinToolName(tool)) {
    case "ask_user": {
      const first = Array.isArray(a.questions) ? asRecord(a.questions[0]) : undefined;
      const question = firstLine(first?.question);
      return question === undefined ? undefined : { text: question, kind: "prose" };
    }
    case "create_goal": {
      const objective = firstLine(a.objective);
      return objective === undefined ? undefined : { text: objective, kind: "prose" };
    }
    case "read_shell_output":
    case "stop_shell":
    case "release_shell":
      return { text: tool.followed ?? tool.name, kind: "machine" };
    case "load_skill":
    case "propose_skill":
      return machine(asString(a.name));
    case "read_skill_resource": {
      const name = asString(a.name);
      const path = asString(a.path);
      return machine(name && path ? `${name}/${path}` : (name ?? path));
    }
    case "search_tools":
      return machine(
        Array.isArray(a.names) && a.names.every((name) => typeof name === "string")
          ? a.names.join(", ")
          : asString(a.query),
      );
    default:
      return undefined;
  }
}

function toolLabelFields(tool: ToolPresentation): Pick<ToolCall, "fn" | "fnKind"> {
  const { text, kind } = labelSource(tool);
  return kind === "machine" ? { fn: text } : { fn: text, fnKind: kind };
}

// The source decides the voice: task summaries and questions are prose, not data.
type LabelSource = { text: string; kind: "path" | "prose" | "machine" };

function oneLine(text: string): string {
  if (!text.includes("\n")) return text;
  const first = text.split("\n").find((line) => line.trim() !== "");
  return first?.trim() ?? text.replace(/\s+/g, " ").trim();
}

function labelSource(tool: ToolPresentation): LabelSource {
  const source = rawLabelSource(tool);
  return { ...source, text: oneLine(source.text) };
}

type ToolArguments = Record<string, unknown>;

// How each tool category names a call when its declaration gives no label.
const CATEGORY_LABELS: Partial<
  Record<
    NonNullable<ToolPresentation["category"]>,
    (tool: ToolPresentation, a: ToolArguments) => LabelSource | undefined
  >
> = {
  shell: (tool, a) => {
    const description = asString(a.description);
    return description
      ? { text: description, kind: "prose" }
      : { text: asString(a.command) || tool.name || "command", kind: "machine" };
  },
  edit: (tool, a) => {
    const path = asString(a.path) || tool.changes?.[0]?.path;
    return path ? { text: path, kind: "path" } : undefined;
  },
  search: (_, a) => ({
    text: asString(a.query) || asString(a.pattern) || "search",
    kind: "machine",
  }),
  read: (_, a) => {
    const path = asString(a.path);
    return path === undefined ? undefined : { text: path, kind: "path" };
  },
  task: (_, a) => {
    const summary = asString(a.summary) || firstLine(a.instructions);
    return summary ? { text: summary, kind: "prose" } : undefined;
  },
};

function rawLabelSource(tool: ToolPresentation): LabelSource {
  const byName = nameLabel(tool);
  if (byName) return byName;
  const label = tool.category && CATEGORY_LABELS[tool.category];
  if (!label) return { text: tool.name || "tool", kind: "machine" };
  return label(tool, tool.arguments) ?? { text: tool.name, kind: "machine" };
}

function readFields(result: Record<string, unknown> | undefined): Partial<ToolCall> {
  const content = asString(result?.content);
  const lines = asNumber(result?.total_lines);
  const start = asNumber(result?.start_line);
  const end = asNumber(result?.end_line);
  const fields = {
    ...(content !== undefined ? { result: content } : {}),
    ...(lines !== undefined ? { lines } : {}),
  };
  if (start === undefined || end === undefined) return fields;
  if (end < start) {
    // Runtime bounds an empty window with an inclusive end before its start.
    if (content !== "") return fields;
    const readWithoutLines = lines !== undefined && start > lines ? "past-end" : "empty-window";
    return { ...fields, readWithoutLines };
  }
  const partial = start > 1 || (lines !== undefined && end < lines);
  return partial ? { ...fields, range: { start, end } } : fields;
}

function resultFields(
  body: Extract<ItemBody, { type: "tool" }>,
  shape: ToolCall["resultShape"],
  media: RecordedMedia,
): Partial<ToolCall> {
  const result = body.structured;
  if (result === undefined) {
    const texts: string[] = [];
    const attachments: MediaPart[] = [];
    for (const block of body.result ?? []) {
      if (block.kind === "text" || block.kind === "excerpt") {
        texts.push(block.text);
      } else if (block.kind === "image" || block.kind === "attachment") {
        attachments.push(mediaPart(media, block));
      }
    }
    return {
      ...(texts.length ? { result: texts.join("\n") } : {}),
      ...(attachments.length ? { attachments } : {}),
    };
  }
  switch (shape) {
    case "command": {
      const { output, exitCode, page } = decodeToolResult("CommandResult", result);
      return { result: output, exitCode, outputPage: page };
    }
    case "patch": {
      const patch = decodeToolResult("PatchResult", result);
      return { result: patch, changes: patch.changes };
    }
    case "search": {
      const search = decodeToolResult("SearchResult", result);
      return { result: search, search };
    }
  }
  if (body.tool.origin === "builtin") {
    const record = asRecord(result);
    switch (body.tool.name) {
      case "read":
        return readFields(record);
      case "edit":
        return { result, replacements: asNumber(record?.replacements) };
      case "delegate_task":
        return { result: asString(record?.reply) ?? result };
    }
  }
  return { result };
}

/** `commandOf` names the command behind a shell that an earlier call started. */
export function projectToolCall(
  item: Item,
  body: Extract<ItemBody, { type: "tool" }>,
  media: RecordedMedia,
  commandOf: (shellId: string) => string | undefined,
): ToolCall {
  const { tool: source, title, problem } = body;
  const presentation = source.origin === "builtin" ? BUILTIN_TOOLS[source.name] : undefined;
  const fields = resultFields(body, presentation?.resultShape, media);
  const submitted = asRecord(body.arguments) ?? {};
  const editedArgs = asRecord(body.editedArguments);
  const args = editedArgs ?? submitted;
  // The transcript retains the submitted arguments. Its description can refer
  // to a different command after the owner edits the approval.
  const tool: ToolPresentation = {
    name: source.name,
    source,
    category: presentation?.category,
    arguments:
      source.origin !== "builtin"
        ? args
        : source.name === "shell"
          ? {
              command: body.target,
              description: body.target === args.command ? args.description : undefined,
            }
          : source.name === "read" || source.name === "edit"
            ? { ...args, path: body.target }
            : args,
    changes: fields.changes,
    followed: typeof args.shell_id === "string" ? commandOf(args.shell_id) : undefined,
  };
  const { resolution } = body;
  const decision = resolution?.decision;
  const approvalDecision = decision === "allow" || decision === "deny" ? decision : undefined;
  // An item exists while approval is pending. That wait is not execution time.
  const startedAt =
    !resolution || decision === "allow" ? Date.parse(resolution?.at ?? item.createdAt) : undefined;
  const duration =
    item.finishedAt && startedAt !== undefined
      ? Date.parse(item.finishedAt) - startedAt
      : undefined;
  return {
    id: item.id,
    sessionId: item.sessionId,
    historyId: item.historyId,
    runId: item.runId,
    name: source.name,
    title,
    startedAt,
    source,
    category: tool.category,
    resultShape: presentation?.resultShape,
    ...toolLabelFields(tool),
    args: submitted,
    editedArgs,
    command:
      tool.category === "shell" ? (asString(tool.arguments.command) ?? tool.followed) : undefined,
    status:
      approvalDecision === "deny"
        ? "denied"
        : item.state === "open"
          ? "running"
          : item.state === "canceled"
            ? "canceled"
            : problem?.code === "outcome_unknown"
              ? "unknown"
              : item.state === "settled" && !problem
                ? "ok"
                : "err",
    reason: approvalDecision === "deny" ? resolution?.reason : problem?.message,
    approvalDecision,
    durationMillis: duration !== undefined && duration >= 0 ? duration : undefined,
    ...fields,
  };
}
