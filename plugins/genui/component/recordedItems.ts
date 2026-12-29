import type { SessionComponentContext } from "@flame/component-sdk";
import { readItemBody } from "@flame/runtime-client";

/**
 * The captured message bounds both image references and operation evidence.
 * Never resolve a reference from a later item, another run, or a live draft.
 */
export async function* earlierItems(
  context: SessionComponentContext,
  kind: "user" | "assistant" | "tool",
  signal: AbortSignal,
) {
  const { message, runtime } = context;
  if (message?.role !== "assistant" || !message.runId) {
    throw new Error("genui: an assistant message is required");
  }
  const { sessionId, historyId, runId, itemId } = message;
  const history = { sessionId, historyId };
  const origin = await runtime.items.get({ ...history, itemId }, signal);
  if (
    origin.id !== itemId ||
    origin.sessionId !== sessionId ||
    origin.historyId !== historyId ||
    origin.runId !== runId ||
    origin.kind !== "assistant" ||
    origin.state !== "settled" ||
    origin.body.type === "restricted"
  ) {
    return;
  }
  for await (const item of runtime.items.list(
    { ...history, runId, kind: [kind], includeChildren: false, order: "desc" },
    signal,
  )) {
    if (
      item.sessionId !== sessionId ||
      item.historyId !== historyId ||
      item.runId !== runId ||
      item.kind !== kind ||
      item.state !== "settled" ||
      BigInt(item.ordinal) >= BigInt(origin.ordinal)
    ) {
      continue;
    }
    yield await readItemBody(runtime, item.body, signal);
  }
}
