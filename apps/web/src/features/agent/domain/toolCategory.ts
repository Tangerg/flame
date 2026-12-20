import type { ToolCall } from "@/features/agent/public/sessionView";
import type { BuiltinToolName } from "@/foundation/protocolValues.generated";

export function builtinToolName(tool: Pick<ToolCall, "source">): BuiltinToolName | undefined {
  const ref = tool.source;
  return ref?.origin === "builtin" ? ref.name : undefined;
}

export function isQuestionTool(tool: Pick<ToolCall, "source">): boolean {
  const name = builtinToolName(tool);
  return name === "ask_user" || name === "exit_plan_mode";
}
