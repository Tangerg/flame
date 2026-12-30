import * as stylex from "@stylexjs/stylex";
import { face, leading, room, space, type } from "@flame/ui/tokens.stylex";
import { themeTransition } from "@flame/ui";
import { AnimatePresence, motion } from "motion/react";
import {
  type ComponentProps,
  type ReactElement,
  type ReactNode,
  type SyntheticEvent,
  use,
} from "react";
import { type ContentBlock } from "@/features/agent/public/contentBlock";
import { submittedInteraction } from "@/features/agent/public/interactionInput";
import { messageRowKey, type Message, type ToolCall } from "@/features/agent/public/sessionView";
import { type TranscriptRow, type TurnFacts } from "@/features/agent/public/conversation";
import {
  planRenderUnits,
  toolActivity,
  type MessageRenderUnit,
  type ToolPlacement,
} from "@/features/agent/public/messagePresentation";
import { quotedTool, type BlockCtx } from "@/features/chat/message/ui/blockContext";
import { MarkdownMessage } from "@/features/chat/message/ui/markdown/MarkdownMessage";
import { CompactionBlock, SettledRequest } from "@/features/chat/message/ui/cards/index";
import {
  ThinkingLine,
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
import { isStep, narratedBlocks } from "@/features/chat/message/application/messageBlockModel";
import { renderUnitKey } from "@/features/chat/message/application/renderUnitKey";
import {
  blockVoice,
  SEAM,
  unitVoice,
  type UnitSeam,
} from "@/features/chat/message/application/renderUnitRhythm";
import { seamStep } from "@/features/chat/message/ui/messageStyles";
import { SubagentRow } from "@/features/chat/message/ui/SubagentRow";
import {
  AttachedRows,
  isAttached,
  type AttachedItem,
} from "@/features/chat/message/ui/MessageAttachments";
import { InteractionPreview } from "./InteractionPreview";
import { SearchableSteps, TranscriptReaders } from "./TranscriptReaders";
import { STEPS_OF } from "./useStepFolds";
import { ActivityFold, activityLine, SentMessage } from "@flame/ui";
import type { Translate } from "@/lib/i18n/index";
import { TRANSCRIPT_MESSAGE_ITEM } from "@/ui/agent/transcript-source";
export type { BlockCtx } from "@/features/chat/message/ui/blockContext";

const styles = stylex.create({
  arrival: { position: "relative" },
  // A positioned block in WebKit paints a selection across the gaps between paragraphs.
  text: {
    position: "relative",
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
  },
  literal: { whiteSpace: "pre-wrap", overflowWrap: "anywhere", lineHeight: leading.body },
  // A figure or a table that does not fit the text uses the free room beside it. The figure
  // stays centered and clear of the rail, and the table keeps its start edge.
  reply: {
    "--figure-room": `calc(100cqi - 2 * ${space.s14})`,
    [room.table]: `calc((100cqi + 100%) / 2 - ${space.s8})`,
  },
});

// The transcript fades at its edge. A row that moves without a layer of its own fades with it.
const arrive = { initial: { top: 4 }, animate: { top: 0 }, transition: themeTransition.slow };

// Between two steps the model is at it for a moment only, most of the time.
const PAUSE = "0.6s";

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
      awaiting={facts.awaiting}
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
        <div
          key={key}
          {...{ [TRANSCRIPT_MESSAGE_ITEM]: block.itemId }}
          {...stylex.props(styles.text)}
        >
          <MarkdownMessage
            scale="message"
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
      return <SettledRequest key={block.itemId} body={block.body} />;

    case "compaction":
      return <CompactionBlock key={key} summary={block.summary} />;

    default:
      return block satisfies never;
  }
}

