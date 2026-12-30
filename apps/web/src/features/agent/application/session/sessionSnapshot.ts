import type { Block, Delivery, Item } from "@flame/runtime-client/wire";
import type { ContentBlock, BlockStatus } from "@/features/agent/public/contentBlock";
import {
  EMPTY_AGENT_SESSION_VIEW,
  type AgentSessionView,
  type Message,
  type ToolCall,
} from "@/features/agent/public/sessionView";
import type { AgentSessionSnapshot } from "@/features/agent/application/runtimeGateway";
import { projectToolCall } from "./toolProjection";

function messageBlocks(
  blocks: Block[],
  media: AgentSessionSnapshot["media"],
  itemId: string,
  status: BlockStatus,
  assistant?: Item,
): ContentBlock[] {
  return blocks.map((block, index): ContentBlock => {
    switch (block.kind) {
      case "text":
        return {
          kind: "text",
          text: block.text,
          status,
          itemId,
          assistant: assistant && {
            sessionId: assistant.sessionId,
            historyId: assistant.historyId,
            runId: assistant.runId,
            itemId,
            block: index,
          },
        };
      case "excerpt":
        return { kind: "text", text: block.text, status, itemId };
      case "link":
        return { kind: "reference", label: block.label, text: block.url, itemId };
      case "image":
      case "attachment": {
        const part = media.get(block.content.ref);
        if (!part) throw new Error("message attachment is missing");
        return { ...part, itemId };
      }
      case "restricted":
        return { kind: "restricted", part: "reference", itemId };
    }
  });
}

function userMessage(delivery: Delivery, blocks: ContentBlock[], runId: string | null): Message {
  const { userItemId, acceptedAt, rootRunId, origin, disposition } = delivery;
  return {
    id: userItemId,
    role: "user",
    createdAt: acceptedAt,
    runId,
    inputOrigin: origin,
    blocks,
    ...(origin !== "opening"
      ? {
          steer: {
            runId: rootRunId,
            receipt: "accepted",
            reason: delivery.reason,
            ...(disposition !== "pending" ? { application: disposition } : {}),
          },
        }
      : {}),
  };
}

// A preview and the committed Item must share a row to keep active controls mounted.
export function assistantTurn(
  itemId: string,
  runId: string,
  blocks: ContentBlock[],
  phase: Message["phase"] = "commentary",
): Message {
  return { id: `turn:${itemId}`, role: "assistant", runId, phase, blocks };
}

export function projectAgentSessionSnapshot(snapshot: AgentSessionSnapshot): AgentSessionView {
  const messages: Message[] = [];
  const toolCalls: Record<string, ToolCall> = {};
  const commands = new Map<string, string>();
  const openTurns = new Map<string, Message>();
  function assistant(item: Item, blocks: ContentBlock[], phase: Message["phase"] = "commentary") {
    const turn = phase === "commentary" ? openTurns.get(item.runId) : undefined;
    const finishedAt = item.finishedAt && Date.parse(item.finishedAt);
    if (turn) {
      turn.blocks.push(...blocks);
      turn.evidence = undefined;
      if (finishedAt) turn.finishedAt = Math.max(turn.finishedAt ?? 0, finishedAt);
      return;
    }
    const message: Message = {
      ...assistantTurn(item.id, item.runId, blocks, phase),
      evidence:
        item.kind === "assistant"
          ? { id: item.id, historyId: item.historyId, evidenceDigest: item.evidenceDigest }
          : undefined,
      createdAt: item.createdAt,
      ...(finishedAt ? { finishedAt } : {}),
    };
    messages.push(message);
    if (phase === "commentary") {
      openTurns.set(item.runId, message);
    } else {
      openTurns.delete(item.runId);
    }
  }
  for (const item of snapshot.items) {
    const { body, runId, id: itemId } = item;
    const status =
      item.state === "open" ? "running" : item.state === "settled" ? "complete" : "incomplete";
    switch (body.type) {
      case "message": {
        const blocks = messageBlocks(
          body.blocks,
          snapshot.media,
          itemId,
          status,
          item.kind === "assistant" ? item : undefined,
        );
        if (item.kind === "user") {
          if (!body.delivery || body.delivery.userItemId !== itemId) {
            throw new Error("missing user item delivery");
          }
          messages.push(userMessage(body.delivery, blocks, runId));
          openTurns.delete(runId);
        } else {
          assistant(item, blocks, body.phase);
        }
        break;
      }
      case "tool": {
        const call = projectToolCall(item, body, (shellId) => commands.get(shellId));
        if (call.command && call.outputPage?.shellId) {
          commands.set(call.outputPage.shellId, call.command);
        }
        toolCalls[itemId] = call;
        assistant(item, [{ kind: "tool", itemId }]);
        break;
      }
      case "question":
      case "planReview":
        assistant(item, [{ kind: "question", itemId, body }]);
        break;
      case "compaction":
      case "restricted":
        messages.push({
          id: itemId,
          runId,
          role: "system",
          createdAt: item.createdAt,
          ...(item.finishedAt ? { finishedAt: Date.parse(item.finishedAt) } : {}),
          blocks: [
            body.type === "compaction"
              ? { kind: "compaction", summary: body.summary }
              : { kind: "restricted", part: "tool", itemId },
          ],
        });
        openTurns.delete(runId);
        break;
      case "deferred":
        throw new Error("unresolved item body");
    }
  }
  for (const { delivery, blocks } of snapshot.inputs) {
    const content = messageBlocks(blocks, snapshot.media, delivery.userItemId, "complete");
    messages.push(userMessage(delivery, content, null));
  }
  return {
    ...EMPTY_AGENT_SESSION_VIEW,
    session: snapshot.session,
    currentRootId: snapshot.currentRootId,
    annotationCount: snapshot.annotationCount,
    messages,
    toolCalls,
    requests: snapshot.requests,
    runsById: new Map(snapshot.runs.map((run) => [run.id, run])),
    assistantTurnByRunId: Object.fromEntries(
      Array.from(openTurns, ([id, message]) => [id, message.id]),
    ),
    beforeItems: snapshot.beforeItems ?? null,
    start: snapshot.start,
    unresolved: snapshot.unresolved,
    plan: snapshot.plan ?? null,
  };
}
