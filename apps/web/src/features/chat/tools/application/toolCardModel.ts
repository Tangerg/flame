import { type Translate } from "@/lib/i18n/index";
import { type ToolCall, type ToolCallStatus } from "@/features/agent/public/sessionView";
import {
  builtinToolName,
  changedFiles,
  changedLines,
  toolIntent,
  toolMetaItems,
  type ToolIntent,
  type ToolMetaItem,
} from "@/features/agent/public/messagePresentation";
import { type ToolViewOpenerSpec } from "@/features/chat/public/tools/types";
import { type BuiltinToolName } from "@/foundation/protocolValues.generated";

export interface ToolCardModel {
  status: ToolCallStatus;
  disclosable: boolean;
  intent: ToolIntent;
  counts?: { added: number; removed: number };
  metaItems: ToolMetaItem[];
}

// Their answer only confirms the call, which the row already says.
const CONFIRMING: ReadonlySet<BuiltinToolName> = new Set<BuiltinToolName>([
  "create_goal",
  "enter_plan_mode",
  "exit_plan_mode",
  "get_goal",
  "release_shell",
  "report_goal_outcome",
  "stop_shell",
]);

function hasDetails(tool: ToolCall): boolean {
  const name = builtinToolName(tool);
  if (tool.status === "ok" && ((name && CONFIRMING.has(name)) || tool.hits === 0)) return false;
  if (tool.args) return true;
  if (tool.status === "denied") return Boolean(tool.reason);
  // A live call can arrive before either its arguments or its output.
  return tool.status !== "running" || Boolean(tool.result);
}

export function toolCardModel(t: Translate, tool: ToolCall, workspacePath?: string): ToolCardModel {
  return {
    status: tool.status,
    disclosable: hasDetails(tool),
    intent: toolIntent(t, tool, workspacePath),
    counts: changedLines(changedFiles(tool, workspacePath)),
    metaItems: toolMetaItems(t, tool),
  };
}

export function toolCardViewOpener(
  tool: ToolCall,
  openers: readonly ToolViewOpenerSpec[],
): ToolViewOpenerSpec | undefined {
  return openers.find((opener) => opener.predicate(tool));
}
