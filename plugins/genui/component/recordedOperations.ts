import type { SessionComponentContext } from "@flame/component-sdk";
import { readToolResult } from "@flame/runtime-client";
import { earlierItems } from "./recordedItems";
import { isJSONObject } from "@frame/sdk/json";
import {
  OPERATIONS_TOOL,
  operationRecord,
  type Operation,
} from "../contracts/operations";

/**
 * An event name is only a reference. Its route comes from this installation's
 * committed Tool output before the originating message, never the model.
 */
export async function recordedOperations(
  context: SessionComponentContext,
  ids: ReadonlySet<string>,
  signal: AbortSignal,
): Promise<Map<string, Operation> | undefined> {
  const found = new Map<string, Operation>();
  for await (const body of earlierItems(context, "tool", signal)) {
    if (
      body.type !== "tool" ||
      body.problem ||
      body.tool.origin !== "plugin" ||
      body.tool.installationId !== context.component.installationId ||
      body.tool.name !== OPERATIONS_TOOL
    ) {
      continue;
    }
    const details = await readToolResult(context.runtime, body, signal);
    if (!isJSONObject(details) || !Object.hasOwn(details, "operation")) {
      continue;
    }
    const operation = operationRecord.parse(details.operation);
    if (!ids.has(operation.id)) continue;
    if (found.has(operation.id)) {
      throw new Error("genui: ambiguous action reference");
    }
    found.set(operation.id, operation);
  }
  if (found.size !== ids.size) return;
  return found;
}
