import { AttachmentBlock } from "@/features/chat/message/ui/cards/index";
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
import { Citations } from "@/features/chat/message/ui/cards/index";
import { CompactionBlock } from "@/features/chat/message/ui/cards/index";
import { ImageBlock } from "@/features/chat/message/ui/cards/index";
import { QuestionCard } from "@/features/chat/message/ui/cards/index";
import { ReasoningBlock } from "@/features/chat/message/ui/cards/index";
import { ReferenceBlock } from "@/features/chat/message/ui/cards/index";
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
import { UserMessageFold } from "@/features/chat/message/ui/UserMessageFold";
import { TRANSCRIPT_MESSAGE_ITEM } from "@/ui/agent/transcript-source";
import { activityLine, SETTLED_APPROVAL_SLOT } from "@/ui/agent/index";
export type { BlockCtx } from "@/features/chat/message/ui/blockContext";

const styles = stylex.create({
  arrival: { position: "relative" },
  promptImages: { display: "flex", flexWrap: "wrap", alignItems: "flex-start", gap: space.s2 },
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
  imageNumber?: number,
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
          {block.citations && <Citations citations={block.citations} />}
        </div>
      );

    case "image":
      return <ImageBlock key={key} mime={block.mime} data={block.data} imageNumber={imageNumber} />;

    case "attachment":
      return <AttachmentBlock key={key} file={block} />;
    case "restricted":
      return <ReferenceBlock key={key} label={block.reason} text="" />;
    case "reference":
      return <ReferenceBlock key={key} label={block.label} text={block.text} />;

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
  imageNumber?: number,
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
  return renderBlock(unit.block, unit.index, facts, ctx, inlineRenderer, imageNumber);
}

const SETTLED_APPROVAL_SELECTOR = `[data-slot="${SETTLED_APPROVAL_SLOT}"]`;

const standingTool = (name: string) =>
  lookupExtensionByKey(TOOL_STANDING_SURFACE, name) !== undefined;

function imageNumbersByBlockIndex(blocks: readonly ContentBlock[]) {
  const numbers = new Map<number, number>();
  blocks.forEach((block, index) => {
    if (block.kind === "image") numbers.set(index, numbers.size + 1);
  });
  if (numbers.size === 1) numbers.clear();
  return numbers;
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
  const system = message.role === "system";
  const rowKey = messageRowKey(message);
  const blocks = system
    ? message.blocks
    : narratedBlocks(message.blocks, facts.toolCalls, standingTool);
  const imageNumbers = imageNumbersByBlockIndex(blocks);
  if (system) {
    return blocks.map((block, index) =>
      renderBlock(block, index, facts, ctx, undefined, imageNumbers.get(index)),
    );
  }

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
  const renderPositionedUnit = (
    unit: MessageRenderUnit,
    previous: MessageRenderUnit | undefined,
  ) => {
    const anchor = renderUnitAnchor(message.id, unit);
    const imageNumber = unit.kind === "block" ? imageNumbers.get(unit.index) : undefined;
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
        {renderUnit(message.id, unit, facts, ctx, standaloneResults, imageNumber)}
      </motion.div>
    );
  };
  if (message.role !== "user")
    return units.map((unit, index) => renderPositionedUnit(unit, units[index - 1]));

  const sections: { kind?: ContentBlock["kind"]; units: MessageRenderUnit[] }[] = [];
  for (const unit of units) {
    const kind = unit.kind === "block" ? unit.block.kind : undefined;
    const last = sections.at(-1);
    if ((kind === "text" || kind === "image") && last?.kind === kind) last.units.push(unit);
    else sections.push({ kind, units: [unit] });
  }
  return sections.map(({ kind, units: section }, index) => {
    const first = section[0]!;
    const previous = sections[index - 1]?.units.at(-1);
    if (kind !== "text" && kind !== "image") return renderPositionedUnit(first, previous);

    const images = kind === "image";
    const children = section.map((unit, offset) =>
      renderPositionedUnit(unit, images ? undefined : section[offset - 1]),
    );
    return (
      <div
        key={renderUnitKey(rowKey, first)}
        {...stylex.props(
          seamStep[unitSeam(previous, first) ?? "none"],
          images && styles.promptImages,
        )}
      >
        {images ? children : <UserMessageFold>{children}</UserMessageFold>}
      </div>
    );
  });
}
