import { type Translate } from "@/lib/i18n/index";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import { requestedFileChanges } from "@/features/agent/presentation/fileChanges";
import { type BuiltinToolName } from "@/foundation/protocolValues.generated";
import { basename } from "@/lib/path";

/** What a call does, the most telling first: a summary names them in this order. */
const ACTIVITIES = [
  "edit",
  "run",
  "stop",
  "delegate",
  "propose",
  "call",
  "read",
  "search",
  "skill",
  "plan",
  "goal",
  "ask",
  "output",
  "lookUp",
] as const;

export type Activity = (typeof ACTIVITIES)[number];

const BUILTIN_ACTIVITY: Record<BuiltinToolName, Activity> = {
  apply_patch: "edit",
  ask_user: "ask",
  create_goal: "goal",
  delegate_task: "delegate",
  edit: "edit",
  enter_plan_mode: "plan",
  exit_plan_mode: "plan",
  get_goal: "lookUp",
  glob: "search",
  grep: "search",
  list_skills: "lookUp",
  load_skill: "skill",
  propose_skill: "propose",
  read: "read",
  read_shell_output: "output",
  read_skill_resource: "skill",
  read_tool_result: "lookUp",
  release_shell: "output",
  report_goal_outcome: "goal",
  run_script: "run",
  search_tools: "lookUp",
  set_plan: "plan",
  shell: "run",
  stop_shell: "stop",
};

export function toolActivity(tool: Pick<ToolCall, "source">): Activity {
  const name = builtinToolName(tool);
  return name === undefined ? "call" : BUILTIN_ACTIVITY[name];
}

const LOOKING_UP = new Set<Activity>(["read", "search", "skill", "output", "lookUp"]);

/** A call that only looks something up. Such steps in a row read as one. */
export function isLookupTool(tool: Pick<ToolCall, "source">): boolean {
  return LOOKING_UP.has(toolActivity(tool));
}

// Steps the agent takes for itself. A summary leaves them out beside anything else.
const HOUSEKEEPING = new Set<Activity>(["output", "lookUp"]);

const OUTCOMES = [
  "running",
  "unknown",
  "ok",
  "err",
  "canceled",
  "denied",
] as const satisfies ToolCall["status"][];

/** What came of several calls. One that worked speaks for all whose result is known. */
export function activityStatus(tools: readonly ToolCall[]): ToolCall["status"] {
  return OUTCOMES.find((status) => tools.some((tool) => tool.status === status)) ?? "ok";
}

/** How many subagents came to nothing among several steps that otherwise went on. */
export function failedDelegations(tools: readonly ToolCall[]): number {
  if (activityStatus(tools) === "err") return 0;
  return tools.filter((tool) => tool.status === "err" && toolActivity(tool) === "delegate").length;
}

// These took place even when they failed or were stopped.
const ATTEMPTS = new Set<Activity>(["run", "delegate", "call"]);

function tookEffect(tool: ToolCall): boolean {
  if (tool.status === "err" || tool.status === "canceled") return ATTEMPTS.has(toolActivity(tool));
  return tool.status !== "denied";
}

function groupByActivity(tools: readonly ToolCall[]): [Activity, ToolCall[]][] {
  const effective = tools.filter(tookEffect);
  const groups = new Map<Activity, ToolCall[]>();
  for (const tool of effective.length > 0 ? effective : tools) {
    const activity = toolActivity(tool);
    const group = groups.get(activity);
    if (group) group.push(tool);
    else groups.set(activity, [tool]);
  }
  const ordered = ACTIVITIES.flatMap((activity) => {
    const group = groups.get(activity);
    return group ? [[activity, group] satisfies [Activity, ToolCall[]]] : [];
  });
  const telling = ordered.filter(([activity]) => !HOUSEKEEPING.has(activity));
  return telling.length > 0 ? telling : ordered;
}

export function leadingActivity(tools: readonly ToolCall[]): Activity | undefined {
  return groupByActivity(tools)[0]?.[0];
}

/** One line for several steps, such as "Edited stats.js, ran a command, read 2 files". */
export function summarizeActivity(t: Translate, tools: readonly ToolCall[]): string {
  let file: string | undefined;
  const parts = groupByActivity(tools).map(([activity, calls]) => {
    switch (activity) {
      case "edit": {
        const paths = new Set(calls.flatMap(changedPaths));
        if (paths.size !== 1) return t("tool.group.edit", { count: paths.size || calls.length });
        [file] = [...paths].map((path) => basename(path));
        return t("tool.group.editFile", { name: file! });
      }
      case "read":
        return t("tool.group.read", { count: new Set(calls.map(({ fn }) => fn)).size });
      case "skill": {
        // A file of a skill is named after it.
        const names = new Set(calls.map(({ fn }) => fn.split("/", 1)[0]));
        return t("tool.group.skill", { count: names.size });
      }
      case "run":
      case "delegate":
      case "propose":
      case "call":
        return t(`tool.group.${activity}`, { count: calls.length });
      default:
        return t(`tool.group.${activity}`);
    }
  });
  const summary = parts.join(t("tool.group.separator"));
  // A file keeps its own case where a language names it first.
  return file && summary.startsWith(file)
    ? summary
    : summary.charAt(0).toLocaleUpperCase() + summary.slice(1);
}

function changedPaths(tool: ToolCall): string[] {
  return requestedFileChanges(tool).map(({ path }) => path);
}
