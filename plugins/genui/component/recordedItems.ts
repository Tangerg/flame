import type { SessionComponentContext } from "@flame/component-sdk";
import type { Content, ItemBody } from "@flame/runtime-client/wire";
import { validateWire } from "@flame/runtime-client/validation";
import { RpcProtocolError } from "@flame/runtime-client";
import { parseJSON } from "@frame/sdk/json";

async function jsonContent(
  context: SessionComponentContext,
  content: Content,
  signal: AbortSignal,
) {
  const bytes = await context.runtime.content.read(content, signal);
  return parseJSON(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
}

export async function toolDetails(
  context: SessionComponentContext,
  body: Extract<ItemBody, { type: "tool" }>,
  signal: AbortSignal,
) {
  return body.resultRef
    ? jsonContent(context, body.resultRef, signal)
    : body.structured;
}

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
    let body = item.body;
    if (body.type === "deferred") {
      const raw = await jsonContent(context, body.content, signal);
      const errors = validateWire("ItemBody", raw);
      if (errors.length) throw new RpcProtocolError("deferred item", errors);
      body = raw as ItemBody;
      if (body.type === "deferred") {
        throw new Error("genui: unresolved item body");
      }
    }
    yield body;
  }
}
