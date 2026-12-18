import { type AgentItem } from "@/features/agent/public/events";
import { type AgentFoldSource } from "@/features/agent/application/fold/source";
import { type BlockStatus, type ContentBlock } from "@/features/agent/public/contentBlock";
import {
  type AgentSessionView,
  type Message,
  type ToolCall,
} from "@/features/agent/public/sessionView";
import {
  contentText,
  projectToolCall,
  mapQuestion,
  mapQuestionAnswers,
  messageContentBlocks,
} from "@/features/agent/application/fold/projections";
function mutateMessage(
  state: AgentSessionView,
  id: string,
  fn: (m: Message) => Message,
): AgentSessionView {
  return { ...state, messages: state.messages.map((m) => (m.id === id ? fn(m) : m)) };
}

function turnId(itemId: string) {
  return `turn:${itemId}`;
}

function ensureTurn(
  state: AgentSessionView,
  runId: string,
  itemId: string,
  createdAt?: string,
): { state: AgentSessionView; id: string } {
  const assistantTurnMessageId = state.assistantTurnByRunId[runId];
  const open =
    assistantTurnMessageId &&
    state.messages.some((message) => message.id === assistantTurnMessageId)
      ? assistantTurnMessageId
      : null;
  if (open) return { state, id: open };
  const id = turnId(itemId);
  if (state.messages.some((m) => m.id === id)) {
    return {
      state: {
        ...state,
        assistantTurnByRunId: { ...state.assistantTurnByRunId, [runId]: id },
      },
      id,
    };
  }

  const msg: Message = {
    id,
    role: "assistant",
    phase: "commentary",
    createdAt,
    runId,
    blocks: [],
  };
  return {
    state: {
      ...state,
      messages: [...state.messages, msg],
      assistantTurnByRunId: { ...state.assistantTurnByRunId, [runId]: id },
    },
    id,
  };
}

export function appendToTurn(
  state: AgentSessionView,
  runId: string,
  itemId: string,
  block: ContentBlock,
  createdAt?: string,
): AgentSessionView {
  const { state: next, id } = ensureTurn(state, runId, itemId, createdAt);
  return mutateMessage(next, id, (message) => ({
    ...message,
    blocks: [...message.blocks, block],
  }));
}

export function patchRunBlock(
  state: AgentSessionView,
  runId: string,
  match: (block: ContentBlock) => boolean,
  patch: (block: ContentBlock) => ContentBlock,
): AgentSessionView {
  let patched = false;
  const messages = state.messages.map((message) => {
    if (patched || message.runId !== runId || !message.blocks.some(match)) return message;
    patched = true;
    return {
      ...message,
      blocks: message.blocks.map((block) => (match(block) ? patch(block) : block)),
    };
  });
  return patched ? { ...state, messages } : state;
}

function upsertBlock(
  state: AgentSessionView,
  item: { id: string; runId: string; createdAt: string },
  match: (b: ContentBlock) => boolean,
  make: () => ContentBlock,
  patch: (b: ContentBlock) => ContentBlock,
): AgentSessionView {
  if (
    state.messages.some((message) => message.runId === item.runId && message.blocks.some(match))
  ) {
    return patchRunBlock(state, item.runId, match, patch);
  }
  return appendToTurn(state, item.runId, item.id, make(), item.createdAt);
}

export function updateTool(
  state: AgentSessionView,
  runId: string,
  id: string,
  fn: (t: ToolCall) => ToolCall,
): AgentSessionView {
  const existing = state.toolCalls[id];
  if (!existing || existing.runId !== runId) return state;
  return { ...state, toolCalls: { ...state.toolCalls, [id]: fn(existing) } };
}

// A run that is no longer waiting has no open interrupt; the Runtime's Pending
// projection holds them only while their tree is parked.
export function dropRunPendingInterrupts(state: AgentSessionView, runId: string): AgentSessionView {
  if (!state.pendingInterrupts.some((interrupt) => interrupt.runId === runId)) return state;
  return {
    ...state,
    pendingInterrupts: state.pendingInterrupts.filter((interrupt) => interrupt.runId !== runId),
  };
}

type ItemOf<T extends AgentItem["type"]> = Extract<AgentItem, { type: T }>;

export function appendUserMessage(
  state: AgentSessionView,
  item: ItemOf<"userMessage">,
): AgentSessionView {
  const input = {
    inputOrigin: item.inputOrigin,
    runId: item.runId,
    createdAt: item.createdAt,
    blocks: messageContentBlocks(item.input),
    ...(item.inputOrigin === "steer"
      ? { steer: { runId: item.runId, receipt: "accepted" as const } }
      : {}),
  };
  const durable = state.messages.find((message) => message.id === item.id);
  if (durable) {
    const withOwner =
      durable.runId === item.runId
        ? state
        : {
            ...state,
            messages: state.messages.map((message) =>
              message.id === item.id
                ? {
                    ...message,
                    ...input,
                  }
                : message,
            ),
          };
    return closeAssistantTurn(withOwner, item.runId);
  }
  const msg: Message = {
    id: item.id,
    role: "user",
    ...input,
  };
  return closeAssistantTurn({ ...state, messages: [...state.messages, msg] }, item.runId);
}

