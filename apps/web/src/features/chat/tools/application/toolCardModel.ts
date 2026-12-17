import { type Translate } from "@/lib/i18n/index";
import { type ToolCall, type ToolCallStatus } from "@/features/agent/public/sessionView";
import {
  toolIntent,
  toolMetaItems,
  type ToolDetail,
  type ToolIntent,
  type ToolMetaItem,
} from "@/features/agent/public/messagePresentation";
import { type ToolActionSpec, type ToolViewOpenerSpec } from "@/features/chat/public/tools/types";
export interface ToolCardModel {
  status: ToolCallStatus;
  disclosable: boolean;
  intent: ToolIntent;
  detail?: ToolDetail;
  error?: string;
  metaItems: ToolMetaItem[];
}

function namesOneOfMany(detail: ToolDetail | undefined, tool: ToolCall): boolean {
  return detail?.kind === "path" && (tool.files ?? 1) > 1;
}

function hasDetails(tool: ToolCall): boolean {
  if (tool.args) return true;
  if (tool.status === "denied") return Boolean(tool.error);
  // A live call can arrive before either its arguments or its output.
  return tool.status !== "running" || Boolean(tool.result);
}

export function toolCardModel(t: Translate, tool: ToolCall): ToolCardModel {
  const intent = toolIntent(t, tool);
  const metaItems = toolMetaItems(t, tool);
  return {
    status: tool.status,
    disclosable: hasDetails(tool),
    intent,
    detail: namesOneOfMany(intent.detail, tool) ? undefined : intent.detail,
    ...(tool.status === "err" && tool.error ? { error: tool.error } : {}),
    metaItems,
  };
}

export function headlineToolMetaItem(items: readonly ToolMetaItem[]): ToolMetaItem | undefined {
  return (
    items.find((item) => item.tone === "danger") ??
    items.find((item) => item.id === "range") ??
    items[items.length - 1]
  );
}

export function toolCardActions(
  tool: ToolCall,
  actions: readonly ToolActionSpec[],
): ToolActionSpec[] {
  return actions.filter((action) => !action.predicate || action.predicate(tool));
}

export function toolCardViewOpener(
  tool: ToolCall,
  openers: readonly ToolViewOpenerSpec[],
): ToolViewOpenerSpec | undefined {
  return openers.find((opener) => opener.predicate(tool));
}
