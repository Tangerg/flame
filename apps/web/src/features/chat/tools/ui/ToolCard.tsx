import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { iconGlyph } from "@/ui/icons/index";
import { settledApproval, type ToolMetaItem } from "@/features/agent/public/messagePresentation";
import { ActivityLine, DiffStat, Notice, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { toolCardModel } from "@/features/chat/tools/application/toolCardModel";
import { toolCallIconFor } from "@/features/agent/public/toolIcon";
import { InlineToolResult, ToolPreview } from "@/features/chat/tools/ui/ToolPreview";
import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";
import { space } from "@flame/ui/tokens.stylex";
import { useBackgroundCommand } from "@/features/chat/tools/ui/backgroundCommand";
import { useToolPathRoot } from "@/features/chat/tools/ui/toolPathRoot";
import { SETTLED_APPROVAL_SLOT, TRANSCRIPT_TOOL_ITEM } from "@/ui/agent/transcript-source";
import { ToolStatusMarks, useToolRowActions } from "@/features/chat/tools/ui/ToolRowParts";
interface Props {
  tool: ToolCall;
  inlineRenderer?: ToolResultRendererSpec;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
}

const tc = stylex.create({
  details: { marginBlockStart: space.s2 },
  approval: { flexShrink: 0, whiteSpace: "nowrap" },
  meta: { whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" },
  secondaryMeta: {
    display: { default: "none", "@container (min-width: 24rem)": "inline" },
  },
  status: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1_5,
  },
});

export function ToolCard({ tool, inlineRenderer, expanded, onExpandedChange }: Props) {
  const t = useT();
  const model = toolCardModel(t, tool, useToolPathRoot());
  const summaryId = useId();
  const { label, detail } = model.intent;
  const { actions, feedback } = useToolRowActions(tool, detail, summaryId);
  const background = useBackgroundCommand(tool);
  const approval = settledApproval(tool);
  const decision = approval && t(`approval.settled.${approval}`);
  return (
    <div
      id={tool.id}
      {...{ [TRANSCRIPT_TOOL_ITEM]: tool.id }}
      role={approval ? "group" : undefined}
      aria-label={decision && `${decision} · ${tool.fn}`}
      tabIndex={approval ? -1 : undefined}
      data-slot={approval ? SETTLED_APPROVAL_SLOT : undefined}
      data-reading-focus={approval ? "follow" : undefined}
      data-chrome-focus={approval ? "" : undefined}
    >
      {inlineRenderer && <InlineToolResult tool={tool} renderer={inlineRenderer} />}
      <ActivityLine
        data-tool={tool.name}
        className={inlineRenderer ? stylex.props(tc.details).className : undefined}
        icon={iconGlyph(toolCallIconFor(tool))}
        summaryId={summaryId}
        label={inlineRenderer ? t("toolInspector.details") : label}
        detail={inlineRenderer ? undefined : detail}
        status={
          <>
            {approval && approval !== "approved" && (
              <span {...stylex.props(tc.approval)}>{decision}</span>
            )}
            {model.counts && <DiffStat {...model.counts} />}
            <ToolMeta items={model.metaItems} />
            {background?.status ??
              ((model.status !== "denied" || tool.approvalDecision !== "deny") && (
                <ToolStatusMarks status={model.status} />
              ))}
          </>
        }
        actions={
          background?.controls || actions.length > 0 ? (
            <>
              {background?.controls}
              {actions}
            </>
          ) : undefined
        }
        notice={
          feedback.state === "error" && (
            <Notice status="danger" aria-describedby={summaryId}>
              {feedback.reason}
            </Notice>
          )
        }
        open={expanded}
        onOpenChange={onExpandedChange}
      >
        {model.disclosable ? (
          <ToolPreview tool={tool} raw={inlineRenderer !== undefined} />
        ) : undefined}
      </ActivityLine>
    </div>
  );
}

function ToolMeta({ items }: { items: ToolMetaItem[] }) {
  if (items.length === 0) return null;

  return (
    <span {...stylex.props(tc.status)}>
      {items.map((item) => (
        <span
          key={item.id}
          data-tone={item.tone}
          {...stylex.props(tc.meta, item.tone === "danger" ? vocab.danger : tc.secondaryMeta)}
        >
          {item.label}
        </span>
      ))}
    </span>
  );
}
