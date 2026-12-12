import { type Translate } from "@/lib/i18n/index";
import type { AgentToolInvocation } from "@/features/agent/public/events";
export function approvalHeadline(
  t: Translate,
  tool: Pick<AgentToolInvocation, "name" | "title" | "category">,
): string {
  switch (tool.category) {
    case "shell":
      return t("approval.what.command");
    case "edit":
      return t("approval.what.fileEdit");
    case "search":
      return t("approval.what.search");
    case "task":
      return t("approval.what.subagent");
    default:
      return tool.title
        ? `${tool.title} · ${tool.name}`
        : t("approval.what.generic", { tool: tool.name });
  }
}
