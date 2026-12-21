import type { ComponentContext } from "@flame/component-sdk";
import { isJSONObject } from "@frame/sdk/json";
import {
  OPERATIONS_TOOL,
  operationRecord,
  type Operation,
} from "../contracts/operations";

// An event name is only a reference. Its route comes from this installation's
// committed Tool output before the originating message, never the model.
export async function recordedOperations(
  context: ComponentContext,
  ids: ReadonlySet<string>,
): Promise<Map<string, Operation>> {
  const found = new Map<string, Operation>();
  if (!ids.size) return found;
  const { message, runtime, signal } = context;
  if (message?.role !== "assistant" || !message.runId)
    throw new Error("genui: an assistant message is required");
  const { sessionId, historyId, runId, itemId } = message;
  const history = { sessionId, historyId };
  const origin = await runtime.items.get({ ...history, itemId }, signal);
  if (
    origin.runId !== runId ||
    origin.kind !== "assistant" ||
    origin.state !== "settled"
  )
    throw new Error("genui: the originating message is unavailable");

  const serverId = `installation:${context.component.installationId}:genui`;
  for await (const item of runtime.items.list(
    { ...history, runId, kind: ["tool"], order: "desc" },
    signal,
  )) {
    if (
      item.runId !== runId ||
      item.state !== "settled" ||
      BigInt(item.ordinal) >= BigInt(origin.ordinal)
    )
      continue;
    const key = { ...history, itemId: item.id };
    const { body } =
      item.body.type === "deferred"
        ? await runtime.items.get(key, signal)
        : item;
    if (
      body.type !== "tool" ||
      body.problem ||
      body.tool.origin !== "mcp" ||
      body.tool.serverId !== serverId ||
      !body.tool.fingerprint ||
      body.tool.name !== OPERATIONS_TOOL
    )
      continue;
    const details =
      body.structured ??
      (body.resultRef
        ? (await runtime.items.result(key, signal)).structured
        : undefined);
    if (!isJSONObject(details) || !Object.hasOwn(details, "operation"))
      continue;
    const operation = operationRecord.parse(details.operation);
    if (!ids.has(operation.id)) continue;
    if (found.has(operation.id))
      throw new Error("genui: ambiguous action reference");
    found.set(operation.id, operation);
  }
  if (found.size !== ids.size)
    throw new Error("genui: the recorded action is unavailable");
  return found;
}
