import { useEffect } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import { isJSONObject } from "@frame/sdk/json";
import { METHODS } from "./methods";
import type { Operations } from "./operations";
import type { Origin } from "./originFields";
import { NEW } from "./sessions";

type Message = string | { text: string; pending?: string; origin?: Origin };
type Messages = Readonly<Record<string, Message>>;

function parseMessages(kept: unknown): Messages | undefined {
  if (!isJSONObject(kept)) return;
  const messages: Record<string, Message> = {};
  for (const [place, value] of Object.entries(kept)) {
    if (typeof value === "string") {
      messages[place] = value;
    } else if (isJSONObject(value) && typeof value.text === "string") {
      const { text, pending, origin } = value;
      messages[place] = {
        text,
        ...(typeof pending === "string" && { pending }),
        ...(place === NEW &&
          isJSONObject(origin) &&
          typeof origin.cwd === "string" && {
            origin: {
              cwd: origin.cwd,
              agentId:
                typeof origin.agentId === "string" ? origin.agentId : undefined,
            },
          }),
      };
    }
  }
  return messages;
}

function without(messages: Messages | undefined, place: string) {
  if (!messages?.[place]) return messages;
  const { [place]: _, ...others } = messages;
  return Object.keys(others).length ? others : undefined;
}

export function useMessages(context: WorkbenchContext, operations: Operations) {
  const [messages, setMessages, issue] = useKeptState(
    context,
    "messages",
    parseMessages,
  );
  useEffect(() => {
    if (!messages || context.signal.aborted) return;
    const stop: Array<() => void> = [];
    for (const [id, message] of Object.entries(messages)) {
      if (id === NEW || typeof message === "string" || !message.pending) {
        continue;
      }
      const key = message.pending;
      stop.push(
        operations.observeRecovery(METHODS.prompt, key, (result) => {
          setMessages((current) => {
            const draft = current?.[id];
            if (!draft || typeof draft === "string" || draft.pending !== key) {
              return current;
            }
            if (result.type === "confirmed" && result.output.id === id) {
              return without(current, id);
            }
            return { ...current, [id]: draft.text };
          });
        }),
      );
    }
    return () => stop.forEach((unsubscribe) => unsubscribe());
  }, [context, operations, messages, setMessages]);
  return {
    issue,
    has: (place: string) => !!messages?.[place],
    at(place: string) {
      const draft = messages?.[place];
      const text = typeof draft === "string" ? draft : (draft?.text ?? "");
      const origin = typeof draft === "string" ? undefined : draft?.origin;
      return {
        text,
        origin,
        edit(value: string, destination?: Origin) {
          setMessages((current) =>
            value
              ? {
                  ...current,
                  [place]: destination
                    ? { text: value, origin: destination }
                    : value,
                }
              : without(current, place),
          );
        },
        waiting(pending: string) {
          setMessages((current) =>
            text && current?.[place] === draft
              ? { ...current, [place]: { text, pending, origin } }
              : current,
          );
        },
        confirmed(key?: string, created?: string) {
          setMessages((current) => {
            const message = current?.[place];
            if (!current || !message) return current;
            const pending =
              typeof message === "string" ? undefined : message.pending;
            const sent =
              key === undefined ? message === draft : pending === key;
            if (sent) return without(current, place);
            if (created && !current[created] && !pending) {
              return {
                ...without(current, place),
                [created]: typeof message === "string" ? message : message.text,
              };
            }
            return current;
          });
        },
      };
    },
  };
}

export type MessageDraft = ReturnType<ReturnType<typeof useMessages>["at"]>;