export function foldAgentMessage(
  state: AgentSessionView,
  item: ItemOf<"agentMessage">,
  status: BlockStatus,
): AgentSessionView {
  const blocks: ContentBlock[] =
    status === "running"
      ? [{ kind: "text", itemId: item.id, text: contentText(item.content), status }]
      : messageContentBlocks(item.content ?? [], status, item.id);
  // Empty terminal Items still need their identity so replay cannot open another turn.
  if (blocks.length === 0) blocks.push({ kind: "text", itemId: item.id, text: "", status });
  if (item.phase === "finalAnswer") return foldFinalMessage(state, item, blocks);
  const owns = (block: ContentBlock) => assistantItemBlock(block, item.id);
  const existing = state.messages.find(
    (message) => message.runId === item.runId && message.blocks.some(owns),
  );
  const turn = existing
    ? { state, id: existing.id }
    : ensureTurn(state, item.runId, item.id, item.createdAt);
  return mutateMessage(turn.state, turn.id, (message) => {
    const first = message.blocks.findIndex(owns);
    const retained = message.blocks.filter((block) => !owns(block));
    retained.splice(first < 0 ? retained.length : first, 0, ...blocks);
    return { ...message, blocks: retained };
  });
}

function assistantItemBlock(block: ContentBlock, itemId: string): boolean {
  return (
    (block.kind === "text" || block.kind === "image" || block.kind === "reference") &&
    block.itemId === itemId
  );
}

function foldFinalMessage(
  state: AgentSessionView,
  item: ItemOf<"agentMessage">,
  blocks: ContentBlock[],
): AgentSessionView {
  // Keep the live row and its measured height when only the phase changes.
  // A mixed turn keeps its own key when the answer splits off.
  const id = turnId(item.id);
  const shared = state.messages.some((message) =>
    message.id === id && message.blocks.some((block) => !assistantItemBlock(block, item.id)),
  );
  const finalId = shared ? `final:${item.id}` : id;

  let foundFinal = false;
  const messages: Message[] = [];
  for (const message of state.messages) {
    if (message.id === finalId) {
      foundFinal = true;
      messages.push({ ...message, phase: "finalAnswer", blocks });
      continue;
    }
    if (message.runId !== item.runId) {
      messages.push(message);
      continue;
    }
    const retained = message.blocks.filter((candidate) => !assistantItemBlock(candidate, item.id));
    if (retained.length === message.blocks.length) {
      messages.push(message);
    } else if (retained.length > 0) {
      messages.push({ ...message, phase: "commentary", blocks: retained });
    }
  }

  if (!foundFinal) {
    messages.push({
      id: finalId,
      role: "assistant",
      phase: "finalAnswer",
      createdAt: item.createdAt,
      runId: item.runId,
      blocks,
    });
  }
  return closeAssistantTurn({ ...state, messages }, item.runId);
}

export function foldReasoning(
  state: AgentSessionView,
  item: ItemOf<"reasoning">,
  status: BlockStatus,
): AgentSessionView {
  const text = item.text ?? "";
  return upsertBlock(
    state,
    item,
    (b) => b.kind === "reasoning" && b.itemId === item.id,
    () => ({ kind: "reasoning", itemId: item.id, text, status, startedAt: item.createdAt }),
    (b) => (b.kind === "reasoning" ? { ...b, text: text || b.text, status } : b),
  );
}

export function foldQuestion(
  state: AgentSessionView,
  item: ItemOf<"question">,
  status: BlockStatus,
): AgentSessionView {
  const questions = mapQuestion(item.question);
  const answers = mapQuestionAnswers(item.question);
  return upsertBlock(
    state,
    item,
    (b) => b.kind === "question" && b.itemId === item.id,
    () => ({
      kind: "question",
      status,
      itemId: item.id,
      questions,
      answered: answers !== undefined,
      answers,
    }),
    (b) =>
      b.kind === "question"
        ? {
            ...b,
            status,
            questions,
            answered: answers !== undefined,
            answers,
          }
        : b,
  );
}

export function foldCompaction(
  state: AgentSessionView,
  item: ItemOf<"compaction">,
): AgentSessionView {
  const block: ContentBlock = {
    kind: "compaction",
    summary: item.summary,
    droppedMessages: item.droppedMessages,
  };
  if (state.messages.some((m) => m.id === item.id)) {
    return mutateMessage(state, item.id, (m) => ({ ...m, blocks: [block] }));
  }
  const msg: Message = {
    id: item.id,
    role: "system",
    createdAt: item.createdAt,
    runId: item.runId,
    blocks: [block],
  };
  return { ...state, messages: [...state.messages, msg] };
}

export function writeToolCall(
  state: AgentSessionView,
  item: ItemOf<"toolCall">,
  source: AgentFoldSource,
): AgentSessionView {
  const tool = projectToolCall(item, state.toolCalls[item.id], source);
  return { ...state, toolCalls: { ...state.toolCalls, [item.id]: tool } };
}

function closeAssistantTurn(state: AgentSessionView, runId: string): AgentSessionView {
  if (!(runId in state.assistantTurnByRunId)) return state;
  const assistantTurnByRunId = { ...state.assistantTurnByRunId };
  delete assistantTurnByRunId[runId];
  return { ...state, assistantTurnByRunId };
}
