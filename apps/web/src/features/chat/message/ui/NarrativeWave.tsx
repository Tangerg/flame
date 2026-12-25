import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useState, type ReactNode } from "react";
import { type MessageRenderUnit } from "@/features/agent/public/messagePresentation";
import {
  activityStatus,
  failedDelegations,
  summarizeActivity,
} from "@/features/agent/public/messagePresentation";
import { waveStepCount, waveToolCalls } from "@/features/agent/public/messagePresentation";
import { activityLine, AgentActivityDisclosure } from "@/ui/agent/index";
import { ToolGroupRows, ToolStatusMarks } from "@/features/chat/public/tools/rendering";
import { useT } from "@/lib/i18n/index";
import { vocab } from "@flame/ui";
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
  const [expanded, setOpen] = useState<boolean | null>(null);
  const tools = waveToolCalls(units, facts.toolCalls);
  const revealing =
    ctx.quoteToolId !== undefined && tools.some((tool) => tool.id === ctx.quoteToolId);
  useLayoutEffect(() => {
    if (revealing) setOpen(true);
  }, [revealing]);
  const open = revealing || (expanded ?? showActivitySteps);
  const failed = open ? 0 : failedDelegations(tools);
  const summary = summarizeActivity(t, tools) || t("agent.steps", { count: waveStepCount(units) });

  return (
    <AgentActivityDisclosure
      shell="line"
      contentInset="rows"
      contentClassName={stylex.props(activityLine.group).className}
      icon={tools.length > 0 ? toolGroupIconFor(tools) : "brain"}
      label={summary}
      fullText={summary}
      trailing={
        <>
          {!open && <ToolStatusMarks status={activityStatus(tools)} />}
          {failed > 0 && (
            <span {...stylex.props(vocab.danger)}>{t("tool.group.failed", { count: failed })}</span>
          )}
        </>
      }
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
