import { type Translate } from "@/lib/i18n/index";
import type { ToolCategory } from "@/foundation/protocolValues.generated";
export function approvalHeadline(
  t: Translate,
  toolName: string,
  category: ToolCategory | undefined,
): string {
  switch (category) {
    case "shell":
      return t("approval.what.command");
    case "edit":
      return t("approval.what.fileEdit");
    case "search":
      return t("approval.what.search");
    case "task":
      return t("approval.what.subagent");
    default:
      return t("approval.what.generic", { tool: toolName });
  }
}
