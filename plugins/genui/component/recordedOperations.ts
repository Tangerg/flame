import type { SessionComponentContext } from "@flame/component-sdk";
import { earlierItems, toolDetails } from "./recordedItems";
import { isJSONObject } from "@frame/sdk/json";
import {
  OPERATIONS_TOOL,
  operationRecord,
  type Operation,
} from "../contracts/operations";

// An event name is only a reference. Its route comes from this installation's
// committed Tool output before the originating message, never the model.
export async function recordedOperations(
  context: SessionComponentContext,
  ids: ReadonlySet<string>,
  signal: AbortSignal,
): Promise<Map<string, Operation>> {
  const found = new Map<string, Operation>();
  const serverId = `installation:${context.component.installationId}:genui`;
  for await (const body of earlierItems(context, "tool", signal)) {
    if (
      body.type !== "tool" ||
      body.problem ||
      body.tool.origin !== "mcp" ||
      body.tool.serverId !== serverId ||
      !body.tool.fingerprint ||
      body.tool.name !== OPERATIONS_TOOL
    )
      continue;
    const details = await toolDetails(context, body, signal);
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
