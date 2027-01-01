import type { ToolID } from "@flame/runtime-client/wire";
import type { BuiltinToolName } from "@/foundation/protocolValues.generated";

interface SourcedTool {
  readonly source?: Readonly<ToolID>;
}

export function builtinToolName({ source }: SourcedTool): BuiltinToolName | undefined {
  return source?.origin === "builtin" ? source.name : undefined;
}

export function isQuestionTool(tool: SourcedTool): boolean {
  const name = builtinToolName(tool);
  return name === "ask_user" || name === "exit_plan_mode";
}
