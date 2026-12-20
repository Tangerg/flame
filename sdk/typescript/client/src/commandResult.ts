import { canonicalJSON } from "@frame/sdk/json";
import type { WireMethodName } from "@flame/runtime-client/methods";
import {
  PROBLEM_RECOVERY,
  type CommandDecision,
  type CommandLookup,
  type FailureData,
  type InvocationTarget,
  type Receipt,
} from "@flame/runtime-client/wire";
import { isRpcFailure, RpcCancellationError, RpcError, RpcProtocolError } from "./errors";
import { MutationLookupError } from "./mutation";
import type { RpcClient } from "./client";

function mismatch(path: string): never {
  throw new RpcProtocolError("command evidence", [
    { path, detail: "does not prove the original command" },
  ]);
}

export function verifyCommandReceipt(
  receipt: Receipt,
  method: WireMethodName,
  key: string,
  scope: string | undefined,
  binding?: InvocationTarget,
) {
  if (
    !scope ||
    receipt.scope !== scope ||
    receipt.key !== key ||
    receipt.method !== method ||
    !receipt.requestId
  )
    mismatch("receipt");
  if (binding) {
    if (
      !receipt.source ||
      receipt.operation !== binding.operation ||
      canonicalJSON(receipt.source) !== canonicalJSON(binding.source)
    )
      mismatch("receipt.source");
  } else if (receipt.source || receipt.operation !== undefined) {
    mismatch("receipt.operation");
  }
}

function refused(data: FailureData | undefined): never {
  if (!data || data.recorded === false || !isRpcFailure(data)) mismatch("failure");
  throw new RpcError({ ...data, recorded: true });
}

function retired(): never {
  throw new RpcError({
    code: "command_retired",
    recovery: PROBLEM_RECOVERY.command_retired,
    message: "command retired",
    recorded: true,
  });
}

export function decisionValue(decision: CommandDecision): unknown {
  switch (decision.state) {
    case "done":
      return decision.value;
    case "failed":
      return refused(decision.failure);
    case "retired":
      return retired();
    case "pending":
    case "unconfirmed":
      throw new MutationLookupError(decision);
  }
}

// Only an explicit absence permits a caller with the original intent to
// consider another submission. A missing body never means absence.
export async function inspectCommand(
  call: RpcClient["call"],
  method: WireMethodName,
  key: string,
  scope: string,
  signal?: AbortSignal,
  binding?: InvocationTarget,
): Promise<CommandLookup> {
  let result: CommandLookup;
  try {
    result = await call("commands.get", { key }, { signal });
  } catch (error) {
    if (error instanceof RpcCancellationError) throw error;
    throw new MutationLookupError(error);
  }
  if (result.key !== key) mismatch("key");
  const { receipt, decision, body } = result;
  if (receipt) verifyCommandReceipt(receipt, method, key, scope, binding);
  switch (result.state) {
    case "absent":
      return result;
    case "retired":
      if (result.retirement?.key !== key) mismatch("retirement.key");
      return retired();
    case "rejected":
      if (!receipt) mismatch("receipt");
      return refused(result.rejection);
    case "processing":
    case "expired":
      throw new MutationLookupError(result);
    case "accepted":
      if (!receipt || !result.outcome || !body || (body.state === "included") !== Boolean(decision))
        mismatch("body");
      if (
        decision &&
        (result.outcome !== decision.state ||
          canonicalJSON(receipt) !== canonicalJSON(decision.receipt))
      )
        mismatch("decision");
      return result;
  }
}
