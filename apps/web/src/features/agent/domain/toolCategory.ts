import type { ToolInvocation } from "@flame/runtime-client";
import type { BuiltinToolName } from "@/foundation/protocolValues.generated";

export function builtinToolName(tool: Pick<ToolInvocation, "source">): BuiltinToolName | undefined {
  const ref = tool.source?.ref;
  return ref?.type === "builtIn" ? ref.name : undefined;
}

export function isQuestionTool(tool: Pick<ToolInvocation, "source">): boolean {
  const name = builtinToolName(tool);
  return name === "ask_user" || name === "exit_plan_mode";
}
