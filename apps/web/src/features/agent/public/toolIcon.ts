import { type IconName } from "@/ui/icons/index";
import { fileIconName } from "@/ui/icons/fileIcon";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { type BuiltinToolName } from "@/foundation/protocolValues.generated";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { leadingActivity, type Activity } from "@/features/agent/presentation/activitySummary";

const ICONS: Record<BuiltinToolName, IconName> = {
  apply_patch: "file-edit",
  ask_user: "question",
  create_goal: "target",
  delegate_task: "bot",
  edit: "file-edit",
  enter_plan_mode: "list-checks",
  exit_plan_mode: "list-checks",
  get_goal: "target",
  glob: "folder-search",
  grep: "text-search",
  list_skills: "book-open",
  load_skill: "book-open",
  propose_skill: "book-open",
  read: "file-text",
  read_shell_output: "file-terminal",
  read_skill_resource: "book-open",
  read_tool_result: "file-output",
  release_shell: "file-terminal",
  report_goal_outcome: "target",
  run_script: "file-code",
  search_tools: "tool-search",
  set_plan: "list-checks",
  shell: "terminal",
  stop_shell: "stop",
};

const ACTIVITY_ICONS: Record<Activity, IconName> = {
  edit: "file-edit",
  run: "terminal",
  stop: "stop",
  delegate: "bot",
  propose: "book-open",
  call: "tool",
  read: "file-text",
  search: "search",
  skill: "book-open",
  plan: "list-checks",
  goal: "target",
  ask: "question",
  output: "file-terminal",
  lookUp: "search",
};

export function toolIconFor(tool: Pick<ToolCall, "source">, path?: string): IconName {
  const name = builtinToolName(tool);
  if (name === "read" && path) return fileIconName(path);
  return name === undefined ? "tool" : ICONS[name];
}

export function toolCallIconFor(tool: ToolCall): IconName {
  return toolIconFor(tool, tool.fnKind === "path" ? tool.fn : undefined);
}

/** Stands for what the line beside it names first. */
export function toolGroupIconFor(tools: readonly ToolCall[]): IconName {
  return ACTIVITY_ICONS[leadingActivity(tools) ?? "call"];
}
