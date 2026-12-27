import type { RecordedRunCommand } from "@/features/agent/application/runtimeGateway";
import { openingMessageId } from "./optimisticMessageIdentity";
import { replaceEqualDeep } from "@tanstack/react-query";
import { type AgentSessionView, type Message } from "@/features/agent/public/sessionView";
function assertSteerOwner(message: Message, runId: string): void {
  if (
    message.role !== "user" ||
    (message.runId !== null && message.runId !== runId) ||
    (message.steer && message.steer.runId !== runId)
  )
    throw new Error("agent.steer.itemOwnerMismatch");
}

function projectSteerReceipt(
  view: AgentSessionView,
  messageId: string,
  steer: Required<Pick<NonNullable<Message["steer"]>, "runId" | "receipt">>,
): AgentSessionView {
  const message = view.messages.find((current) => current.id === messageId);
  if (!message) return view;
  assertSteerOwner(message, steer.runId);
  return {
    ...view,
    messages: view.messages.map((current) =>
      current === message
        ? { ...current, steer: { ...current.steer, ...steer, delivery: undefined } }
        : current,
    ),
  };
}

export function projectSteerDelivery(
  view: AgentSessionView,
  messageId: string,
  command: Pick<NonNullable<Message["steer"]>, "runId" | "delivery">,
): AgentSessionView {
  const message = view.messages.find((current) => current.id === messageId);
  if (!message) return view;
  assertSteerOwner(message, command.runId);
  return {
    ...view,
    messages: view.messages.map((current) =>
      current === message ? { ...current, steer: { ...current.steer, ...command } } : current,
    ),
  };
}

export function reconcileMessageIdentity(
  view: AgentSessionView,
  fromId: string,
  toId: string,
  steer?: Required<Pick<NonNullable<Message["steer"]>, "runId" | "receipt">>,
): AgentSessionView {
  if (fromId === toId) return steer ? projectSteerReceipt(view, toId, steer) : view;
  const has = (id: string) => view.messages.some((message) => message.id === id);
  if (!has(fromId) && !(steer && has(toId))) return view;
  const targetExists = has(toId);
  const source = view.messages.find((message) => message.id === fromId);
  const target = view.messages.find((message) => message.id === toId);
  const association = steer ?? source?.steer;
  if (association && source) assertSteerOwner(source, association.runId);
  if (association && target) assertSteerOwner(target, association.runId);
  return {
    ...view,
    messages: targetExists
      ? view.messages
          .filter((message) => message.id !== fromId)
          .map((message) =>
            message.id === toId
              ? {
                  ...message,
                  localId: source?.localId ?? message.localId,
                  ...(association && {
                    steer: {
                      ...association,
                      ...message.steer,
                      ...(steer ? { ...steer, delivery: undefined } : {}),
                    },
                  }),
                }
              : message,
          )
      : view.messages.map((message) =>
          message.id === fromId
            ? {
                ...message,
                id: toId,
                ...(steer ? { steer: { ...message.steer, ...steer, delivery: undefined } } : {}),
              }
            : message,
        ),
    assistantTurnByRunId: Object.fromEntries(
      Object.entries(view.assistantTurnByRunId).map(([runId, messageId]) => [
        runId,
        messageId === fromId ? toId : messageId,
      ]),
    ),
  };
}

// The Runtime's view knows neither the row a sent message was drawn in nor a message still on
// its way, so both carry over from the view it replaces.
export function retainLocalMessages(
  previous: AgentSessionView,
  authoritative: AgentSessionView,
  recorded: readonly RecordedRunCommand[],
): AgentSessionView {
  const local = previous.messages.filter(({ localId }) => localId !== undefined);
  if (local.length === 0) return authoritative;
  const published = new Set(authoritative.messages.map(({ id }) => id));
  const openings = new Map(
    recorded
      .filter(({ operation }) => operation === "start")
      .map(({ idempotencyKey, admission }) => [openingMessageId(idempotencyKey), admission]),
  );
  const rows = new Map<string, string | undefined>();
  const pending: Message[] = [];
  for (const message of local) {
    const admission = openings.get(message.id);
    if (admission?.status === "retired") continue;
    const id = admission?.userItemId ?? message.id;
    if (published.has(id)) rows.set(id, message.localId);
    else if (message.steer) {
      if (message.steer.delivery && !message.steer.receipt) pending.push(message);
      else if (
        message.steer.receipt === "retired" &&
        previous.session?.historyId === authoritative.session?.historyId
      )
        pending.push(message);
    } else if (
      message.runId === null &&
      previous.session?.historyId === authoritative.session?.historyId
    ) {
      if (admission) {
        pending.push({ ...message, id });
        continue;
      }
      // The watch can publish an opening message before its receipt names it.
      const opening = authoritative.messages.findLast(
        ({ id, inputOrigin }) =>
          inputOrigin === "opening" && !previous.messages.some((known) => known.id === id),
      );
      if (opening) rows.set(opening.id, message.localId);
      else pending.push(message);
    }
  }
  return {
    ...authoritative,
    messages: [
      ...authoritative.messages.map((message) =>
        rows.has(message.id) ? { ...message, localId: rows.get(message.id) } : message,
      ),
      ...pending,
    ],
  };
}

export function dropMessage(view: AgentSessionView, id: string): AgentSessionView {
  if (!view.messages.some((message) => message.id === id)) return view;
  return {
    ...view,
    messages: view.messages.filter((message) => message.id !== id),
    assistantTurnByRunId: Object.fromEntries(
      Object.entries(view.assistantTurnByRunId).filter(([, messageId]) => messageId !== id),
    ),
  };
}

/** Every row that is another object is drawn and measured anew, so what has not changed stays the same one. */
export function shareUnchanged(previous: AgentSessionView, next: AgentSessionView) {
  const messages = new Map(previous.messages.map((message) => [message.id, message]));
  return {
    ...next,
    messages: next.messages.map((message) => replaceEqualDeep(messages.get(message.id), message)),
    toolCalls: replaceEqualDeep(previous.toolCalls, next.toolCalls),
    runsById: new Map(
      Array.from(next.runsById, ([id, run]) => [
        id,
        replaceEqualDeep(previous.runsById.get(id), run),
      ]),
    ),
  };
}
