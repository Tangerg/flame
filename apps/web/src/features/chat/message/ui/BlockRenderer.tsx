import * as stylex from "@stylexjs/stylex";
import { face, leading, type } from "@flame/ui/tokens.stylex";
import { motion } from "motion/react";
import { type ComponentProps, type ReactNode, use } from "react";
import { stepEnter } from "@/lib/motion";
import { type ContentBlock } from "@/features/agent/public/contentBlock";
import { submittedInteraction } from "@/features/agent/public/interactionInput";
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
import { SubagentRow } from "@/features/chat/message/ui/SubagentRow";
import { NarrativeWave } from "@/features/chat/message/ui/NarrativeWave";
import {
  AttachedRows,
  isAttached,
  type AttachedItem,
} from "@/features/chat/message/ui/MessageAttachments";
import { InteractionPreview } from "./InteractionPreview";
import { TranscriptReaders } from "./TranscriptReaders";
import { activityLine, SentMessage } from "@flame/ui";
import type { Translate } from "@/lib/i18n/index";
import { APPROVAL_ITEMS, TRANSCRIPT_MESSAGE_ITEM } from "@/ui/agent/transcript-source";
import { useStepResize } from "@/ui/atoms/use-step-resize";
export type { BlockCtx } from "@/features/chat/message/ui/blockContext";

const styles = stylex.create({
  arrival: { position: "relative" },
  literal: { whiteSpace: "pre-wrap", overflowWrap: "anywhere", lineHeight: leading.body },
});

function renderToolBlock(
  tool: ToolCall | undefined,
  facts: TurnFacts,
  ctx: BlockCtx,
  inlineRenderer: ToolResultRendererSpec | undefined,
) {
  if (!tool) return null;
  const subagents = facts.delegatedRuns[tool.id];
  if (subagents)
    return subagents.map((narrative) => (
      <SubagentRow key={narrative.run.id} subagent={{ ...narrative, call: tool, facts }} />
    ));
  return (
    <ToolCard
      key={tool.id}
      tool={tool}
      inlineRenderer={inlineRenderer}
      expanded={ctx.expandedIds.has(tool.id)}
      onExpandedChange={(expanded) => ctx.onExpandedChange(tool.id, expanded)}
    />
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

    case "question":
      return (
        <QuestionCard
          key={block.itemId}
          body={block.body}
          request={facts.awaiting.get(block.itemId)}
        />
      );

    case "compaction":
      return <CompactionBlock key={key} summary={block.summary} />;

    default:
      return block satisfies never;
  }
}

function ApprovalStep({ pending, children }: { pending: boolean; children: ReactNode }) {
  const surface = useStepResize(pending ? "request" : "activity");
  return <div ref={surface}>{children}</div>;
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
      <ApprovalStep pending>
        <ApprovalCard
          key={unit.approval.id + ":" + unit.approval.answer.condition}
          request={unit.approval}
        />
      </ApprovalStep>
    );
  }
  const toolId = unit.block.kind === "tool" ? unit.block.itemId : undefined;
  const inlineRenderer =
    unit.inlineResult && toolId !== undefined
      ? standaloneResults?.get(toolId)?.renderer
      : undefined;
  const result = renderBlock(unit.block, unit.index, facts, ctx, inlineRenderer);
  return toolId && facts.toolCalls[toolId]?.approvalDecision ? (
    <ApprovalStep pending={false}>{result}</ApprovalStep>
  ) : (
    result
  );
}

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

function TranscriptPrompt({
  rowKey,
  ...body
}: ComponentProps<typeof SentMessage.Body> & { rowKey: string }) {
  const prompts = use(TranscriptReaders)?.expandedPrompts;
  return (
    <SentMessage.Body
      {...body}
      defaultExpanded={prompts?.has(rowKey) ?? false}
      onExpandedChange={(expanded) => {
        if (expanded) prompts?.add(rowKey);
        else prompts?.delete(rowKey);
      }}
    />
  );
}

export function renderMessageBlocks(
  { message, facts }: Pick<TranscriptRow, "message" | "facts">,
  ctx: BlockCtx,
  standaloneToolResult: StandaloneToolResultFor,
  answerFollows: boolean,
  {
    t,
    retainedActivity,
    retainActivity,
  }: {
    t: Translate;
    retainedActivity: ReadonlySet<string>;
    retainActivity(anchor: string): void;
  },
) {
  const rowKey = messageRowKey(message);
  if (message.role === "system")
    return message.blocks.map((block, index) => renderBlock(block, index, facts, ctx));

  const user = message.role === "user";
  const submission = submittedInteraction(message);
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
      message.role === "assistant" && unit.kind === "block" && unit.block.kind === "text";
    const opensReply = inlineReply && !previous;
    // Approval controls, the focus they hand back to the settled row, and a row that
    // leads to a page hold no reader state, so they must not keep the process from folding.
    const activity =
      unit.kind === "toolGroup" ||
      (unit.kind === "block" &&
        !unit.approval &&
        unit.block.kind === "tool" &&
        !standaloneResults.has(unit.block.itemId) &&
        !facts.delegatedRuns[unit.block.itemId]);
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
                  !event.target.hasAttribute(APPROVAL_ITEMS)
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
        {submission ? (
          <div
            data-slot="message-text"
            {...{ [TRANSCRIPT_MESSAGE_ITEM]: submission.itemId }}
            {...stylex.props(styles.literal, type.code, face.mono)}
          >
            {submission.text}
          </div>
        ) : attached.length > 0 ? (
          <AttachedRows items={attached} />
        ) : (
          renderUnit(message.id, unit, facts, ctx, standaloneResults)
        )}
      </motion.div>
    );
  });
  if (!user || rendered.length === 0) return rendered;
  return [
    <TranscriptPrompt
      key={rowKey}
      rowKey={rowKey}
      labels={{
        unfold: t(submission ? "message.user.original" : "message.user.unfold"),
        fold: t(submission ? "message.user.summary" : "message.user.fold"),
      }}
      preview={
        submission && <InteractionPreview action={submission.action} payload={submission.payload} />
      }
    >
      {rendered}
    </TranscriptPrompt>,
  ];
}
