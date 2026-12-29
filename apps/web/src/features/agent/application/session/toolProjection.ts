import type { Item, ItemBody } from "@flame/runtime-client/wire";
import { BUILTIN_TOOLS } from "@/foundation/protocolValues.generated";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { isJSONObject, prettyJSON, stringifyJSON } from "@frame/sdk/json";
import {
  commandToolResult,
  patchToolResult,
  searchToolResult,
} from "@/features/chat/public/tools/toolResult";

type ToolPresentation = Pick<ToolCall, "name" | "category" | "source"> & {
  arguments: Record<string, unknown>;
  result?: unknown;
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

function asArrayLength(v: unknown): number | undefined {
  return Array.isArray(v) ? v.length : undefined;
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
    const path = asString(a.path) || patchToolResult(tool.result)?.changes?.[0]?.path;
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
  return label(tool, tool.arguments ?? {}) ?? { text: tool.name, kind: "machine" };
}

function rawResult(result: unknown): Pick<ToolCall, "result"> | Record<string, never> {
  return result === undefined
    ? {}
    : { result: typeof result === "string" ? result : stringifyJSON(result) };
}

function shellFields(tool: ToolPresentation): Partial<ToolCall> {
  const result = commandToolResult(tool.result);
  const command = asString(tool.arguments.command) ?? tool.followed;
  return {
    ...(result?.exitCode !== undefined ? { exitCode: result.exitCode } : {}),
    ...(result?.page ? { outputPage: result.page } : {}),
    ...(command !== undefined ? { command } : {}),
    ...rawResult(result ? result.output : tool.result),
  };
}

function editFields(tool: ToolPresentation): Partial<ToolCall> {
  const changes = patchToolResult(tool.result)?.changes ?? [];
  return {
    ...(changes.length > 1 ? { files: changes.length } : {}),
    ...(changes.length > 0 ? { changes } : {}),
    ...rawResult(tool.result),
  };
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

function categoryFields(
  tool: ToolPresentation,
  result: Record<string, unknown> | undefined,
): Partial<ToolCall> {
  switch (tool.category) {
    case "shell":
      return shellFields(tool);
    case "edit":
      return editFields(tool);
    case "search":
      return {
        hits: asArrayLength(searchToolResult(tool.result)?.hits),
        ...rawResult(tool.result),
      };
    case "read":
      if (builtinToolName(tool) !== "read") break;
      return readFields(result);
    case "task":
      return rawResult(asString(result?.reply) ?? tool.result);
    // A tool of another origin has no category.
    default:
      break;
  }
  return tool.result === undefined
    ? {}
    : {
        result: typeof tool.result === "string" ? tool.result : prettyJSON(tool.result),
      };
}

/** `commandOf` names the command behind a shell that an earlier call started. */
export function projectToolCall(
  item: Item,
  body: Extract<ItemBody, { type: "tool" }>,
  commandOf: (shellId: string) => string | undefined,
): ToolCall {
  const { tool: source, title, problem } = body;
  const presentation = source.origin === "builtin" ? BUILTIN_TOOLS[source.name] : undefined;
  const result =
    body.structured !== undefined
      ? body.structured
      : body.result
          ?.filter((part) => part.kind === "text" || part.kind === "excerpt")
          .map((part) => part.text)
          .join("");
  const args = asRecord(body.editedArguments ?? body.arguments) ?? {};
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
    result,
    followed: typeof args.shell_id === "string" ? commandOf(args.shell_id) : undefined,
  };
  const { resolution } = body;
  const decision = resolution?.decision;
  const approvalDecision = decision === "allow" || decision === "deny" ? decision : undefined;
  // An item exists while approval is pending. That wait is not execution time.
  const duration =
    item.finishedAt && (!resolution || decision === "allow")
      ? Date.parse(item.finishedAt) - Date.parse(resolution?.at ?? item.createdAt)
      : undefined;
  return {
    id: item.id,
    sessionId: item.sessionId,
    historyId: item.historyId,
    runId: item.runId,
    name: source.name,
    title,
    source,
    category: tool.category,
    resultShape: presentation?.resultShape,
    ...toolLabelFields(tool),
    args: body.arguments === undefined ? "" : prettyJSON(body.arguments),
    ...(body.editedArguments !== undefined && { editedArgs: prettyJSON(body.editedArguments) }),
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
    ...categoryFields(tool, asRecord(result)),
  };
}
