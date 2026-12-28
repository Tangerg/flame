import { CapacityButton } from "@flame/ui";
import { localeToBcp47, useLocale, useT } from "@/lib/i18n/index";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useActiveSessionId, useAgentSessionSummary } from "@/features/agent/public/session";
import { useModelCatalog } from "@/features/providers/public/queries";

const HALFWAY_PERCENT = 50;

export function ContextUsageGauge() {
  const t = useT();
  const locale = useLocale();
  const currentRun = useCurrentRootMaterial();
  const activeSessionId = useActiveSessionId();
  const { data: session } = useAgentSessionSummary(activeSessionId || undefined);
  const { data: catalog } = useModelCatalog();
  const servedSelection = currentRun.modelSelection ?? session?.defaults.model;
  const servedModel = catalog?.models.find(
    (model) => model.provider === servedSelection?.provider && model.id === servedSelection?.model,
  );
  const used = currentRun.contextTokens;
  const limit = servedModel?.tokenLimits?.contextWindow;
  if (!used || !limit || Math.round((used / limit) * 100) < HALFWAY_PERCENT) return null;

  return (
    <CapacityButton
      label={t("context.usage.label")}
      locale={localeToBcp47(locale)}
      value={used}
      max={limit}
      formatDetail={(value, max) => t("context.usage.tokens", { used: value, window: max })}
    />
  );
}
