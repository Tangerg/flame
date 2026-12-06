import { type ContentBlock } from "@/features/agent/public/contentBlock";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { isQuestionTool } from "@/features/agent/domain/toolCategory";
import { isReadOnlyTool } from "@/features/agent/presentation/toolPresentation";
type Superseded = { superseded: boolean };

export type ToolResultPlacement = "inline" | "standalone";

export type MessageRenderUnit =
  | ({
      kind: "block";
      block: ContentBlock;
      index: number;
      inlineResult?: true;
      settledTool?: ToolCall;
    } & Superseded)
  | ({ kind: "toolGroup"; tools: ToolCall[] } & Superseded)
  | { kind: "wave"; units: MessageRenderUnit[] };

function isProcess(block: ContentBlock): boolean {
  return block.kind === "reasoning" || block.kind === "tool";
}

interface PositionedBlock {
  block: ContentBlock;
  index: number;
}

const EMPTY_DELEGATING: ReadonlySet<string> = new Set();

export function planRenderUnits(
  blocks: ContentBlock[],
  toolCalls: Record<string, ToolCall>,
  awaiting: ReadonlyMap<string, string>,
  answerFollows = false,
  delegating: ReadonlySet<string> = EMPTY_DELEGATING,
  toolResultPlacement?: (tool: ToolCall) => ToolResultPlacement | undefined,
): MessageRenderUnit[] {
  const hasQuestion = blocks.some((block) => block.kind === "question");
  const toolsWithDecisions = new Map<string, ToolCall>();
  for (const block of blocks) {
    const tool = toolOf(block, toolCalls);
    if (tool?.approvalDecision !== undefined) toolsWithDecisions.set(tool.id, tool);
  }
  const approvalOwnedToolCallIds = findApprovalOwnedToolCallIds(
    blocks,
    awaiting,
    toolsWithDecisions,
  );
  const ownedByInterrupt = (tool: ToolCall) =>
    approvalOwnedToolCallIds.has(tool.id) ||
    (hasQuestion && isQuestionTool(tool) && tool.status !== "err" && tool.status !== "denied");
  const answered = answeredAfter(blocks, answerFollows);
  const units: MessageRenderUnit[] = [];
  let wave: PositionedBlock[] = [];

  const flushWave = () => {
    if (wave.length === 0) return;
    const inner = planWithinWave(wave, toolCalls, ownedByInterrupt, answered, delegating);
    const last = wave[wave.length - 1]!;
    if (answered[last.index] && inner.length >= 2 && waveToolCalls(inner, toolCalls).length !== 1)
      units.push({ kind: "wave", units: inner });
    else units.push(...inner);
    wave = [];
  };

  blocks.forEach((block, index) => {
    const settledTool =
      block.kind === "approval" && block.itemId !== undefined
        ? toolsWithDecisions.get(block.itemId)
        : undefined;
    const tool = settledTool ?? toolOf(block, toolCalls);
    const placement =
      tool && (settledTool || !ownedByInterrupt(tool)) ? toolResultPlacement?.(tool) : undefined;
    if (isProcess(block) && !placement) {
      wave.push({ block, index });
      return;
    }
    flushWave();
    units.push({
      kind: "block",
      block,
      index,
      superseded: answered[index]!,
      inlineResult: placement === "inline" ? true : undefined,
      ...(settledTool ? { settledTool } : {}),
    });
  });

  flushWave();
  return units;
}

function answeredAfter(blocks: ContentBlock[], answerFollows: boolean): boolean[] {
  const answered: boolean[] = Array.from({ length: blocks.length }, () => false);
  let seen = answerFollows;
  for (let index = blocks.length - 1; index >= 0; index -= 1) {
    answered[index] = seen;
    const block = blocks[index]!;
    if (block.kind === "text" && block.text.trim() !== "") seen = true;
  }
  return answered;
}

function planWithinWave(
  positioned: readonly PositionedBlock[],
  toolCalls: Record<string, ToolCall>,
  ownedByInterrupt: (tool: ToolCall) => boolean,
  answered: readonly boolean[],
  delegating: ReadonlySet<string>,
): MessageRenderUnit[] {
  const units: MessageRenderUnit[] = [];
  let reads: PositionedBlock[] = [];

  const flushReads = () => {
    if (reads.length >= 2) {
      units.push({
        kind: "toolGroup",
        tools: reads.map((item) => toolOf(item.block, toolCalls)!),
        superseded: answered[reads[reads.length - 1]!.index]!,
      });
    } else {
      for (const item of reads) {
        units.push({
          kind: "block",
          block: item.block,
          index: item.index,
          superseded: answered[item.index]!,
        });
      }
    }
    reads = [];
  };

  for (const item of positioned) {
    const tool = toolOf(item.block, toolCalls);
    if (tool && ownedByInterrupt(tool)) {
      flushReads();
      continue;
    }
    if (tool && isReadOnlyTool(tool) && !delegating.has(tool.id)) {
      reads.push(item);
      continue;
    }
    flushReads();
    units.push({
      kind: "block",
      block: item.block,
      index: item.index,
      superseded: answered[item.index]!,
    });
  }

  flushReads();
  return units;
}

function findApprovalOwnedToolCallIds(
  blocks: readonly ContentBlock[],
  awaiting: ReadonlyMap<string, string>,
  toolsWithDecisions: ReadonlyMap<string, ToolCall>,
): ReadonlySet<string> {
  const ids = new Set<string>();
  for (const block of blocks) {
    if (
      block.kind === "approval" &&
      block.itemId !== undefined &&
      (awaiting.has(block.itemId) || toolsWithDecisions.has(block.itemId))
    ) {
      ids.add(block.itemId);
    }
  }
  return ids;
}

function toolOf(block: ContentBlock, toolCalls: Record<string, ToolCall>): ToolCall | undefined {
  return block.kind === "tool" ? toolCalls[block.itemId] : undefined;
}

export function waveStepCount(units: readonly MessageRenderUnit[]): number {
  let steps = 0;
  for (const unit of units) {
    if (unit.kind === "toolGroup") steps += unit.tools.length;
    else if (unit.kind === "block" && unit.block.kind === "tool") steps += 1;
    else if (unit.kind === "block" && unit.block.kind === "reasoning") steps += 1;
  }
  return steps;
}

export function waveToolCalls(
  units: readonly MessageRenderUnit[],
  toolCalls: Record<string, ToolCall>,
): ToolCall[] {
  const tools: ToolCall[] = [];
  for (const unit of units) {
    if (unit.kind === "toolGroup") {
      tools.push(...unit.tools);
      continue;
    }
    if (unit.kind !== "block" || unit.block.kind !== "tool") continue;
    const tool = toolCalls[unit.block.itemId];
    if (tool) tools.push(tool);
  }
  return tools;
}
