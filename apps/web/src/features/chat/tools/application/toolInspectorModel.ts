import { prettyJSON } from "@frame/sdk/json";
import type { ToolCall } from "@/features/agent/public/sessionView";
import type { LiveText } from "@/lib/liveText";

/** Text ready to display, with highlighting only for declared JSON. */
export interface ToolInspectorBody {
  text: string | LiveText;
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

/** Preserve literal output when rendering a live preview or a settled receipt. */
export function toolInspectorModel(
  tool: Pick<ToolCall, "args" | "output" | "result" | "status" | "lines" | "readWithoutLines">,
): ToolInspectorModel {
  const args = hasToolArguments(tool) ? { text: prettyJSON(tool.args), isJson: true } : emptyBody();
  const result = resultBody(tool);
  if (result.text || tool.status !== "ok") return { args, result };
  if (tool.readWithoutLines === "past-end") {
    return { args, result, emptyResult: "toolInspector.readPastEnd" };
  }
  if (!tool.readWithoutLines && tool.lines !== undefined && tool.result === "") {
    return { args, result, emptyResult: "toolInspector.blankReadLine" };
  }
  return { args, result, emptyResult: "toolInspector.noResult" };
}

function resultBody({ output, result }: Pick<ToolCall, "output" | "result">): ToolInspectorBody {
  if (output) return { text: output, isJson: false };
  if (result === undefined) return emptyBody();
  return typeof result === "string"
    ? { text: result, isJson: false }
    : { text: prettyJSON(result), isJson: true };
}

function emptyBody(): ToolInspectorBody {
  return { text: "", isJson: false };
}
