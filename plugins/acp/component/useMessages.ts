import { useEffect } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import { isJSONObject } from "@frame/sdk/json";
import { METHODS } from "./methods";
import type { Operations } from "./operations";
import type { Origin } from "./originFields";
import { NEW } from "./sessions";

// A new edit has its own identity even when someone retypes the same text.
interface Message {
  text: string;
  pending?: string;
  origin?: Origin;
}

type Messages = Readonly<Record<string, Message>>;

function readOrigin(value: unknown): Origin | undefined {
  if (!isJSONObject(value) || !isJSONObject(value.folder)) return;
  const { hostPath, workspaceId } = value.folder;
  if (
    typeof hostPath !== "string" ||
    (workspaceId !== undefined && typeof workspaceId !== "string")
  ) {
    return;
  }
  return {
    agentId: typeof value.agentId === "string" ? value.agentId : undefined,
    folder: { hostPath, workspaceId },
  };
}

function parseMessages(kept: unknown): Messages | undefined {
  if (!isJSONObject(kept)) return;
  const messages: Record<string, Message> = {};
  for (const [place, value] of Object.entries(kept)) {
    if (!isJSONObject(value) || typeof value.text !== "string") continue;
    messages[place] = {
      text: value.text,
      pending: typeof value.pending === "string" ? value.pending : undefined,
      origin: place === NEW ? readOrigin(value.origin) : undefined,
    };
  }
  return messages;
}

function without(messages: Messages | undefined, place: string) {
  if (!messages?.[place]) return messages;
  const { [place]: _, ...others } = messages;
  return Object.keys(others).length ? others : undefined;
}

/** Keep drafts by session and settle only the edit sent with each command. */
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
      if (id === NEW || !message.pending) {
        continue;
      }
      const key = message.pending;
      stop.push(
        operations.observeRecovery(METHODS.prompt, key, (result) => {
          setMessages((current) => {
            const draft = current?.[id];
            if (draft?.pending !== key) {
              return current;
            }
            if (result.type === "confirmed" && result.output.id === id) {
              return without(current, id);
            }
            return { ...current, [id]: { text: draft.text } };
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
      return {
        text: draft?.text ?? "",
        origin: draft?.origin,
        edit(text: string, origin?: Origin) {
          setMessages((current) =>
            text
              ? { ...current, [place]: { text, origin } }
              : without(current, place),
          );
        },
        waiting(pending: string) {
          setMessages((current) =>
            draft && current?.[place] === draft
              ? { ...current, [place]: { ...draft, pending } }
              : current,
          );
        },
        confirmed(key?: string, created?: string) {
          setMessages((current) => {
            const message = current?.[place];
            if (!current || !message) return current;
            const sent =
              key === undefined ? message === draft : message.pending === key;
            if (sent) return without(current, place);
            if (created && !current[created] && !message.pending) {
              return {
                ...without(current, place),
                [created]: { text: message.text },
              };
            }
            return current;
          });
        },
      };
    },
  };
}

/** Read and edit a draft, then match confirmation to the message that was sent. */
export type MessageDraft = ReturnType<ReturnType<typeof useMessages>["at"]>;
