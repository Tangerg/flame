import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode } from "react";
import { type AgentProblem, type ToolCall } from "@/features/agent/public/sessionView";
import { describeSessionProblem } from "@/features/agent/public/run";
import { AgentActivityDisclosure, SETTLED_APPROVAL_SLOT } from "@/ui/agent/index";
import { settledApproval, type ToolMetaItem } from "@/features/agent/public/messagePresentation";
import { DiffStat, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { toolCardModel } from "@/features/chat/tools/application/toolCardModel";
import { toolCallIconFor } from "@/features/agent/public/toolIcon";
import { InlineToolResult, ToolPreview } from "@/features/chat/tools/ui/ToolPreview";
import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";
import { ToolText } from "@/ui/agent/index";
import { space } from "@flame/ui/tokens.stylex";
import { useBackgroundCommand } from "@/features/chat/tools/ui/backgroundCommand";
import { useToolPathRoot } from "@/features/chat/tools/ui/toolPathRoot";
import { TRANSCRIPT_TOOL_ITEM } from "@/ui/agent/transcript-source";
import {
  ToolActionFailureLine,
  ToolStatusMarks,
  ToolRowActions,
  useExpandedToolPath,
  useToolRowActions,
} from "@/features/chat/tools/ui/ToolRowParts";
interface Props {
  tool: ToolCall;
  inlineRenderer?: ToolResultRendererSpec;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  /** Replaces the call's own mark. */
  status?: ReactNode;
  controls?: ReactNode;
  /** What went wrong, where the call's own error only repeats it. */
  problem?: AgentProblem;
  children?: ReactNode;
}

const tc = stylex.create({
  details: { marginBlockStart: space.s2 },
  full: { width: "100%" },
  // The name of the file carries the line; its folder stays quiet.
  path: { color: "var(--row-ink)" },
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

export function ToolCard({
  tool,
  inlineRenderer,
  expanded,
  onExpandedChange,
  status,
  controls,
  problem,
  children,
}: Props) {
  const t = useT();
  const model = toolCardModel(t, tool, useToolPathRoot());
  const summaryId = useId();
  const { label, detail } = model.intent;
  const { actions, feedback } = useToolRowActions(tool, detail, summaryId);
  const background = useBackgroundCommand(tool);
  const mark = status ?? background?.status;
  const commands = controls ?? background?.controls;
  const approval = settledApproval(t, tool);
  const groupLabel = approval ? `${approval.label} · ${tool.fn}` : children ? tool.fn : undefined;
  const { pathRef, expandedPath } = useExpandedToolPath(
    detail,
    !inlineRenderer && expanded && model.disclosable,
  );

  return (
    <div
      id={tool.id}
      {...{ [TRANSCRIPT_TOOL_ITEM]: tool.id }}
      role={groupLabel !== undefined ? "group" : undefined}
      aria-label={groupLabel}
      tabIndex={approval ? -1 : undefined}
      data-slot={approval ? SETTLED_APPROVAL_SLOT : undefined}
      data-reading-focus={approval ? "follow" : undefined}
      data-chrome-focus={approval ? "" : undefined}
    >
      {inlineRenderer && <InlineToolResult tool={tool} renderer={inlineRenderer} />}
      <AgentActivityDisclosure
        data-tool={tool.name}
        className={inlineRenderer ? stylex.props(tc.details).className : undefined}
        icon={toolCallIconFor(tool)}
        shell="line"
        summaryId={summaryId}
        contentInset="rows"
        fullText={
          inlineRenderer || expanded
            ? undefined
            : [label.value, detail?.value].filter(Boolean).join(" ")
        }
        label={
          inlineRenderer ? (
            t("toolInspector.details")
          ) : (
            <ToolText value={label} styles={tc.full} wrap={expanded && detail?.kind !== "path"} />
          )
        }
        detail={
          !inlineRenderer && detail ? (
            <ToolText
              ref={pathRef}
              value={detail}
              styles={[tc.full, detail.kind === "path" && tc.path]}
            />
          ) : undefined
        }
        trailing={
          <>
            {approval && !approval.asProposed && (
              <span {...stylex.props(tc.approval)}>{approval.label}</span>
            )}
            {model.counts && <DiffStat {...model.counts} />}
            <ToolMeta items={model.metaItems} />
            {mark ??
              ((model.status !== "denied" || tool.approvalDecision !== "deny") && (
                <ToolStatusMarks status={model.status} />
              ))}
          </>
        }
        actions={
          commands || actions.length > 0 ? (
            <ToolRowActions>
              {commands}
              {actions}
            </ToolRowActions>
          ) : undefined
        }
        feedback={<ToolActionFailureLine feedback={feedback} summaryId={summaryId} />}
        open={expanded}
        onOpenChange={onExpandedChange}
      >
        {model.disclosable ? (
          <ToolPreview
            tool={tool}
            reason={problem ? describeSessionProblem(t, problem).headline : tool.error}
            raw={inlineRenderer !== undefined}
            expandedPath={expandedPath}
          />
        ) : undefined}
      </AgentActivityDisclosure>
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
          {...stylex.props(tc.meta, item.tone === "danger" ? vocab.danger : tc.secondaryMeta)}
        >
          {item.label}
        </span>
      ))}
    </span>
  );
}
