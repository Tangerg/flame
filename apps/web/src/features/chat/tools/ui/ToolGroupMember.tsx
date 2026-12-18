import * as stylex from "@stylexjs/stylex";
import { useId, type Ref } from "react";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { Icon } from "@/ui/index";

import { reveal } from "@/ui/index";
import { chevron } from "@/ui/index";
import { vocab, ButtonPrimitive, Disclosure, Tooltip } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  headlineToolMetaItem,
  toolCardModel,
} from "@/features/chat/tools/application/toolCardModel";
import { toolCallIconFor } from "@/features/agent/public/toolIcon";
import { ToolPreview } from "@/features/chat/tools/ui/ToolPreview";
import { activityLine, AgentActivityBody, ToolText } from "@/ui/agent/index";
import { compactFilePathOverflows } from "@/ui/atoms/file-path";
import { color, radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { toolMetaInk } from "@/features/chat/tools/ui/toolMetaInk";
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
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
}

const gm = stylex.create({
  body: { paddingBlock: space.s1_5 },
  inherit: { color: "inherit" },
  line: { display: "flex", minWidth: 0, alignItems: "center", gap: space.s1_5 },
  row: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    alignItems: "center",
    gap: space.s2,
    paddingBlock: space.s0_5,
    paddingInlineEnd: space.s1,
    borderRadius: radius.sm,
    textAlign: "start",
    color: { default: color.muted, ":hover": color.foreground },
  },
  mark: {
    display: "grid",
    flexShrink: 0,
    placeItems: "center",
    width: space.s4,
    height: space.s4,
  },
  chevron: {
    pointerEvents: "none",
    display: "flex",
    marginInlineStart: "calc(var(--spacing) * -1)",
  },
  rowExpanded: { color: color.foreground },
  // Like AgentActivityDisclosure: the chevron follows the object, and the detail truncates first.
  labelBeforeDetail: { flexShrink: 0, maxWidth: "60%" },
  detail: { minWidth: 0, flex: "0 1 auto" },
  meta: { flexShrink: 0, whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" },
});

function MemberSummary({
  tool,
  model,
  disclosable,
  disclosed,
  pathRef,
  nativeTitle,
}: {
  tool: ToolCall;
  model: ReturnType<typeof toolCardModel>;
  disclosable: boolean;
  disclosed: boolean;
  pathRef: Ref<HTMLSpanElement>;
  nativeTitle: boolean;
}) {
  const headline = headlineToolMetaItem(model.metaItems);
  return (
    <>
      <span aria-hidden data-slot="agent-activity-mark" {...stylex.props(gm.mark, vocab.faint)}>
        <Icon name={toolCallIconFor(tool)} size="md" />
      </span>
      <ToolText
        value={model.intent.label}
        styles={[vocab.min, gm.inherit, Boolean(model.detail) && gm.labelBeforeDetail]}
        wrap={disclosed && model.detail?.kind !== "path"}
        nativeTitle={nativeTitle}
      />
      {model.detail && (
        <ToolText
          ref={pathRef}
          value={model.detail}
          styles={[gm.detail, vocab.faint]}
          nativeTitle={nativeTitle}
        />
      )}
      {headline && (
        <span
          data-tone={headline.tone}
          {...stylex.props(gm.meta, toolMetaInk.member[headline.tone], typeStep.uiSm)}
        >
          {headline.label}
        </span>
      )}
      <ToolStatusMarks status={model.status} />
      {disclosable && (
        <span
          aria-hidden
          {...stylex.props(chevron.base, gm.chevron, vocab.faint, !disclosed && chevron.shut)}
        >
          <Icon name="chevron-down" size="xs" />
        </span>
      )}
    </>
  );
}

export function ToolGroupMember({ tool, expanded, onExpandedChange }: Props) {
  const t = useT();
  const model = toolCardModel(t, tool, useToolPathRoot());

  const summaryId = useId();
  const { controls: actions, feedback } = useToolRowActions(tool, summaryId);
  const disclosable = model.disclosable;
  const disclosed = disclosable && expanded;
  const { pathRef, expandedPath } = useExpandedToolPath(model.detail, disclosed);
  const compactPath = disclosable && model.detail?.kind === "path" ? model.detail.value : undefined;
  const rowClassName = stylex.props(
    gm.row,
    activityLine.row,
    typeStep.uiMd,
    disclosed && gm.rowExpanded,
  ).className;

  const summary = (
    <MemberSummary
      tool={tool}
      model={model}
      disclosable={disclosable}
      disclosed={disclosed}
      pathRef={pathRef}
      nativeTitle={!compactPath}
    />
  );

  return (
    <Disclosure.Root
      {...{ [TRANSCRIPT_TOOL_ITEM]: tool.id }}
      open={disclosed}
      disabled={!disclosable}
      onOpenChange={onExpandedChange}
    >
      <div {...stylex.props(gm.line, reveal.host)}>
        {disclosable ? (
          <Tooltip disabled={!compactPath || disclosed} canOpen={compactFilePathOverflows}>
            <Disclosure.Trigger
              render={<ButtonPrimitive />}
              id={summaryId}
              data-tool={tool.name}
              data-slot="agent-activity-trigger"
              data-chrome-focus=""
              type="button"
              className={rowClassName}
            >
              {summary}
            </Disclosure.Trigger>
            <Tooltip.Content>
              <span aria-hidden="true" dir="ltr">
                {compactPath}
              </span>
            </Tooltip.Content>
          </Tooltip>
        ) : (
          <div
            id={summaryId}
            data-tool={tool.name}
            data-slot="agent-activity-trigger"
            tabIndex={-1}
            data-chrome-focus=""
            className={rowClassName}
          >
            {summary}
          </div>
        )}
        {actions.length > 0 && <ToolRowActions>{actions}</ToolRowActions>}
      </div>
      <ToolActionFailureLine feedback={feedback} summaryId={summaryId} />
      {disclosable && (
        <Disclosure.Content
          keepMounted
          hidden={false}
          inert={!expanded}
          aria-hidden={!expanded || undefined}
        >
          <div {...stylex.props(gm.body)}>
            <AgentActivityBody open={expanded}>
              <ToolPreview tool={tool} expandedPath={expandedPath} />
            </AgentActivityBody>
          </div>
        </Disclosure.Content>
      )}
    </Disclosure.Root>
  );
}
