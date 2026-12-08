import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useState, type ReactNode } from "react";
import { type MessageRenderUnit } from "@/features/agent/public/messagePresentation";
import { summarizeActivity, toolActivityStatus } from "@/features/agent/public/messagePresentation";
import { waveStepCount, waveToolCalls } from "@/features/agent/public/messagePresentation";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { ToolActivityStatus } from "@/features/chat/public/tools/rendering";
import { ToolGroupRows } from "@/features/chat/public/tools/rendering";
import { useT } from "@/lib/i18n/index";
import { type TurnFacts } from "@/features/agent/public/conversation";
import { unitSeam } from "@/features/chat/message/application/renderUnitRhythm";
import { renderUnitKey } from "@/features/chat/message/application/renderUnitAnchor";
import { seamStep } from "@/features/chat/message/ui/messageStyles";
import { type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { waveGlyph } from "@/features/chat/message/ui/narrativeWaveGlyphs";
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
  const [expanded, setOpen] = useState<boolean | null>(null);
  const tools = waveToolCalls(units, facts.toolCalls);
  const revealing = ctx.quoteToolId !== undefined && tools.some((tool) => tool.id === ctx.quoteToolId);
  useLayoutEffect(() => {
    if (revealing) setOpen(true);
  }, [revealing]);
  const open = revealing || (expanded ?? showActivitySteps);
  const summary = summarizeActivity(t, tools) || t("agent.steps", { count: waveStepCount(units) });
  const status = toolActivityStatus(tools);

  return (
    <AgentActivityDisclosure
      shell="line"
      contentInset="rows"
      icon={waveGlyph(units, tools)}
      label={summary}
      detail={!open && status ? <ToolActivityStatus status={status} /> : undefined}
      detailPlacement="below"
      open={open}
      onOpenChange={setOpen}
    >
      {units.map((unit, index) => (
        <div
          key={renderUnitKey(messageId, unit)}
          onFocusCapture={() => setOpen(true)}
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
    </AgentActivityDisclosure>
  );
}