function renderUnit(
  unit: MessageRenderUnit,
  facts: TurnFacts,
  ctx: BlockCtx,
  standaloneResults: ReadonlyMap<string, StandaloneToolResult>,
  restingSince: number | undefined,
) {
  if (unit.kind === "toolGroup") {
    return (
      <ToolGroup
        tools={unit.tools}
        awaiting={facts.awaiting}
        restingSince={restingSince}
        quoteToolId={quotedTool(ctx)}
        expandedIds={ctx.expandedIds}
        onExpandedChange={ctx.onExpandedChange}
      />
    );
  }
  const { block, index, inlineResult } = unit;
  const inlineRenderer =
    inlineResult && block.kind === "tool"
      ? standaloneResults.get(block.itemId)?.renderer
      : undefined;
  return renderBlock(block, index, facts, ctx, inlineRenderer);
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

/** What a step put out for the reader. It stays in view when the steps go behind their line. */
function isOutput(
  block: ContentBlock,
  facts: TurnFacts,
  standaloneToolResult: StandaloneToolResultFor,
): boolean {
  if (block.kind !== "tool") return isAttached(block);
  const tool = facts.toolCalls[block.itemId];
  return tool !== undefined && standaloneToolResult(tool) !== undefined;
}

/** Whether a row of steps has any that can go behind a line. */
export function foldsSteps(
  { message, facts }: TranscriptRow,
  standaloneToolResult: StandaloneToolResultFor,
): boolean {
  if (message.role === "system") return true;
  return narratedBlocks(message.blocks, facts.toolCalls, standingTool).some(
    (block) => !isOutput(block, facts, standaloneToolResult),
  );
}

/** How far a row stands from the one before, if both tell what the same Run did. */
export function rowSeam(
  previous: TranscriptRow | undefined,
  row: TranscriptRow,
  standaloneToolResult: StandaloneToolResultFor,
): UnitSeam | undefined {
  if (!previous || row.message.runId === null) return undefined;
  if (previous.message.runId !== row.message.runId) return undefined;
  if (previous.message.role === "user" || row.message.role === "user") return undefined;
  const voiceAt = ({ message, facts }: TranscriptRow, position: number) => {
    const block = narratedBlocks(message.blocks, facts.toolCalls, standingTool).at(position);
    return block ? blockVoice(block, isOutput(block, facts, standaloneToolResult)) : "process";
  };
  return SEAM[voiceAt(previous, -1)][voiceAt(row, 0)];
}

/** How a row shows its steps once the Run has answered. */
export interface RowSteps {
  /** It has the line that all steps of the Run go behind. */
  leads: boolean;
  open: boolean;
  /** Opens at once, for a step that is about to be shown. */
  reveal: boolean;
}

interface StepFold {
  steps?: RowSteps;
  label?: string;
  onOpenChange(open: boolean): void;
}

interface RenderedUnit {
  element: ReactElement;
  output: boolean;
}

function Steps({
  runId,
  label,
  steps,
  onOpenChange,
  children,
}: StepFold & { runId?: string; children: ReactNode }) {
  return (
    <ActivityFold
      {...{ [STEPS_OF]: runId }}
      label={label}
      open={steps?.open ?? true}
      reveal={steps?.reveal}
      searchable={use(SearchableSteps)}
      onOpenChange={onOpenChange}
    >
      <AnimatePresence initial={false}>{children}</AnimatePresence>
    </ActivityFold>
  );
}

// A text under way turns out to be the answer only at its end, and the line comes in front of
// steps that are there. None of it may replace what is being read, so every reply is laid out
// this way from the start.
function foldSteps(units: readonly RenderedUnit[], message: Message, fold: StepFold) {
  const runId = isStep(message) ? (message.runId ?? undefined) : undefined;
  const parts: RenderedUnit[][] = [[]];
  let output = false;
  for (const unit of units) {
    if (unit.output !== output) parts.push([]);
    output = unit.output;
    parts.at(-1)!.push(unit);
  }
  return parts.map((part, index) =>
    part[0]?.output ? (
      part.map(({ element }) => element)
    ) : (
      <Steps
        key={`steps:${index}`}
        runId={runId}
        {...fold}
        label={index === 0 ? fold.label : undefined}
      >
        {part.map(({ element }) => element)}
      </Steps>
    ),
  );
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
  {
    t,
    atWork,
    listsSteps,
    visitedSteps,
    visitStep,
    fold,
    room,
  }: {
    t: Translate;
    /** The Run goes on right after this row. */
    atWork: boolean;
    /** Every step has a line of its own. */
    listsSteps: boolean;
    /** Steps that the reader was in while they had a line of their own. */
    visitedSteps: ReadonlySet<string>;
    visitStep(toolId: string): void;
    fold: StepFold;
    /** What sets the first unit off from the row before, if the row itself does not. */
    room?: stylex.StyleXStyles;
  },
) {
  const rowKey = messageRowKey(message);
  const user = message.role === "user";
  const submission = submittedInteraction(message);
  const blocks = user
    ? message.blocks.filter((block) => !isAttached(block))
    : narratedBlocks(message.blocks, facts.toolCalls, standingTool);
  const underWay = blocks.some((block) =>
    block.kind === "text"
      ? block.status === "running"
      : block.kind === "tool" && facts.toolCalls[block.itemId]?.status === "running",
  );
  const goesOn = atWork && !user && message.phase !== "final" && !underWay;
  const since = message.finishedAt ?? (message.createdAt && Date.parse(message.createdAt));
  const restingSince = goesOn && since ? since : undefined;

  const standaloneResults = new Map<string, StandaloneToolResult>();
  for (const block of blocks) {
    if (block.kind !== "tool") continue;
    const tool = facts.toolCalls[block.itemId];
    const result = tool && standaloneToolResult(tool);
    if (result) standaloneResults.set(block.itemId, result);
  }
  const units = planRenderUnits(blocks, facts.toolCalls, (tool): ToolPlacement => {
    const result = standaloneResults.get(tool.id);
    if (result) return result.renderer ? "inline" : "block";
    if (facts.delegatedRuns[tool.id] || toolActivity(tool) === "delegate") return "block";
    // Another step on the line of one that is being read would take it from the reader.
    return listsSteps || visitedSteps.has(tool.id) ? "alone" : "shared";
  });
  const groups = unitGroups(units);
  const rendered = groups.map((group, position): RenderedUnit => {
    const unit = group[0]!;
    const previous = groups[position - 1]?.at(-1);
    const attached = group.flatMap((member) => attachedUnit(member) ?? []);
    const inlineReply =
      message.role === "assistant" && unit.kind === "block" && unit.block.kind === "text";
    // A line of activity writes its words in where it stands, as a reply does.
    const isWritten =
      inlineReply ||
      unit.kind === "toolGroup" ||
      (unit.block.kind === "tool" && !standaloneResults.has(unit.block.itemId));
    const single = unit.kind === "toolGroup" && unit.tools.length === 1 && unit.tools[0]!.id;
    const visit = single
      ? ({ nativeEvent, currentTarget }: SyntheticEvent) => {
          if (nativeEvent.composedPath().includes(currentTarget)) visitStep(single);
        }
      : undefined;
    const goesOnHere = unit === units.at(-1) && unit.kind === "toolGroup" && !unit.alone;
    const element = (
      <motion.div
        key={renderUnitKey(rowKey, unit)}
        {...(isWritten ? {} : arrive)}
        onFocusCapture={visit}
        onPointerDownCapture={visit}
        className={
          stylex.props(
            styles.arrival,
            previous ? seamStep[SEAM[unitVoice(previous)][unitVoice(unit)]] : room,
            inlineReply && [activityLine.text, styles.reply],
          ).className
        }
      >
        {submission ? (
          <div
            {...{ [TRANSCRIPT_MESSAGE_ITEM]: submission.itemId }}
            {...stylex.props(styles.text, styles.literal, type.code, face.mono)}
          >
            {submission.text}
          </div>
        ) : attached.length > 0 ? (
          <AttachedRows items={attached} />
        ) : (
          renderUnit(unit, facts, ctx, standaloneResults, goesOnHere ? restingSince : undefined)
        )}
      </motion.div>
    );
    return {
      element,
      output:
        message.role !== "system" &&
        unit.kind === "block" &&
        isOutput(unit.block, facts, standaloneToolResult),
    };
  });
  const last = units.at(-1);
  if (restingSince !== undefined && !(last?.kind === "toolGroup" && !last.alone)) {
    rendered.push({
      element: (
        <div key="next" {...stylex.props(last ? seamStep[SEAM[unitVoice(last)].process] : room)}>
          <ThinkingLine since={restingSince} delay={last ? PAUSE : "0s"} />
        </div>
      ),
      output: false,
    });
  }
  if (rendered.length === 0) return [];
  if (!user) return foldSteps(rendered, message, fold);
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
      {rendered.map(({ element }) => element)}
    </TranscriptPrompt>,
  ];
}
