import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode } from "react";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { AgentActivityDisclosure, SETTLED_APPROVAL_SLOT } from "@/ui/agent/index";
import {
  approvalDecisionLabel,
  approvalReasonLabel,
  type ToolMetaItem,
} from "@/features/agent/public/messagePresentation";
import { useT } from "@/lib/i18n/index";
import { toolCardModel } from "@/features/chat/tools/application/toolCardModel";
import { toolCallIconFor } from "@/features/agent/public/toolIcon";
import { InlineToolResult, ToolPreview } from "@/features/chat/tools/ui/ToolPreview";
import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";
import { ToolText } from "@/ui/agent/index";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { toolMetaInk } from "@/features/chat/tools/ui/toolMetaInk";
import { TRANSCRIPT_TOOL_ITEM } from "@/ui/agent/transcript-source";
import {
  ToolActionFailureLine,
  ToolFailureLine,
  ToolStatusMarks,
  ToolRowActions,
  useExpandedToolPath,
  useToolRowActions,
} from "@/features/chat/tools/ui/ToolRowParts";
interface Props {
  tool: ToolCall;
  inlineRenderer?: ToolResultRendererSpec;
  approvalRequest?: { reason: string };
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  children?: ReactNode;
}

const tc = stylex.create({
  details: { marginBlockStart: space.s2 },
  full: { width: "100%" },
  approval: { flexShrink: 0, whiteSpace: "nowrap" },
  reason: { margin: 0, paddingBlockEnd: space.s2, color: color.muted },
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

export function ToolCard({
  tool,
  inlineRenderer,
  approvalRequest,
  expanded,
  onExpandedChange,
  children,
}: Props) {
  const t = useT();
  const model = toolCardModel(t, tool);
  const summaryId = useId();
  const { controls: actions, feedback } = useToolRowActions(tool, summaryId);
  const decision = approvalRequest && tool.approvalDecision;
  const approvalLabel = decision && approvalDecisionLabel(t, decision);
  const approvalReason = approvalReasonLabel(t, approvalRequest?.reason);
  const groupLabel = approvalLabel
    ? `${approvalLabel} · ${tool.fn}`
    : children
      ? tool.fn
      : undefined;
  const disclosable = model.disclosable || Boolean(approvalReason);
  const { pathRef, expandedPath } = useExpandedToolPath(
    model.detail,
    !inlineRenderer && expanded && model.disclosable,
  );

  return (
    <div
      id={tool.id}
      {...{ [TRANSCRIPT_TOOL_ITEM]: tool.id }}
      role={groupLabel !== undefined ? "group" : undefined}
      aria-label={groupLabel}
      tabIndex={approvalLabel ? -1 : undefined}
      data-slot={approvalLabel ? SETTLED_APPROVAL_SLOT : undefined}
      data-chrome-focus={approvalLabel ? "" : undefined}
    >
      {inlineRenderer && <InlineToolResult tool={tool} renderer={inlineRenderer} />}
      <AgentActivityDisclosure
        data-tool={tool.name}
        className={inlineRenderer ? stylex.props(tc.details).className : undefined}
        icon={toolCallIconFor(tool)}
        shell="line"
        summaryId={summaryId}
        contentInset="rows"
        label={
          inlineRenderer ? (
            t("toolInspector.details")
          ) : (
            <ToolText
              value={model.intent.label}
              styles={tc.full}
              wrap={expanded && model.detail?.kind !== "path"}
            />
          )
        }
        detail={
          !inlineRenderer && model.detail ? (
            <ToolText ref={pathRef} value={model.detail} styles={tc.full} />
          ) : undefined
        }
        trailing={
          <>
            {approvalLabel && <span {...stylex.props(tc.approval)}>{approvalLabel}</span>}
            <ToolMeta items={model.metaItems} />
            {(model.status !== "denied" || decision !== "deny") && (
              <ToolStatusMarks status={model.status} />
            )}
          </>
        }
        actions={actions.length > 0 ? <ToolRowActions>{actions}</ToolRowActions> : undefined}
        feedback={<ToolActionFailureLine feedback={feedback} summaryId={summaryId} />}
        open={expanded}
        onOpenChange={onExpandedChange}
      >
        {disclosable ? (
          <>
            {approvalReason && <p {...stylex.props(tc.reason, typeStep.uiSm)}>{approvalReason}</p>}
            {model.disclosable && (
              <ToolPreview
                tool={tool}
                raw={inlineRenderer !== undefined}
                expandedPath={expandedPath}
              />
            )}
          </>
        ) : undefined}
      </AgentActivityDisclosure>
      <ToolFailureLine model={model} />
      {children}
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
          {...stylex.props(
            tc.meta,
            item.tone !== "danger" && tc.secondaryMeta,
            toolMetaInk.card[item.tone],
            typeStep.uiXs,
          )}
        >
          {item.label}
        </span>
      ))}
    </span>
  );
}
