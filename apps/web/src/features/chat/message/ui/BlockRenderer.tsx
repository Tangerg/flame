import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { space } from "@flame/ui/tokens.stylex";
import { stepEnter } from "@/lib/motion";
import { type ContentBlock } from "@/features/agent/public/contentBlock";
import { messageRowKey, type ToolCall } from "@/features/agent/public/sessionView";
import { type TranscriptRow, type TurnFacts } from "@/features/agent/public/conversation";
import {
  planRenderUnits,
  type MessageRenderUnit,
} from "@/features/agent/public/messagePresentation";
import { type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { MarkdownMessage } from "@/features/chat/message/ui/markdown/MarkdownMessage";
import { ApprovalCard } from "@/features/chat/message/ui/cards/index";
import { CompactionBlock } from "@/features/chat/message/ui/cards/index";
import { QuestionCard } from "@/features/chat/message/ui/cards/index";
import { ReasoningBlock } from "@/features/chat/message/ui/cards/index";
import {
  ToolCard,
  ToolGroup,
  type StandaloneToolResult,
  type StandaloneToolResultFor,
} from "@/features/chat/public/tools/rendering";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import {
  TOOL_STANDING_SURFACE,
  type ToolResultRendererSpec,
} from "@/features/chat/public/tools/types";
import { narratedBlocks } from "@/features/chat/message/application/messageBlockModel";
import {
  BLOCK_ANCHOR_ATTR,
  renderUnitAnchor,
  renderUnitKey,
  itemBlockAnchor,
} from "@/features/chat/message/application/renderUnitAnchor";
import { unitSeam } from "@/features/chat/message/application/renderUnitRhythm";
import { seamStep } from "@/features/chat/message/ui/messageStyles";
import { isAgentRunFailure, runFailureProblem } from "@/features/agent/public/run";
import {
  DelegatedRunControls,
  DelegatedRunLink,
  DelegatedRunStatus,
} from "@/features/chat/message/ui/DelegatedRunLink";
import { NarrativeWave } from "@/features/chat/message/ui/NarrativeWave";
import {
  AttachedRows,
  isAttached,
  type AttachedItem,
} from "@/features/chat/message/ui/MessageAttachments";
import { UserMessageFold } from "@/features/chat/message/ui/UserMessageFold";
import { TRANSCRIPT_MESSAGE_ITEM } from "@/ui/agent/transcript-source";
import { activityLine, SETTLED_APPROVAL_SLOT } from "@/ui/agent/index";
export type { BlockCtx } from "@/features/chat/message/ui/blockContext";

const styles = stylex.create({
  arrival: { position: "relative" },
  // Delegated runs sit under the tool's label column as its children.
  delegatedRuns: { paddingInlineStart: space.s6 },
});

function renderToolBlock(
  tool: ToolCall | undefined,
  facts: TurnFacts,
  ctx: BlockCtx,
  inlineRenderer: ToolResultRendererSpec | undefined,
) {
  if (!tool) return null;
  const delegatedRuns = facts.delegatedRuns[tool.id] ?? [];
  const [only] = delegatedRuns.length === 1 ? delegatedRuns : [];
  const outcome = only?.run.outcome;
  return (
    <ToolCard
      key={tool.id}
      tool={tool}
      inlineRenderer={inlineRenderer}
      expanded={ctx.expandedIds.has(tool.id)}
      onExpandedChange={(expanded) => ctx.onExpandedChange(tool.id, expanded)}
      status={only && <DelegatedRunStatus run={only.run} facts={facts} />}
      controls={only && <DelegatedRunControls run={only.run} taskLabel={tool.fn} />}
      problem={isAgentRunFailure(outcome) ? runFailureProblem(outcome) : undefined}
    >
      {delegatedRuns.length > 1 && (
        <div {...stylex.props(styles.delegatedRuns)}>
          {delegatedRuns.map((narrative, index) => (
            <DelegatedRunLink
              key={narrative.run.id}
              run={narrative.run}
              facts={facts}
              taskLabel={tool.fn}
              taskLabelInParent
              ordinal={index + 1}
              siblingCount={delegatedRuns.length}
              size="sm"
            />
          ))}
        </div>
      )}
    </ToolCard>
  );
}

function renderBlock(
  block: ContentBlock,
  key: number,
  facts: TurnFacts,
  ctx: BlockCtx,
  inlineRenderer?: ToolResultRendererSpec,
) {
  switch (block.kind) {
    case "text":
      return (
        <div key={key} data-slot="message-text" {...{ [TRANSCRIPT_MESSAGE_ITEM]: block.itemId }}>
          <MarkdownMessage
            text={block.text}
            status={block.status}
            assistant={block.assistant}
            itemId={block.itemId}
          />
        </div>
      );

    case "image":
    case "attachment":
    case "restricted":
    case "reference":
      return <AttachedRows key={key} items={[{ id: String(key), block }]} />;

    case "tool":
      return renderToolBlock(facts.toolCalls[block.itemId], facts, ctx, inlineRenderer);

    case "reasoning":
      return (
        <ReasoningBlock
          key={block.itemId}
          text={block.text}
          status={block.status}
          startedAt={block.startedAt}
        />
      );

    case "question":
      return (
        <QuestionCard
          key={(block.itemId && facts.awaiting.get(block.itemId)?.id) ?? block.itemId ?? key}
          request={block.itemId ? facts.awaiting.get(block.itemId) : undefined}
          status={block.status}
          questions={block.questions}
          answered={block.answered}
          answers={block.answers}
        />
      );

    case "compaction":
      return <CompactionBlock key={key} summary={block.summary} />;
  }
}

function renderUnit(
  messageId: string,
  unit: MessageRenderUnit,
  facts: TurnFacts,
  ctx: BlockCtx,
  standaloneResults?: ReadonlyMap<string, StandaloneToolResult>,
) {
  if (unit.kind === "wave")
    return (
      <NarrativeWave
        messageId={messageId}
        units={unit.units}
        facts={facts}
        ctx={ctx}
        renderUnit={renderUnit}
      />
    );
  if (unit.kind === "toolGroup") {
    return (
      <ToolGroup
        tools={unit.tools}
        quoteToolId={ctx.quoteToolId}
        expandedIds={ctx.expandedIds}
        onExpandedChange={ctx.onExpandedChange}
        superseded={unit.superseded}
      />
    );
  }
  if (unit.approval) {
    return (
      <ApprovalCard
        key={unit.approval.id + ":" + unit.approval.answer.condition?.token}
        request={unit.approval}
      />
    );
  }
  const toolId = unit.block.kind === "tool" ? unit.block.itemId : undefined;
  const inlineRenderer =
    unit.inlineResult && toolId !== undefined
      ? standaloneResults?.get(toolId)?.renderer
      : undefined;
  return renderBlock(unit.block, unit.index, facts, ctx, inlineRenderer);
}

const SETTLED_APPROVAL_SELECTOR = `[data-slot="${SETTLED_APPROVAL_SLOT}"]`;

const standingTool = (name: string) =>
  lookupExtensionByKey(TOOL_STANDING_SURFACE, name) !== undefined;

function attachedUnit(unit: MessageRenderUnit): AttachedItem | undefined {
  if (unit.kind === "block" && isAttached(unit.block))
    return { id: String(unit.index), block: unit.block };
}

/** Attachments that follow one another share their rows. */
function unitGroups(units: readonly MessageRenderUnit[]): MessageRenderUnit[][] {
  const groups: MessageRenderUnit[][] = [];
  for (const unit of units) {
    const last = groups.at(-1);
    if (last && attachedUnit(unit) && attachedUnit(last[0]!)) last.push(unit);
    else groups.push([unit]);
  }
  return groups;
}

export function renderMessageBlocks(
  { message, facts }: Pick<TranscriptRow, "message" | "facts">,
  ctx: BlockCtx,
  standaloneToolResult: StandaloneToolResultFor,
  answerFollows: boolean,
  {
    retainedActivity,
    retainActivity,
  }: {
    retainedActivity: ReadonlySet<string>;
    retainActivity(anchor: string): void;
  },
) {
  const rowKey = messageRowKey(message);
  if (message.role === "system")
    return message.blocks.map((block, index) => renderBlock(block, index, facts, ctx));

  const user = message.role === "user";
  const blocks = user
    ? message.blocks.filter((block) => !isAttached(block))
    : narratedBlocks(message.blocks, facts.toolCalls, standingTool);

  const standaloneResults = new Map<string, StandaloneToolResult>();
  for (const block of blocks) {
    if (block.kind !== "tool") continue;
    const tool = facts.toolCalls[block.itemId];
    const result = tool && standaloneToolResult(tool);
    if (result) standaloneResults.set(block.itemId, result);
  }
  const units = planRenderUnits(
    blocks,
    facts.toolCalls,
    facts.awaiting,
    answerFollows,
    new Set(Object.keys(facts.delegatedRuns)),
    (tool) => {
      const result = standaloneResults.get(tool.id);
      if (result) return result.renderer ? "inline" : "standalone";
      // Joining a group would replace an already visited standalone reader.
      if (retainedActivity.has(itemBlockAnchor(message.id, tool.id))) return "standalone";
    },
  )
    .filter((unit) => unit.kind !== "block" || unit.block !== ctx.questionInComposer)
    .flatMap((unit) => {
      // Folding would reparent the visited reader and discard its local state.
      if (
        unit.kind === "wave" &&
        unit.units.some((member) => retainedActivity.has(renderUnitAnchor(message.id, member)))
      )
        return unit.units;
      return [unit];
    });
  const groups = unitGroups(units);
  const rendered = groups.map((group, position) => {
    const unit = group[0]!;
    const previous = groups[position - 1]?.at(-1);
    const attached = group.flatMap((member) => attachedUnit(member) ?? []);
    const anchor = renderUnitAnchor(message.id, unit);
    const inlineReply =
      message.role === "assistant" &&
      unit.kind === "block" &&
      (unit.block.kind === "text" || (unit.block.kind === "reasoning" && !previous));
    const opensReply =
      message.role === "assistant" &&
      unit.kind === "block" &&
      unit.block.kind === "text" &&
      !previous;
    // Approval controls and the focus they hand back to the settled row hold
    // no reader state, so they must not keep the process from folding.
    const activity =
      unit.kind === "toolGroup" ||
      (unit.kind === "block" &&
        !unit.approval &&
        (unit.block.kind === "reasoning" ||
          (unit.block.kind === "tool" && !standaloneResults.has(unit.block.itemId))));
    return (
      <motion.div
        key={renderUnitKey(rowKey, unit)}
        {...(inlineReply ? {} : stepEnter)}
        {...{ [BLOCK_ANCHOR_ATTR]: anchor }}
        onFocusCapture={
          activity
            ? (event) => {
                if (
                  event.nativeEvent.composedPath().includes(event.currentTarget) &&
                  !event.target.matches(SETTLED_APPROVAL_SELECTOR)
                )
                  retainActivity(anchor);
              }
            : undefined
        }
        className={
          stylex.props(
            styles.arrival,
            seamStep[unitSeam(previous, unit) ?? "none"],
            opensReply && activityLine.openingText,
          ).className
        }
      >
        {attached.length > 0 ? (
          <AttachedRows items={attached} />
        ) : (
          renderUnit(message.id, unit, facts, ctx, standaloneResults)
        )}
      </motion.div>
    );
  });
  if (!user || rendered.length === 0) return rendered;
  return [<UserMessageFold key="text">{rendered}</UserMessageFold>];
}
