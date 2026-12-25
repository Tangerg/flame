import type {
  Block,
  Request,
  Item,
  Resolution,
  AnswerSet,
  Delivery,
} from "@flame/runtime-client/wire";
import type { ContentBlock, BlockStatus, QuestionItem } from "@/features/agent/public/contentBlock";
import {
  EMPTY_AGENT_SESSION_VIEW,
  type AgentSessionView,
  type Message,
  type ToolCall,
} from "@/features/agent/public/sessionView";
import type {
  AgentHistoryPage,
  AgentSessionSnapshot,
} from "@/features/agent/application/runtimeGateway";
import { projectToolCall } from "./toolProjection";

function messageBlocks(
  blocks: Block[],
  media: AgentHistoryPage["media"],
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
        return { kind: "restricted", reason: block.reason, itemId };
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

function historicalAnswers(decision: Resolution): string[][] {
  if (!decision.values?.length) return [[decision.reason ?? decision.decision]];
  return decision.values.map((value) => [
    ...(value.choiceIds ?? []),
    ...[value.choiceId, value.text, value.boolean, value.integer, value.customText]
      .filter((v) => v !== undefined)
      .map(String),
  ]);
}

function prompts(prompt: string, request: Request | undefined): QuestionItem[] {
  if (request?.kind === "planReview")
    return [
      {
        type: "choice",
        planReview: true,
        prompt: [prompt, ...request.options.plan.steps.map((step) => step.description)].join("\n"),
        header: "",
        multiple: false,
        allowCustom: false,
        options: request.options.allowed.map((id) => ({ id, label: id, description: "" })),
      },
    ];
  if (request?.kind !== "question") return [{ type: "text", prompt, header: "" }];
  return request.options.fields.map((field) => {
    const base = { field, header: field.description ?? "", prompt: field.label };
    if (field.kind === "boolean")
      return {
        ...base,
        type: "choice",
        multiple: false,
        allowCustom: false,
        options: ["true", "false"].map((id) => ({ id, label: id, description: "" })),
      };
    if (field.kind === "single" || field.kind === "multi")
      return {
        ...base,
        type: "choice",
        options: (field.choices ?? []).map((choice) => ({
          ...choice,
          description: choice.description ?? "",
        })),
        multiple: field.kind === "multi",
        allowCustom: field.allowCustom ?? false,
      };
    return { ...base, type: "text" };
  });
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

export function projectHistory(
  page: AgentHistoryPage,
  openSet: AnswerSet | null,
): AgentSessionView {
  const messages: Message[] = [];
  const toolCalls: Record<string, ToolCall> = {};
  const commands = new Map<string, string>();
  const openTurns = new Map<string, Message>();
  const pending = new Map(openSet?.requests.map((request) => [request.itemId, request]));
  function assistant(item: Item, blocks: ContentBlock[], phase: Message["phase"] = "commentary") {
    const turn = phase === "commentary" ? openTurns.get(item.runId) : undefined;
    if (turn) {
      turn.blocks.push(...blocks);
      turn.evidence = undefined;
      return;
    }
    const message: Message = {
      ...assistantTurn(item.id, item.runId, blocks, phase),
      evidence:
        item.kind === "assistant"
          ? { id: item.id, historyId: item.historyId, evidenceDigest: item.evidenceDigest }
          : undefined,
      createdAt: item.createdAt,
    };
    messages.push(message);
    if (phase === "commentary") openTurns.set(item.runId, message);
    else openTurns.delete(item.runId);
  }
  for (const item of page.items) {
    const { body, runId, id: itemId } = item;
    const status =
      item.state === "open" ? "running" : item.state === "settled" ? "complete" : "incomplete";
    switch (body.type) {
      case "message": {
        const blocks = messageBlocks(
          body.blocks,
          page.media,
          itemId,
          status,
          item.kind === "assistant" ? item : undefined,
        );
        if (item.kind === "user") {
          if (!body.delivery || body.delivery.userItemId !== itemId)
            throw new Error("missing user item delivery");
          messages.push(userMessage(body.delivery, blocks, runId));
          openTurns.delete(runId);
        } else {
          if (body.summary)
            blocks.unshift({
              kind: "reasoning",
              itemId,
              text: body.summary,
              status,
              startedAt: item.createdAt,
            });
          assistant(item, blocks, body.phase);
        }
        break;
      }
      case "tool": {
        const call = projectToolCall(item, body, (shellId) => commands.get(shellId));
        if (call.command && call.outputPage?.shellId)
          commands.set(call.outputPage.shellId, call.command);
        toolCalls[itemId] = call;
        assistant(item, [{ kind: "tool", itemId }]);
        break;
      }
      case "prompt": {
        const request = pending.get(itemId);
        const decision = body.decisions.findLast((value) => value.resolvedBy === "owner");
        const answers = decision && historicalAnswers(decision);
        assistant(item, [
          {
            kind: "question",
            itemId,
            status,
            questions: prompts(body.prompt, request),
            answered: !!decision,
            answers,
          },
        ]);
        break;
      }
      case "notice":
      case "compaction":
      case "restricted":
        messages.push({
          id: itemId,
          runId,
          role: "system",
          createdAt: item.createdAt,
          blocks: [
            body.type === "compaction"
              ? { kind: "compaction", summary: body.summary ?? body.reason }
              : body.type === "restricted"
                ? { kind: "restricted", reason: body.reason, itemId }
                : { kind: "text", text: body.message, itemId, status },
          ],
        });
        openTurns.delete(runId);
        break;
      case "deferred":
        throw new Error("unresolved item body");
    }
  }
  return {
    ...EMPTY_AGENT_SESSION_VIEW,
    messages,
    toolCalls,
    openSet,
    runsById: new Map(page.runs.map((run) => [run.id, run])),
    assistantTurnByRunId: Object.fromEntries(
      Array.from(openTurns, ([id, message]) => [id, message.id]),
    ),
    beforeItems: page.beforeItems ?? null,
  };
}

export function projectAgentSessionSnapshot(snapshot: AgentSessionSnapshot): AgentSessionView {
  const view = projectHistory(snapshot, snapshot.openSet);
  for (const { delivery, blocks } of snapshot.inputs ?? []) {
    if (!view.messages.some((message) => message.id === delivery.userItemId))
      view.messages.push(
        userMessage(
          delivery,
          messageBlocks(blocks, snapshot.media, delivery.userItemId, "complete"),
          null,
        ),
      );
  }
  return {
    ...view,
    historyId: snapshot.historyId,
    start: snapshot.start,
    unresolved: snapshot.unresolved,
    plan: snapshot.plan ?? null,
  };
}
