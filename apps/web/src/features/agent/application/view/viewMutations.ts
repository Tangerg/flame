import { localUserMessage } from "./optimisticUserMessage";
import type { AgentSessionMaterialRead } from "@/features/agent/application/runtimeGateway";
import { openingMessageId } from "./optimisticMessageIdentity";
import { replaceEqualDeep } from "@tanstack/react-query";
import type { AgentSessionView, Message } from "@/features/agent/public/sessionView";
function assertSteerOwner(message: Message, runId: string): void {
  if (
    message.role !== "user" ||
    (message.runId !== null && message.runId !== runId) ||
    (message.steer && message.steer.runId !== runId)
  ) {
    throw new Error("agent.steer.itemOwnerMismatch");
  }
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

/**
 * Carry the row a sent message occupied and any input still on its way. Only an
 * opening tied to this command may take its row, even when history arrives first.
 */
export function projectLocalMessages(
  previous: AgentSessionView | undefined,
  authoritative: AgentSessionView,
  { recorded, publishedOpenings, unresolvedOpenings }: AgentSessionMaterialRead,
): AgentSessionView {
  const local = previous?.messages.filter(({ localId }) => localId !== undefined) ?? [];
  if (!local.length && !unresolvedOpenings.length) return authoritative;

  const historyId = authoritative.session?.historyId;
  const sameHistory = previous?.session?.historyId === historyId;
  const published = new Set(authoritative.messages.map(({ id }) => id));
  const openings = new Map<string, string | null>();
  for (const [key, itemId] of publishedOpenings) {
    if (published.has(itemId)) openings.set(openingMessageId(key), itemId);
  }
  for (const { operation, idempotencyKey, admission } of recorded) {
    if (operation !== "start") continue;
    const id = openingMessageId(idempotencyKey);
    if (admission.status === "retired" || admission.historyId !== historyId) {
      openings.set(id, null);
    } else if (admission.userItemId) {
      openings.set(id, admission.userItemId);
    }
  }

  // Only its receipt tells that an input just taken in is one still on its way from here.
  const known = new Set(previous?.messages.map(({ id }) => id));
  const sendingTo = new Set(
    local.map(({ steer }) => steer?.delivery === "pending" && !steer.receipt && steer.runId),
  );
  const isUnclaimed = ({ id, runId, steer }: Message) =>
    sameHistory &&
    steer !== undefined &&
    runId === null &&
    sendingTo.has(steer.runId) &&
    !known.has(id);
  const rows = new Map<string, string | undefined>();
  const pending: Message[] = [];
  for (const message of local) {
    const opening = openings.get(message.id);
    if (opening === null) continue;
    const id = opening ?? message.id;
    if (sameHistory && published.has(id)) {
      rows.set(id, message.localId);
    } else if (message.steer) {
      const { delivery, receipt, application, runId } = message.steer;
      // A Run that goes on lists all it was given, unless it was read before.
      const isNewer =
        receipt === "accepted" &&
        !application &&
        authoritative.runsById.get(runId)?.finishedAt === null;
      if (delivery && !receipt) {
        pending.push(message);
      } else if (sameHistory && (receipt === "retired" || isNewer)) {
        pending.push(message);
      }
    } else if (message.runId === null && sameHistory) {
      pending.push(opening ? { ...message, id } : message);
    }
  }
  for (const command of unresolvedOpenings) {
    if (command.operation !== "start") continue;
    const id = openingMessageId(command.idempotencyKey);
    if (openings.has(id) || pending.some((message) => message.id === id)) continue;
    pending.push({ ...localUserMessage(id, command.input), createdAt: undefined });
  }
  return {
    ...authoritative,
    messages: [
      ...authoritative.messages
        .filter((message) => !isUnclaimed(message))
        .map((message) =>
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
