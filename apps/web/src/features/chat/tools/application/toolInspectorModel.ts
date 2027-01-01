import { prettyJSON } from "@frame/sdk/json";
import type { ToolCall } from "@/features/agent/public/sessionView";

/** Text ready to display, with highlighting only for declared JSON. */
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

/** An empty argument list has no content to inspect or copy. */
export function hasToolArguments(tool: Pick<ToolCall, "args">): boolean {
  return Object.keys(tool.args).length > 0;
}

/** Preserve literal output when rendering a settled receipt. */
export function toolInspectorModel(
  tool: Pick<ToolCall, "args" | "result" | "status" | "lines" | "readWithoutLines" | "attachments">,
): ToolInspectorModel {
  const args = hasToolArguments(tool) ? { text: prettyJSON(tool.args), isJson: true } : emptyBody();
  const result = resultBody(tool.result);
  if (result.text || tool.attachments || tool.status !== "ok") return { args, result };
  if (tool.readWithoutLines === "past-end") {
    return { args, result, emptyResult: "toolInspector.readPastEnd" };
  }
  if (!tool.readWithoutLines && tool.lines !== undefined && tool.result === "") {
    return { args, result, emptyResult: "toolInspector.blankReadLine" };
  }
  return { args, result, emptyResult: "toolInspector.noResult" };
}

function resultBody(result: ToolCall["result"]): ToolInspectorBody {
  if (result === undefined) return emptyBody();
  return typeof result === "string"
    ? { text: result, isJson: false }
    : { text: prettyJSON(result), isJson: true };
}

function emptyBody(): ToolInspectorBody {
  return { text: "", isJson: false };
}
