import { formatJSONText } from "@frame/sdk/json";
import type { ToolCall } from "@/features/agent/public/sessionView";
export interface ToolInspectorBody {
  text: string;
  isJson: boolean;
}

interface ToolInspectorModel {
  args: ToolInspectorBody;
  result: ToolInspectorBody;
  emptyResult?:
    "toolInspector.noResult" | "toolInspector.readPastEnd" | "toolInspector.blankReadLine";
}

function formatToolInspectorBody(raw: string | undefined, running: boolean): ToolInspectorBody {
  if (!raw) return emptyBody();
  if (running) return { text: raw, isJson: false };
  const trimmed = raw.trim();
  if (!looksStructured(trimmed) || !isStrictJson(trimmed)) return { text: raw, isJson: false };
  return { text: formatJSONText(trimmed), isJson: true };
}

export function hasToolArguments(tool: Pick<ToolCall, "args">): boolean {
  const text = tool.args.trim();
  return text !== "" && text !== "{}";
}

export function toolInspectorModel(
  tool: Pick<ToolCall, "args" | "result" | "status" | "lines" | "readWithoutLines">,
): ToolInspectorModel {
  const args = hasToolArguments(tool)
    ? formatToolInspectorBody(tool.args, tool.status === "running")
    : emptyBody();
  const result = formatToolInspectorBody(tool.result, tool.status === "running");
  if (result.text || tool.status !== "ok") return { args, result };
  if (tool.readWithoutLines === "past-end") {
    return { args, result, emptyResult: "toolInspector.readPastEnd" };
  }
  if (!tool.readWithoutLines && tool.lines !== undefined && tool.result === "") {
    return { args, result, emptyResult: "toolInspector.blankReadLine" };
  }
  return { args, result, emptyResult: "toolInspector.noResult" };
}

function emptyBody(): ToolInspectorBody {
  return { text: "", isJson: false };
}

function looksStructured(value: string): boolean {
  return value[0] === "{" || value[0] === "[";
}

function isStrictJson(source: string): boolean {
  try {
    JSON.parse(source);
    return true;
  } catch (error) {
    if (error instanceof SyntaxError) return false;
    throw error;
  }
}
