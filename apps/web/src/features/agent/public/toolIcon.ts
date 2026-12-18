import { type IconName } from "@/ui/icons/index";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { type BuiltinToolName } from "@/foundation/protocolValues.generated";
import { builtinToolName } from "@/features/agent/domain/toolCategory";

const ICONS: Record<BuiltinToolName, IconName> = {
  apply_patch: "file-diff",
  ask_user: "question",
  create_goal: "target",
  delegate_task: "users",
  edit: "file-edit",
  enter_plan_mode: "workflow",
  exit_plan_mode: "flag",
  get_goal: "clipboard-list",
  glob: "folder-search",
  grep: "text-search",
  list_skills: "library",
  load_skill: "book-open",
  propose_skill: "file-edit",
  read: "file-text",
  read_shell_output: "file-terminal",
  read_skill_resource: "file",
  read_tool_result: "file-output",
  release_shell: "terminal-off",
  report_goal_outcome: "clipboard-check",
  run_script: "file-code",
  search_tools: "tool-search",
  set_plan: "list-checks",
  shell: "terminal",
  stop_shell: "stop",
};

export function toolIconFor(tool: Pick<ToolCall, "source">): IconName {
  const name = builtinToolName(tool);
  return name === undefined ? "tool" : ICONS[name];
}

export function toolCallIconFor(tool: ToolCall): IconName {
  if (tool.status === "err") return "x";
  if (tool.status === "denied") return "circle-minus";
  return toolIconFor(tool);
}

export function toolGroupIconFor(tools: readonly ToolCall[]): IconName {
  const first = tools[0];
  if (!first) return "activity";
  const icon = toolIconFor(first);
  return tools.every((tool) => toolIconFor(tool) === icon) ? icon : "activity";
}
