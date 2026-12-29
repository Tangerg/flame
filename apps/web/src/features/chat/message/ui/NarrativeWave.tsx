import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { type MessageRenderUnit } from "@/features/agent/public/messagePresentation";
import {
  activityStatus,
  failedDelegations,
  summarizeActivity,
  waveToolCalls,
} from "@/features/agent/public/messagePresentation";
import { iconGlyph } from "@/ui/icons/index";
import {
  foldedApprovals,
  ToolGroupRows,
  ToolStatusMarks,
} from "@/features/chat/public/tools/rendering";
import { useT } from "@/lib/i18n/index";
import { ActivityGroup, vocab } from "@flame/ui";
import { type TurnFacts } from "@/features/agent/public/conversation";
import { unitSeam } from "@/features/chat/message/application/renderUnitRhythm";
import { renderUnitKey } from "@/features/chat/message/application/renderUnitAnchor";
import { seamStep } from "@/features/chat/message/ui/messageStyles";
import { type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { toolGroupIconFor } from "@/features/agent/public/toolIcon";
import { useAppearance } from "@/features/theme/public/appearance";
interface Props {
  messageId: string;
  units: MessageRenderUnit[];
  facts: TurnFacts;
  ctx: BlockCtx;
  renderUnit: (
    messageId: string,
    unit: MessageRenderUnit,
    facts: TurnFacts,
    ctx: BlockCtx,
  ) => ReactNode;
}

export function NarrativeWave({ messageId, units, facts, ctx, renderUnit }: Props) {
  const t = useT();
  const showActivitySteps = useAppearance((s) => s.showActivitySteps);
  const tools = waveToolCalls(units, facts.toolCalls);
  const revealing =
    ctx.quoteToolId !== undefined && tools.some((tool) => tool.id === ctx.quoteToolId);
  const failed = failedDelegations(tools);
  const summary = summarizeActivity(t, tools);
  return (
    <ActivityGroup
      icon={iconGlyph(toolGroupIconFor(tools))}
      label={summary}
      closedProps={foldedApprovals(tools, summary)}
      autoOpen={showActivitySteps}
      reveal={revealing}
      status={
        <>
          <ToolStatusMarks status={activityStatus(tools)} />
          {failed > 0 && (
            <span {...stylex.props(vocab.danger)}>{t("tool.group.failed", { count: failed })}</span>
          )}
        </>
      }
    >
      {units.map((unit, index) => (
        <div
          key={renderUnitKey(messageId, unit)}
          {...stylex.props(seamStep[unitSeam(units[index - 1], unit) ?? "none"])}
        >
          {unit.kind === "toolGroup" ? (
            <ToolGroupRows
              tools={unit.tools}
              expandedIds={ctx.expandedIds}
              onExpandedChange={ctx.onExpandedChange}
            />
          ) : (
            renderUnit(messageId, unit, facts, ctx)
          )}
        </div>
      ))}
    </ActivityGroup>
  );
}
