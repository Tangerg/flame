import type { ToolInvocation } from "@flame/runtime-client";
import { builtinToolName } from "@/features/agent/domain/toolCategory";
import type { BuiltinToolName } from "@/foundation/protocolValues.generated";
import type { Translate } from "@/lib/i18n/index";

export type ToolDetail = { kind: "path" | "machine" | "prose"; value: string };

type ToolLabel = Pick<ToolInvocation, "name" | "title" | "source">;
type ToolVerb<Name extends string> = Name extends `${infer Head}_${infer Initial}${infer Tail}`
  ? `${Head}${Uppercase<Initial>}${ToolVerb<Tail>}`
  : Name;

type Tense = "action" | "doing" | "done";

function builtinLabel(t: Translate, name: BuiltinToolName, tense: Tense): string {
  const verb = name.replace(/_([a-z])/g, (_, initial: string) =>
    initial.toUpperCase(),
  ) as ToolVerb<BuiltinToolName>;
  return t(`tool.${tense}.${verb}`);
}

export function toolActionLabel(t: Translate, tool: ToolLabel, tense: Tense): ToolDetail {
  const name = builtinToolName(tool);
  if (name !== undefined) return { kind: "prose", value: builtinLabel(t, name, tense) };
  return tool.title
    ? { kind: "prose", value: tool.title }
    : { kind: "machine", value: tool.name };
}

export function approvalHeadline(t: Translate, tool: ToolLabel): string {
  const name = builtinToolName(tool);
  if (name !== undefined) return builtinLabel(t, name, "action");
  return tool.title
    ? `${tool.title} · ${tool.name}`
    : t("approval.what.generic", { tool: tool.name });
}
