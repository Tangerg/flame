import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { Icon } from "@/ui/index";

import { reveal } from "@/ui/index";
import { chevron } from "@/ui/index";
import { vocab, ButtonPrimitive, Tooltip } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  headlineToolMetaItem,
  toolCardModel,
} from "@/features/chat/tools/application/toolCardModel";
import { toolCallIconFor } from "@/features/agent/public/toolIcon";
import { ToolPreview } from "@/features/chat/tools/ui/ToolPreview";
import { activityLine, AgentActivityBody, stackedActivityDetail, ToolText } from "@/ui/agent/index";
import { compactFilePathOverflows } from "@/ui/atoms/file-path";
import { color, radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { toolMetaInk } from "@/features/chat/tools/ui/toolMetaInk";
import {
  ToolActionFailureLine,
  ToolFailureLine,
  ToolStatusMarks,
  ToolRowActions,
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
    color: { default: color.fgMuted, ":hover": color.fg },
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
  rowExpanded: { color: color.fg },
  // Like AgentActivityDisclosure: the chevron follows the object, and the detail truncates first.
  labelBeforeDetail: { flexShrink: 0, maxWidth: "60%" },
  detail: { minWidth: 0, flex: "0 1 auto" },
  meta: { flexShrink: 0, fontVariantNumeric: "tabular-nums" },
});

function MemberSummary({
  tool,
  model,
  disclosable,
  disclosed,
  stackDetail,
  fullWidthDetail,
  nativeTitle,
}: {
  tool: ToolCall;
  model: ReturnType<typeof toolCardModel>;
  disclosable: boolean;
  disclosed: boolean;
  stackDetail: boolean;
  fullWidthDetail: boolean;
  nativeTitle: boolean;
}) {
  const headline = headlineToolMetaItem(model.metaItems);
  const detail = model.detail && (
    <ToolText
      value={model.detail}
      styles={[
        stackDetail ? stackedActivityDetail.detail : gm.detail,
        fullWidthDetail && stackedActivityDetail.fullWidthDetail,
        vocab.faint,
      ]}
      wrap={stackDetail}
      nativeTitle={nativeTitle}
    />
  );
  return (
    <>
      <span
        {...stylex.props(
          fullWidthDetail ? stackedActivityDetail.summary : stackedActivityDetail.contents,
        )}
      >
        <span aria-hidden data-slot="agent-activity-mark" {...stylex.props(gm.mark, vocab.faint)}>
          <Icon name={toolCallIconFor(tool)} size="sm" />
        </span>
        <ToolText
          value={model.intent.label}
          styles={[
            vocab.min,
            gm.inherit,
            Boolean(model.detail) && !stackDetail && gm.labelBeforeDetail,
          ]}
          wrap={disclosed}
          nativeTitle={nativeTitle}
        />
        {!fullWidthDetail && detail}
        {disclosable && (
          <span
            aria-hidden
            {...stylex.props(chevron.base, gm.chevron, vocab.faint, !disclosed && chevron.shut)}
          >
            <Icon name="chevron-down" size="xs" />
          </span>
        )}
        <span aria-hidden {...stylex.props(vocab.fill)} />
        {headline && (
          <span
            data-tone={headline.tone}
            {...stylex.props(gm.meta, toolMetaInk.member[headline.tone], typeStep.uiXs)}
          >
            {headline.label}
          </span>
        )}
        <ToolStatusMarks model={model} />
      </span>
      {fullWidthDetail && detail}
    </>
  );
}

export function ToolGroupMember({ tool, expanded, onExpandedChange }: Props) {
  const t = useT();
  const model = toolCardModel(t, tool);

  const summaryId = useId();
  const bodyId = useId();
  const { controls: actions, feedback } = useToolRowActions(tool, summaryId);
  const disclosable = model.disclosable;
  const disclosed = disclosable && expanded;
  const stackDetail = disclosed && model.detail?.kind === "path";
  const fullWidthDetail = stackDetail && actions.length > 0;
  const compactPath =
    disclosable && !disclosed && model.detail?.kind === "path" ? model.detail.value : undefined;
  const rowClassName = stylex.props(
    gm.row,
    activityLine.row,
    typeStep.uiSm,
    disclosed && gm.rowExpanded,
    stackDetail && stackedActivityDetail.trigger,
    fullWidthDetail && stackedActivityDetail.fullWidthTrigger,
  ).className;

  const summary = (
    <MemberSummary
      tool={tool}
      model={model}
      disclosable={disclosable}
      disclosed={disclosed}
      stackDetail={stackDetail}
      fullWidthDetail={fullWidthDetail}
      nativeTitle={!compactPath}
    />
  );

  return (
    <div>
      <div
        {...stylex.props(
          gm.line,
          reveal.host,
          stackDetail && stackedActivityDetail.header,
          fullWidthDetail && stackedActivityDetail.fullWidthHeader,
        )}
      >
        {disclosable ? (
          <Tooltip
            label={
              <span aria-hidden="true" dir="ltr">
                {compactPath}
              </span>
            }
            disabled={!compactPath}
            canOpen={compactFilePathOverflows}
          >
            <ButtonPrimitive
              id={summaryId}
              data-tool={tool.name}
              data-slot="agent-activity-trigger"
              data-chrome-focus=""
              type="button"
              aria-expanded={expanded}
              aria-controls={bodyId}
              onClick={() => onExpandedChange(!expanded)}
              className={rowClassName}
            >
              {summary}
            </ButtonPrimitive>
          </Tooltip>
        ) : (
          <div id={summaryId} data-tool={tool.name} className={rowClassName}>
            {summary}
          </div>
        )}
        {actions.length > 0 && (
          <ToolRowActions styles={fullWidthDetail ? stackedActivityDetail.actions : undefined}>
            {actions}
          </ToolRowActions>
        )}
      </div>
      <ToolActionFailureLine feedback={feedback} summaryId={summaryId} />
      <ToolFailureLine model={model} />
      {disclosable && (
        <div id={bodyId} hidden={!expanded} {...stylex.props(gm.body)}>
          <AgentActivityBody open={expanded}>
            <ToolPreview tool={tool} />
          </AgentActivityBody>
        </div>
      )}
    </div>
  );
}
