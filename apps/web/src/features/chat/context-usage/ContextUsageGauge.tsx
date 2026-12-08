import * as stylex from "@stylexjs/stylex";
import { Gauge } from "@/ui/index";

import { gap, Tooltip, vocab, Button } from "@flame/ui";
import { fmtTokens } from "@/lib/format";
import { useT } from "@/lib/i18n/index";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useAgentSessions } from "@/features/agent/public/session";
import { useModelCatalog } from "@/features/providers/public/queries";
import { contextUsageReadout } from "@/features/chat/context-usage/contextUsageReadout";
import { chatStyles as ct } from "@/ui/agent/chatStyles";
const cu = stylex.create({
  trigger: { flexShrink: 0, marginInlineStart: "auto" },
  panel: { width: "calc(var(--spacing) * 38)" },
});

export function useContextUsage() {
  const currentRun = useCurrentRootMaterial();
  const activeSessionId = useActiveSessionId();
  const { data: sessions } = useAgentSessions();
  const { data: catalog } = useModelCatalog();
  const servedSelection =
    currentRun.modelSelection ?? sessions?.find((session) => session.id === activeSessionId);
  const servedModel = catalog?.models.find(
    (model) => model.provider === servedSelection?.provider && model.id === servedSelection?.model,
  );
  return contextUsageReadout(
    currentRun.contextTokens ?? undefined,
    servedModel?.tokenLimits?.contextWindow,
  );
}

export function ContextUsageGauge() {
  const t = useT();
  const readout = useContextUsage();
  if (!readout) return null;

  const label = t("context.usage.aria", { percent: readout.percent });
  return (
    <Tooltip>
      <Button aria-label={label} variant="ghost" isIconOnly size="sm" {...stylex.props(cu.trigger)}>
        <Gauge value={readout.ratio} label={label} />
      </Button>
      <Tooltip.Content offset={4} {...stylex.props(cu.panel)}>
        <div {...stylex.props(vocab.column, gap.s0_5, ct.centre)}>
          <span {...stylex.props(vocab.muted)}>{t("context.usage.label")}</span>
          <span {...stylex.props(readout.pastHalfway && vocab.muted)}>
            {t(readout.pastHalfway ? "context.usage.statusFull" : "context.usage.statusLeft", {
              percent: readout.percent,
              remaining: readout.remainingPercent,
            })}
          </span>
          <span>
            {t("context.usage.tooltip", {
              used: fmtTokens(readout.usedTokens),
              window: fmtTokens(readout.windowTokens),
            })}
          </span>
        </div>
      </Tooltip.Content>
    </Tooltip>
  );
}
