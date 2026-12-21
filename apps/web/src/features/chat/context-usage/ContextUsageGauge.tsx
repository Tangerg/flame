import * as stylex from "@stylexjs/stylex";
import { Gauge } from "@/ui/index";

import { gap, Popover, vocab, Tooltip } from "@flame/ui";
import { fmtTokens } from "@/lib/format";
import { useT } from "@/lib/i18n/index";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { useModelCatalog } from "@/features/providers/public/queries";
import { contextUsageReadout } from "@/features/chat/context-usage/contextUsageReadout";
import { chatStyles as ct } from "@/ui/agent/chatStyles";
const cu = stylex.create({
  trigger: { flexShrink: 0 },
  panel: { maxWidth: "24ch" },
});

export function useContextUsage() {
  const currentRun = useCurrentRootMaterial();
  const activeSessionId = useActiveSessionId();
  const { data: session } = useAgentSessionSummary(activeSessionId || undefined);
  const { data: catalog } = useModelCatalog();
  const servedSelection = currentRun.modelSelection ?? session?.defaults?.model;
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
  if (!readout?.pastHalfway) return null;

  const label = t("context.usage.aria", { percent: readout.percent });
  return (
    <Popover>
      <Tooltip.Button
        aria-label={label}
        variant="ghost"
        isIconOnly
        size="md"
        {...stylex.props(cu.trigger)}
      >
        <Gauge value={readout.ratio} label={label} />
      </Tooltip.Button>
      <Popover.Content placement="top end" aria-label={label}>
        <Popover.Dialog {...stylex.props(cu.panel)}>
          <div {...stylex.props(vocab.column, gap.s0_5, ct.centre)}>
            <span {...stylex.props(vocab.muted)}>{t("context.usage.label")}</span>
            <span>{t("context.usage.statusFull", { percent: readout.percent })}</span>
            <span>
              {t("context.usage.tooltip", {
                used: fmtTokens(readout.usedTokens),
                window: fmtTokens(readout.windowTokens),
              })}
            </span>
          </div>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
